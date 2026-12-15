package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"mem/internal/guard"
	"mem/internal/store"
)

var validTypes = map[string]bool{
	"user":      true,
	"feedback":  true,
	"project":   true,
	"reference": true,
}

type mutationJSON struct {
	Scope      string `json:"scope"`
	File       string `json:"file"`
	ETag       string `json:"etag"`
	IndexLines int    `json:"index_lines"`
	Warning    string `json:"warning"`
}

func (c *ctx) runWrite(argv []string) int {
	p, err := parseFlags(flagSpec{
		"type": true, "name": true, "desc": true, "scope": true,
		"file": true, "etag": true, "stdin": false, "json": false,
	}, argv)
	if err != nil {
		return c.usage("%v", err)
	}

	body, code := c.readBody(p)
	if code != 0 {
		return code
	}
	if strings.TrimSpace(body) == "" {
		return c.usage("正文为空：用位置参数或 --stdin 提供正文")
	}

	scopes, err := c.scopesForForWrite(p.str("scope", "project"))
	if err != nil {
		if errors.Is(err, errBadScope) {
			return c.usage("%v", err)
		}
		return c.fail("%v", err)
	}
	sc := scopes[0]

	file := p.str("file", "")
	update := file != ""
	if !update && p.str("etag", "") != "" {
		return c.usage("--etag 只在带 --file 更新已有文件时使用")
	}

	typ := p.str("type", "")
	name := strings.TrimSpace(p.str("name", ""))
	desc := p.str("desc", "")

	// 更新已有文件时，未显式给出的元数据从磁盘上的 frontmatter 继承：
	// 「改正一条旧记忆」不该要求调用方重新声明它本来就知道的名字和触发条件。
	if update {
		existing, rerr := sc.Read(file)
		if rerr != nil {
			if errors.Is(rerr, os.ErrNotExist) {
				return c.writeFailure(sc, file, store.ErrFileNotExists)
			}
			return c.fail("%v", rerr)
		}
		if typ == "" {
			typ = string(existing.Doc.Type)
		}
		if name == "" {
			name = existing.Doc.Name
		}
		if !p.has("desc") {
			desc = existing.Doc.Description
		}
	}

	if typ == "" {
		return c.usage("write 需要 --type（user|feedback|project|reference）；更新已有文件时可省略")
	}
	if !validTypes[typ] {
		return c.usage("--type 只能是 user、feedback、project 或 reference")
	}
	if name == "" {
		return c.usage("write 需要 --name")
	}
	if !update {
		file = guard.FileNameFor(typ, name)
	}

	doc := store.Doc{
		Name:        guard.StripPrivate(name),
		Description: guard.StripPrivate(strings.TrimSpace(desc)),
		Type:        typ,
		Body:        guard.StripPrivate(body),
	}
	if strings.TrimSpace(doc.Body) == "" {
		return c.usage("剔除 <private> 后正文为空，拒绝写入")
	}
	if finding, hit := guard.ScanSecrets(store.RenderDoc(doc)); hit {
		return c.fail("检测到密钥（规则 %s，第 %d 行），拒绝写入", finding.Rule, finding.Line)
	}

	res, err := sc.Write(store.WriteRequest{File: file, ETag: p.str("etag", ""), Doc: doc, Update: update})
	if err != nil {
		return c.writeFailure(sc, file, err)
	}
	c.warn(res.Warning)

	if p.boolean("json") {
		return c.writeJSON(mutationJSON{
			Scope:      string(sc.Kind),
			File:       res.File,
			ETag:       res.ETag,
			IndexLines: res.IndexLines,
			Warning:    res.Warning,
		})
	}
	fmt.Fprintf(c.out, "已写入 %s/%s（etag %s，索引 %d 行）\n", sc.Kind, res.File, res.ETag, res.IndexLines)
	return 0
}

func (c *ctx) runRm(argv []string) int {
	p, err := parseFlags(flagSpec{"scope": true, "etag": true, "json": false}, argv)
	if err != nil {
		return c.usage("%v", err)
	}
	if len(p.pos) != 1 {
		return c.usage("rm 需要一个文件名")
	}
	etag := p.str("etag", "")
	if etag == "" {
		return c.usage("rm 必须带 --etag（先 mem cat 读出 etag，防止盲删）")
	}
	scopes, err := c.scopesFor(p.str("scope", "project"))
	if err != nil {
		if errors.Is(err, errBadScope) {
			return c.usage("%v", err)
		}
		return c.fail("%v", err)
	}
	file := p.pos[0]
	res, err := scopes[0].Remove(file, etag)
	if err != nil {
		return c.writeFailure(scopes[0], file, err)
	}
	c.warn(res.Warning)

	if p.boolean("json") {
		return c.writeJSON(mutationJSON{
			Scope:      string(scopes[0].Kind),
			File:       res.File,
			ETag:       res.ETag,
			IndexLines: res.IndexLines,
			Warning:    res.Warning,
		})
	}
	fmt.Fprintf(c.out, "已删除 %s/%s（索引 %d 行）\n", scopes[0].Kind, res.File, res.IndexLines)
	return 0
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

// scopesForForWrite 只允许单个作用域。
func (c *ctx) scopesForForWrite(name string) ([]*store.Scope, error) {
	if name == "all" {
		return nil, errBadScope
	}
	return c.scopesFor(name)
}

func (c *ctx) writeFailure(sc *store.Scope, file string, err error) int {
	var partial *store.PartialWriteError
	if errors.As(err, &partial) {
		return c.fail("%v\n  索引没更新成功，执行 mem doctor --fix 重建即可（文件内容已落盘，别再重写一遍）", partial)
	}
	switch {
	case errors.Is(err, store.ErrFileExists):
		return c.fail("文件 %s 已存在于作用域 %s；请先 mem cat %s 读取 etag，再带 --file %s --etag <etag> 更新（先读再写）", file, sc.Kind, file, file)
	case errors.Is(err, store.ErrFileNotExists):
		return c.fail("文件 %s 在作用域 %s 里不存在；去掉 --file 可新建，或用 mem ls 查看现有文件名（先读再写）", file, sc.Kind)
	case errors.Is(err, store.ErrETagRequired):
		return c.fail("更新 %s 必须带 --etag：请先 mem cat %s 读出 etag 再写", file, file)
	case errors.Is(err, store.ErrETagMismatch):
		var mismatch *store.ETagMismatchError
		current := ""
		if errors.As(err, &mismatch) {
			current = mismatch.Current
		}
		return c.fail("etag 不匹配（当前 %s）：请先 mem cat %s 再写", current, file)
	default:
		return c.fail("%v", err)
	}
}
