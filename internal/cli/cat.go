package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"

	"stele/internal/store"
)

const maxCatFiles = 5

// fileNameOf 把用户输入的 ID 归一成文件名：没带 .md 后缀就补上。
func fileNameOf(id string) string {
	id = strings.TrimSpace(id)
	if id == "" {
		return ""
	}
	if strings.EqualFold(filepath.Ext(id), ".md") {
		return id
	}
	return id + ".md"
}

type catItem struct {
	itemJSON
	Body string `json:"body"`
}

func (c *ctx) runCat(argv []string) int {
	p, err := parseFlags(flagSpec{"scope": true, "json": false}, argv)
	if err != nil {
		return c.usage("%v", err)
	}
	if len(p.pos) == 0 {
		return c.usage("cat 需要至少一个 ID")
	}
	if len(p.pos) > maxCatFiles {
		return c.usage("一次最多读取 %d 条（收到 %d 个）", maxCatFiles, len(p.pos))
	}
	scopes, err := c.scopesFor(p.str("scope", "all"))
	if err != nil {
		if errors.Is(err, errBadScope) {
			return c.usage("%v", err)
		}
		return c.fail("%v", err)
	}

	type found struct {
		scope *store.Scope
		entry store.Entry
	}
	hits := make([]found, 0, len(p.pos))
	for _, arg := range p.pos {
		entry, scope, ok, err := lookupFile(scopes, fileNameOf(arg))
		if err != nil {
			return c.fail("%v", err)
		}
		if !ok {
			return c.fail("记忆不存在：%s（%s 现有：%s）", arg, describeScopes(scopes), listFiles(scopes))
		}
		hits = append(hits, found{scope: scope, entry: *entry})
	}

	if p.boolean("json") {
		items := make([]catItem, 0, len(hits))
		for _, hit := range hits {
			item := catItem{itemJSON: itemFor(hit.scope, hit.entry), Body: hit.entry.Doc.Body}
			items = append(items, item)
		}
		return c.writeJSON(items)
	}

	for i, hit := range hits {
		if i > 0 {
			fmt.Fprint(c.out, "\n---\n")
		}
		doc := hit.entry.Doc
		fmt.Fprintf(c.out, "# %s (%s/%s)\n", doc.Title, hit.scope.Kind, hit.entry.File)
		fmt.Fprintf(c.out, "etag: %s | age: %s\n", hit.entry.ETag, ageOf(hit.entry.MTime))
		if doc.When != "" {
			fmt.Fprintf(c.out, "when: %s\n", doc.When)
		}
		if doc.Body != "" {
			fmt.Fprint(c.out, "\n"+doc.Body+"\n")
		}
	}
	return 0
}

// lookupFile 按作用域顺序找第一个存在的文件。
func lookupFile(scopes []*store.Scope, name string) (*store.Entry, *store.Scope, bool, error) {
	for _, sc := range scopes {
		entry, err := sc.Read(name)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			return nil, nil, false, err
		}
		return entry, sc, true, nil
	}
	return nil, nil, false, nil
}

func listFiles(scopes []*store.Scope) string {
	var names []string
	for _, sc := range scopes {
		entries, err := sc.List()
		if err != nil {
			continue
		}
		for _, e := range entries {
			names = append(names, e.ID())
		}
	}
	if len(names) == 0 {
		return "（暂无记忆）"
	}
	return strings.Join(names, ", ")
}

func describeScopes(scopes []*store.Scope) string {
	parts := make([]string, 0, len(scopes))
	for _, sc := range scopes {
		parts = append(parts, string(sc.Kind))
	}
	return strings.Join(parts, "/")
}
