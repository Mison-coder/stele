package cli

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"stele/internal/guard"
	"stele/internal/store"
)

// mutationJSON 是 add/edit/rm 的 JSON 形态。
type mutationJSON struct {
	Scope   string `json:"scope"`
	ID      string `json:"id"`
	File    string `json:"file"`
	ETag    string `json:"etag"`
	Renamed bool   `json:"renamed,omitempty"`
	Deleted bool   `json:"deleted,omitempty"`
}

func newMutationJSON(sc *store.Scope, res *store.Result, deleted bool) mutationJSON {
	return mutationJSON{
		Scope:   string(sc.Kind),
		ID:      idOf(res.File),
		File:    res.File,
		ETag:    res.ETag,
		Renamed: res.Renamed,
		Deleted: deleted,
	}
}

// idOf 把文件名压成 ID（去掉 .md 后缀）。
func idOf(file string) string {
	return strings.TrimSuffix(file, ".md")
}

// oneLine 把多行/多余空白压成一行，标题与 when 都是单行值。
func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func (c *ctx) runAdd(argv []string) int {
	p, err := parseFlags(flagSpec{
		"title": true, "when": true, "desc": true, "scope": true,
		"stdin": false, "json": false,
	}, argv)
	if err != nil {
		return c.usage("%v", err)
	}

	body, code := c.readBody(p)
	if code != 0 {
		return code
	}
	if strings.TrimSpace(body) == "" {
		return c.usage("add 需要正文：用位置参数或 --stdin 提供")
	}
	title := oneLine(guard.StripPrivate(p.str("title", "")))
	if title == "" {
		return c.usage("add 需要 --title")
	}
	when, _ := whenFlag(p)
	sc, code := c.singleScope(p.str("scope", "project"))
	if code != 0 {
		return code
	}

	res, err := sc.Add(store.AddRequest{
		Title: title,
		When:  oneLine(guard.StripPrivate(when)),
		Body:  guard.StripPrivate(body),
	})
	if err != nil {
		return c.mutationFailure(sc, "", err)
	}
	if p.boolean("json") {
		return c.writeJSON(newMutationJSON(sc, res, false))
	}
	fmt.Fprintf(c.out, "已写入 %s/%s（etag %s）\n", sc.Kind, res.File, res.ETag)
	return 0
}

func (c *ctx) runEdit(argv []string) int {
	p, err := parseFlags(flagSpec{
		"title": true, "when": true, "desc": true, "scope": true,
		"etag": true, "stdin": false, "json": false,
	}, argv)
	if err != nil {
		return c.usage("%v", err)
	}
	if len(p.pos) == 0 {
		return c.usage("edit 需要一个 ID")
	}
	id := normalizeID(p.pos[0])
	req := store.EditRequest{File: fileNameOf(id), ETag: p.str("etag", "")}

	if p.has("title") {
		title := oneLine(guard.StripPrivate(p.str("title", "")))
		if title == "" {
			return c.usage("--title 不能为空（要改标题就给出新标题）")
		}
		req.Title, req.SetTitle = title, true
	}
	if p.has("when") || p.has("desc") {
		when, _ := whenFlag(p)
		req.When, req.SetWhen = oneLine(guard.StripPrivate(when)), true
	}

	bodyArgs := p.pos[1:]
	if p.boolean("stdin") {
		if len(bodyArgs) > 0 {
			return c.usage("--stdin 与位置参数正文不能同时使用")
		}
		data, err := io.ReadAll(c.in)
		if err != nil {
			return c.fail("读取标准输入失败: %v", err)
		}
		req.Body, req.SetBody = guard.StripPrivate(string(data)), true
	} else if len(bodyArgs) > 0 {
		req.Body, req.SetBody = guard.StripPrivate(strings.Join(bodyArgs, " ")), true
	}
	if req.SetBody && strings.TrimSpace(req.Body) == "" {
		return c.usage("剔除 <private> 后正文为空，拒绝写入（不想改正文就别给正文）")
	}
	if !req.SetTitle && !req.SetWhen && !req.SetBody {
		return c.usage("edit 至少要改一样：--title、--when 或正文")
	}

	sc, code := c.singleScope(p.str("scope", "project"))
	if code != 0 {
		return code
	}
	res, err := sc.Edit(req)
	if err != nil {
		return c.mutationFailure(sc, id, err)
	}
	if p.boolean("json") {
		return c.writeJSON(newMutationJSON(sc, res, false))
	}
	if res.Renamed {
		fmt.Fprintf(c.out, "已重命名为 %s/%s（etag %s，旧文件已删除）\n", sc.Kind, res.File, res.ETag)
	} else {
		fmt.Fprintf(c.out, "已更新 %s/%s（etag %s）\n", sc.Kind, res.File, res.ETag)
	}
	return 0
}

