package cli

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"mem/internal/guard"
	"mem/internal/store"
)

type doctorIssue struct {
	Scope  string `json:"scope"`
	File   string `json:"file"`
	Kind   string `json:"kind"`
	Detail string `json:"detail"`
}

func (c *ctx) runDoctor(argv []string) int {
	p, err := parseFlags(flagSpec{"scope": true, "fix": false, "json": false}, argv)
	if err != nil {
		return c.usage("%v", err)
	}
	if len(p.pos) > 0 {
		return c.usage("doctor 不接受位置参数（收到了 %q）", strings.Join(p.pos, " "))
	}
	scopes, err := c.scopesFor(p.str("scope", "all"))
	if err != nil {
		if errors.Is(err, errBadScope) {
			return c.usage("%v", err)
		}
		return c.fail("%v", err)
	}

	issues := make([]doctorIssue, 0)
	for _, sc := range scopes {
		items, err := c.checkScope(sc, p.boolean("fix"))
		if err != nil {
			return c.fail("%v", err)
		}
		issues = append(issues, items...)
	}

	if p.boolean("json") {
		return c.writeJSON(map[string]any{"ok": len(issues) == 0, "issues": issues})
	}
	for _, item := range issues {
		fmt.Fprintf(c.out, "%s/%s: %s\n", item.Scope, item.File, item.Detail)
	}
	if len(issues) == 0 {
		fmt.Fprintln(c.out, "记忆目录健康")
		return 0
	}
	fmt.Fprintf(c.out, "共 %d 个问题\n", len(issues))
	return 0
}

func (c *ctx) checkScope(sc *store.Scope, fix bool) ([]doctorIssue, error) {
	if fi, err := os.Stat(sc.Dir); err != nil || !fi.IsDir() {
		return nil, nil
	}
	entries, err := sc.List()
	if err != nil {
		return nil, err
	}
	index, err := sc.Index()
	if err != nil {
		return nil, err
	}
	if fix {
		// 重建索引会整段覆盖 MEMORY.md，必须和写路径抢同一把目录锁，
		// 否则并发 write 的行会被抹掉。
		unlock, lerr := sc.Lock()
		if lerr != nil {
			return nil, lerr
		}
		index = rebuildIndex(entries)
		_, _, werr := sc.WriteIndex(index)
		unlock()
		if werr != nil {
			return nil, werr
		}
	}

	issues := make([]doctorIssue, 0)
	report := func(file, kind, detail string) {
		issues = append(issues, doctorIssue{Scope: string(sc.Kind), File: file, Kind: kind, Detail: detail})
	}

	if lines := len(store.SplitIndexLines(index)); lines > store.IndexMaxLines {
		report(store.IndexFileName, "oversize", fmt.Sprintf("索引超过 %d 行上限（当前 %d 行）", store.IndexMaxLines, lines))
	}
	if size := len(index); size > store.IndexMaxBytes {
		report(store.IndexFileName, "oversize", fmt.Sprintf("索引超过 %d KB 上限（当前 %d 字节）", store.IndexMaxBytes/1024, size))
	}

	registered := make(map[string]bool)
	for _, target := range store.IndexTargets(index) {
		registered[target] = true
	}
	present := make(map[string]bool, len(entries))
	for _, e := range entries {
		present[e.File] = true
		if !registered[e.File] {
			report(e.File, "unregistered", "未在 "+store.IndexFileName+" 登记")
		}
		if !e.Doc.HasFrontmatter {
			report(e.File, "no_frontmatter", "文件缺少 frontmatter")
		}
		raw, err := sc.Raw(e.File)
		if err != nil {
			return nil, err
		}
		if finding, hit := guard.ScanSecrets(string(raw)); hit {
			report(e.File, "secret", fmt.Sprintf("命中密钥规则 %s（第 %d 行）", finding.Rule, finding.Line))
		}
	}
	for _, target := range store.IndexTargets(index) {
		if !present[target] {
			report(store.IndexFileName, "dangling", fmt.Sprintf("索引指向不存在的文件 %s", target))
		}
	}
	return issues, nil
}

// rebuildIndex 从目录里的 .md 扫描生成索引内容。
func rebuildIndex(entries []store.Entry) string {
	lines := make([]string, 0, len(entries))
	for _, e := range entries {
		lines = append(lines, store.IndexLine(e.Doc.Name, e.File, e.Doc.Description))
	}
	content := strings.Join(lines, "\n")
	if content != "" {
		content += "\n"
	}
	return content
}
