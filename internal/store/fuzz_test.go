package store

import (
	"strings"
	"testing"
)

// 用户会往目录里丢任意内容的 .md，解析器不能 panic，也不能产出带换行的字段。
func FuzzFrontmatter(f *testing.F) {
	f.Add("---\ntitle: t\nwhen: w\n---\n\n正文\n")
	f.Add("正文开头\n")
	f.Add("---\n没有冒号\n---\n正文\n")
	f.Add("---\n---\n")
	f.Add("---\r\ntitle: crlf\r\nwhen: w\r\n---\r\n\r\n正文\r\n")
	f.Add("---\ntitle: \"未闭合\n---\n")
	f.Add("--- \ntitle: 尾随空格\n---\n")
	f.Fuzz(func(t *testing.T, raw string) {
		doc := ParseDoc("fuzz.md", raw)
		// 字段是单行的：无论输入多离谱，都不能把换行带进 title/when，
		// 否则 ls 的列表行会被拆成多行。
		if strings.ContainsAny(doc.Title, "\r\n") {
			t.Fatalf("title 含换行: %q", doc.Title)
		}
		if strings.ContainsAny(doc.When, "\r\n") {
			t.Fatalf("when 含换行: %q", doc.When)
		}
	})
}