func (c *ctx) runRm(argv []string) int {
	p, err := parseFlags(flagSpec{"scope": true, "etag": true, "json": false}, argv)
	if err != nil {
		return c.usage("%v", err)
	}
	if len(p.pos) != 1 {
		return c.usage("rm 需要一个 ID")
	}
	id := normalizeID(p.pos[0])
	sc, code := c.singleScope(p.str("scope", "project"))
	if code != 0 {
		return code
	}
	res, err := sc.Remove(fileNameOf(id), p.str("etag", ""))
	if err != nil {
		return c.mutationFailure(sc, id, err)
	}
	if p.boolean("json") {
		return c.writeJSON(newMutationJSON(sc, res, true))
	}
	fmt.Fprintf(c.out, "已删除 %s/%s\n", sc.Kind, res.File)
	return 0
}

// whenFlag 读 --when，并把 --desc 当作隐藏别名。
func whenFlag(p *parsed) (string, bool) {
	if p.has("when") {
		return p.str("when", ""), true
	}
	if p.has("desc") {
		return p.str("desc", ""), true
	}
	return "", false
}

// readBody 从 --stdin 或位置参数取正文。
func (c *ctx) readBody(p *parsed) (string, int) {
	if p.boolean("stdin") {
		if len(p.pos) > 0 {
			return "", c.usage("--stdin 与位置参数正文不能同时使用")
		}
		data, err := io.ReadAll(c.in)
		if err != nil {
			return "", c.fail("读取标准输入失败: %v", err)
		}
		return string(data), 0
	}
	return strings.Join(p.pos, " "), 0
}

// mutationFailure 把存储层错误翻译成可操作的中文提示。
func (c *ctx) mutationFailure(sc *store.Scope, id string, err error) int {
	var secret *store.SecretError
	var titleExists *store.TitleExistsError
	var etagReq *store.ETagRequiredError
	var mismatch *store.ETagMismatchError

	switch {
	case errors.As(err, &secret):
		return c.fail("检测到密钥（规则 %s，第 %d 行），拒绝写入", secret.Rule, secret.Line)
	case errors.As(err, &titleExists):
		return c.fail("已存在同名记忆 %s/%s（etag %s）；把它当同一条记忆更新就用 stele edit %s --etag %s，否则换个标题",
			sc.Kind, titleExists.File, titleExists.ETag, idOf(titleExists.File), titleExists.ETag)
	case errors.Is(err, store.ErrFileNotExists):
		return c.fail("记忆 %s 在作用域 %s 里不存在；用 stele ls 查看现有 ID", id, sc.Kind)
	case errors.As(err, &etagReq):
		if etagReq.Current == "" {
			return c.usage("%s 必须带 --etag", id)
		}
		return c.usage("%s 需要 --etag：当前 etag 是 %s，重跑并带 --etag %s", id, etagReq.Current, etagReq.Current)
	case errors.As(err, &mismatch):
		return c.fail("etag 不匹配（当前 %s）：先 stele cat %s 拿到最新 etag 再重试", mismatch.Current, id)
	case errors.Is(err, store.ErrTitleRequired):
		return c.usage("标题不能为空")
	default:
		return c.fail("%v", err)
	}
}
