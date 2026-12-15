package cli

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"mem/internal/search"
	"mem/internal/store"
)

type findResult struct {
	Scope       string  `json:"scope"`
	File        string  `json:"file"`
	Name        string  `json:"name"`
	Description string  `json:"description"`
	Type        string  `json:"type"`
	Age         string  `json:"age"`
	ETag        string  `json:"etag"`
	Score       float64 `json:"score"`
}

func (c *ctx) runFind(argv []string) int {
	p, err := parseFlags(flagSpec{"scope": true, "type": true, "limit": true, "json": false}, argv)
	if err != nil {
		return c.usage("%v", err)
	}
	query := strings.Join(p.pos, " ")
	if strings.TrimSpace(query) == "" {
		return c.usage("find 需要关键词")
	}
	limit := 8
	if p.has("limit") {
		n, err := strconv.Atoi(p.str("limit", ""))
		if err != nil || n <= 0 {
			return c.usage("--limit 需要正整数")
		}
		limit = n
	}
	typeFilter := p.str("type", "")
	if typeFilter != "" && !validTypes[typeFilter] {
		return c.usage("--type 只能是 user、feedback、project 或 reference")
	}
	scopes, err := c.scopesFor(p.str("scope", "all"))
	if err != nil {
		if errors.Is(err, errBadScope) {
			return c.usage("%v", err)
		}
		return c.fail("%v", err)
	}

	type candidate struct {
		scope *store.Scope
		entry store.Entry
	}
	var candidates []candidate
	for _, sc := range scopes {
		entries, err := sc.List()
		if err != nil {
			return c.fail("%v", err)
		}
		for _, e := range entries {
			if typeFilter != "" && e.Doc.Type != typeFilter {
				continue
			}
			candidates = append(candidates, candidate{scope: sc, entry: e})
		}
	}

	docs := make([]search.Doc, len(candidates))
	for i, cand := range candidates {
		docs[i] = search.Doc{
			File:        cand.entry.File,
			Name:        cand.entry.Doc.Name,
			Description: cand.entry.Doc.Description,
			Body:        cand.entry.Doc.Body,
		}
	}
	hits := search.Rank(query, docs)
	// 只返回真正命中的条目：分数为 0 的是「一个 token 都没对上」，列出来只是噪音。
	matched := hits[:0]
	for _, h := range hits {
		if h.Score > 0 {
			matched = append(matched, h)
		}
	}
	hits = matched
	if len(hits) > limit {
		hits = hits[:limit]
	}

	results := make([]findResult, 0, len(hits))
	for _, hit := range hits {
		cand := candidates[hit.Index]
		results = append(results, findResult{
			Scope:       string(cand.scope.Kind),
			File:        cand.entry.File,
			Name:        cand.entry.Doc.Name,
			Description: cand.entry.Doc.Description,
			Type:        cand.entry.Doc.Type,
			Age:         ageOf(cand.entry.MTime),
			ETag:        cand.entry.ETag,
			Score:       hit.Score,
		})
	}

	if p.boolean("json") {
		return c.writeJSON(map[string]any{
			"query":   query,
			"scope":   p.str("scope", "all"),
			"results": results,
		})
	}
	for _, r := range results {
		line := fmt.Sprintf("%s  %s/%s  %s", formatScore(r.Score), r.Scope, r.File, r.Name)
		if r.Description != "" {
			line += " — " + store.TruncateRunes(r.Description, store.DescriptionLimit)
		}
		fmt.Fprintln(c.out, line)
	}
	return 0
}
