package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"mem/internal/store"
)

const maxCatFiles = 5

type catEntry struct {
	scope string
	entry store.Entry
}

func (c *ctx) runCat(argv []string) int {
	p, err := parseFlags(flagSpec{"scope": true, "json": false}, argv)
	if err != nil {
		return c.usage("%v", err)
	}
	if len(p.pos) == 0 {
		return c.usage("cat 需要至少一个文件名")
	}
	if len(p.pos) > maxCatFiles {
		return c.usage("一次最多读取 %d 个文件（收到 %d 个）", maxCatFiles, len(p.pos))
	}
	scopes, err := c.scopesFor(p.str("scope", "all"))
	if err != nil {
		if errors.Is(err, errBadScope) {
			return c.usage("%v", err)
		}
		return c.fail("%v", err)
	}

	found := make([]catEntry, 0, len(p.pos))
	for _, name := range p.pos {
		entry, scope, ok, err := lookupFile(scopes, name)
		if err != nil {
			return c.fail("%v", err)
		}
		if !ok {
			return c.fail("文件不存在：%s（%s 现有：%s）", name, describeScopes(scopes), listFiles(scopes))
		}
		found = append(found, catEntry{scope: string(scope.Kind), entry: *entry})
	}

	if p.boolean("json") {
		entries := make([]map[string]any, 0, len(found))

		for _, item := range found {
			entries = append(entries, map[string]any{
				"scope":       item.scope,
				"file":        item.entry.File,
				"name":        item.entry.Doc.Name,
				"description": item.entry.Doc.Description,
				"type":        item.entry.Doc.Type,
				"age":         ageOf(item.entry.MTime),
				"etag":        item.entry.ETag,
				"body":        item.entry.Doc.Body,
			})
		}
		return c.writeJSON(entries)
	}

	for i, item := range found {
		if i > 0 {
			fmt.Fprint(c.out, "\n---\n")
		}
		doc := item.entry.Doc
		fmt.Fprintf(c.out, "# %s (%s/%s)\n", doc.Name, item.scope, item.entry.File)
		fmt.Fprintf(c.out, "type: %s | age: %s | etag: %s\n", dashIfEmpty(doc.Type), ageOf(item.entry.MTime), item.entry.ETag)
		fmt.Fprintf(c.out, "description: %s\n", doc.Description)
		fmt.Fprint(c.out, "\n")
		if doc.Body != "" {
			fmt.Fprint(c.out, doc.Body+"\n")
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
			names = append(names, e.File)
		}
	}
	if len(names) == 0 {
		return "（暂无文件）"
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
