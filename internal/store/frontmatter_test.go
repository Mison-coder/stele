package store

import (
	"strings"
	"testing"
)

func TestRenderAndParseRoundTrip(t *testing.T) {
	doc := Doc{
		Name:           "生产发版审批人约定",
		Description:    "涉及生产发布、上线交接或部署审批时触发",
		Type:           "project",
		Body:           "本项目每次生产发版前必须由小周审批放行。\n\n**Why:** 2026-11-23 起由小周接替。",
		HasFrontmatter: true,
	}
	rendered := RenderDoc(doc)
	if !strings.HasPrefix(rendered, "---\nname: 生产发版审批人约定\ndescription: ") {
		t.Fatalf("字段顺序不对:\n%s", rendered)
	}
	if !strings.Contains(rendered, "\ntype: project\n---\n\n") {
		t.Fatalf("frontmatter 结构不对:\n%s", rendered)
	}
	if RenderDoc(doc) != rendered {
		t.Fatal("RenderDoc 不稳定")
	}

	parsed := ParseDoc("project_x.md", rendered)
	if parsed != doc {
		t.Fatalf("往返不一致: %#v != %#v", parsed, doc)
	}
	if !parsed.HasFrontmatter {
		t.Fatal("应当识别出 frontmatter")
	}
}

func TestParseDocWithoutFrontmatter(t *testing.T) {
	body := "手工写的记忆首行\n第二行\n\n第三段"
	parsed := ParseDoc("user_handnote.md", body)
	if parsed.HasFrontmatter {
		t.Fatal("不应识别出 frontmatter")
	}
	if parsed.Name != "user_handnote" {
		t.Fatalf("name = %q", parsed.Name)
	}
	if parsed.Description != "手工写的记忆首行" {
		t.Fatalf("description = %q", parsed.Description)
	}
	if parsed.Type != "" {
		t.Fatalf("type = %q, want empty", parsed.Type)
	}
	if parsed.Body != body {
		t.Fatalf("body = %q", parsed.Body)
	}
}

func TestParseDocToleratesCRLFAndExtraFields(t *testing.T) {
	content := "\ufeff---\r\nname: 标题\r\ndescription: 描述\r\norigin: imported\r\ntype: user\r\n---\r\n\r\n正文第一行\r\n正文第二行"
	parsed := ParseDoc("x.md", content)
	if parsed.Name != "标题" || parsed.Description != "描述" || parsed.Type != "user" {
		t.Fatalf("解析结果不对: %#v", parsed)
	}
	if parsed.Body != "正文第一行\n正文第二行" {
		t.Fatalf("body = %q", parsed.Body)
	}
}

func TestParseDocTruncatesDerivedDescription(t *testing.T) {
	long := strings.Repeat("很", 200)
	parsed := ParseDoc("note.md", long)
	if got := []rune(parsed.Description); len(got) != DescriptionLimit {
		t.Fatalf("description 长度 = %d, want %d", len(got), DescriptionLimit)
	}
}

func TestParseDocUnterminatedFrontmatterIsBody(t *testing.T) {
	content := "---\nname: 没有收尾\n\n正文"
	parsed := ParseDoc("broken.md", content)
	if parsed.HasFrontmatter {
		t.Fatal("未闭合的 frontmatter 不应被当作 frontmatter")
	}
	if !strings.Contains(parsed.Body, "没有收尾") {
		t.Fatalf("body = %q", parsed.Body)
	}
}
