package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"stele/internal/guard"
	"stele/internal/store"
)

// maxMemoryBytes 是单条记忆的体积上限（体检阈值，不阻止写入）。
const maxMemoryBytes = 64 * 1024

type doctorIssue struct {
	Scope  string `json:"scope"`
	File   string `json:"file"`
	Kind   string `json:"kind"`
	Detail string `json:"detail"`
}

func (c *ctx) runDoctor(argv []string) int {
	p, err := parseFlags(flagSpec{"scope": true, "json": false}, argv)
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
		items, err := c.checkScope(sc)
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

// checkScope 只读地检查一个作用域：不落盘、不加锁、不改任何东西。
func (c *ctx) checkScope(sc *store.Scope) ([]doctorIssue, error) {
	if fi, err := os.Stat(sc.Dir); err != nil || !fi.IsDir() {
		return nil, nil
	}
	entries, err := sc.List()
	if err != nil {
		return nil, err
	}

	issues := make([]doctorIssue, 0)
	report := func(file, kind, detail string) {
		issues = append(issues, doctorIssue{Scope: string(sc.Kind), File: file, Kind: kind, Detail: detail})
	}

	// 保留名（如 MEMORY.md）不会被 List 收录，这里单独点出来，避免用户以为它还在生效。
	if dirents, derr := os.ReadDir(sc.Dir); derr == nil {
		for _, de := range dirents {
			if de.IsDir() || !strings.EqualFold(filepath.Ext(de.Name()), ".md") {
				continue
			}
			if guard.IsReservedName(de.Name()) {
				report(de.Name(), "reserved", "文件名是 v0.1 的索引保留名，不会被当作记忆")
			}
		}
	}
	for _, e := range entries {
		stem := strings.TrimSuffix(e.File, filepath.Ext(e.File))
		if e.Doc.StoredTitle == "" && store.HeadingText(e.Doc.Body) == "" {
			report(e.File, "no_title", "缺标题：没有 frontmatter title，也没有 `# 标题` 行（当前回退到文件名）")
		}
		if e.Doc.When == "" {
			report(e.File, "no_when", "缺 when：没有 frontmatter when，正文里也没有非空非标题行")
		}
		if e.Size > maxMemoryBytes {
			report(e.File, "oversize", fmt.Sprintf("单文件超过 64KB（当前 %d 字节）", e.Size))
		}
		if reason := badNameReason(e.File, stem); reason != "" {
			report(e.File, "bad_name", reason)
		}
		raw, err := sc.Raw(e.File)
		if err != nil {
			return nil, err
		}
		if finding, hit := guard.ScanSecrets(string(raw)); hit {
			report(e.File, "secret", fmt.Sprintf("命中密钥规则 %s（第 %d 行）", finding.Rule, finding.Line))
		}
	}
	return issues, nil
}

// badNameReason 判断文件名是否符合 <slug>.md，返回一句人话或空串。
func badNameReason(name, stem string) string {
	switch {
	case guard.IsReservedName(name):
		return "文件名是 v0.1 的索引保留名，不会被当作记忆"
	case len([]rune(stem)) > guard.SlugLimit:
		return fmt.Sprintf("文件名超过 %d 字（当前 %d 字）", guard.SlugLimit, len([]rune(stem)))
	case guard.Slug(stem) != stem:
		return "文件名不规范：建议改成 <slug>.md，例如 " + guard.Slug(stem) + ".md"
	}
	return ""
}
