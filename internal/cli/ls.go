package cli

import (
	"errors"
	"fmt"
	"strings"

	"mem/internal/store"
)

type scopeView struct {
	scope   *store.Scope
	index   string
	entries []store.Entry
}

// scopeJSON 是 ls/cat 里单个作用域的 JSON 形态。
type scopeJSON struct {
	Dir     string      `json:"dir"`
	Index   string      `json:"index"`
	Entries []entryJSON `json:"entries"`
}

type entryJSON struct {
	File        string `json:"file"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Type        string `json:"type"`
	Age         string `json:"age"`
	ETag        string `json:"etag"`
}

func newScopeView(sc *store.Scope) (*scopeView, error) {
	index, err := sc.Index()
	if err != nil {
		return nil, err
	}
	entries, err := sc.List()
	if err != nil {
		return nil, err
	}
	return &scopeView{scope: sc, index: index, entries: entries}, nil
}

func (v *scopeView) json() *scopeJSON {
	out := &scopeJSON{Dir: v.scope.Dir, Index: v.index, Entries: []entryJSON{}}
	for _, e := range v.entries {
		out.Entries = append(out.Entries, entryJSON{
			File:        e.File,
			Name:        e.Doc.Name,
			Description: e.Doc.Description,
			Type:        e.Doc.Type,
			Age:         ageOf(e.MTime),
			ETag:        e.ETag,
		})
	}
	return out
}

func (c *ctx) runLs(argv []string, footer bool) int {
	p, err := parseFlags(flagSpec{"scope": true, "json": false, "manifest": false}, argv)
	if err != nil {
		return c.usage("%v", err)
	}
	if len(p.pos) > 0 {
		return c.usage("ls 不接受位置参数（收到了 %q）", strings.Join(p.pos, " "))
	}
	scopes, err := c.scopesFor(p.str("scope", "all"))
	if err != nil {
		if errors.Is(err, errBadScope) {
			return c.usage("%v", err)
		}
		return c.fail("%v", err)
	}

	views := make([]*scopeView, 0, len(scopes))
	for _, sc := range scopes {
		view, err := newScopeView(sc)
		if err != nil {
			return c.fail("%v", err)
		}
		views = append(views, view)
	}

	if p.boolean("json") {
		payload := map[string]*scopeJSON{"project": nil, "global": nil}
		for _, view := range views {
			payload[string(view.scope.Kind)] = view.json()
		}
		return c.writeJSON(payload)
	}

	for i, view := range views {
		if i > 0 {
			fmt.Fprintln(c.out)
		}
		c.printScope(view, p.boolean("manifest"))
	}
	if footer {
		c.printActions()
	}
	return 0
}

func (c *ctx) printScope(view *scopeView, manifest bool) {
	title := "# Global Memory Index"
	if view.scope.Kind == store.KindProject {
		title = "# Project Memory Index"
	}
	fmt.Fprintf(c.out, "%s (%s)\n", title, view.scope.Dir)
	if strings.TrimSpace(view.index) == "" {
		fmt.Fprintln(c.out, "（暂无记忆）")
	} else {
		fmt.Fprint(c.out, strings.TrimRight(view.index, "\n")+"\n")
	}
	if !manifest {
		return
	}
	if len(view.entries) > 0 {
		fmt.Fprintln(c.out, "FILE  TYPE  AGE  ETAG  NAME")
	}
	for _, e := range view.entries {
		fmt.Fprintf(c.out, "%s  %s  %s  %s  %s\n", e.File, dashIfEmpty(e.Doc.Type), ageOf(e.MTime), e.ETag, e.Doc.Name)
	}
}

func dashIfEmpty(s string) string {
	if strings.TrimSpace(s) == "" {
		return "-"
	}
	return s
}
