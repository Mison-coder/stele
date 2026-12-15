package store

import (
	"fmt"
	"strings"
	"testing"
)

func TestUpsertIndexKeepsManualLines(t *testing.T) {
	manual := "# 我的记忆\n\n一些手工写在索引里的说明。\n- [旧标题](project_old.md) — 旧描述\n"
	updated, lines := UpsertIndex(manual, "新标题", "project_new.md", "新的触发条件")

	for _, want := range []string{"# 我的记忆", "一些手工写在索引里的说明。", "- [旧标题](project_old.md) — 旧描述"} {
		if !strings.Contains(updated, want) {
			t.Fatalf("手工行被丢弃，缺少 %q:\n%s", want, updated)
		}
	}
	if !strings.Contains(updated, "- [新标题](project_new.md) — 新的触发条件") {
		t.Fatalf("缺少新行:\n%s", updated)
	}
	if lines != 5 {
		t.Fatalf("lines = %d, want 5", lines)
	}
	if !strings.HasSuffix(updated, "\n") {
		t.Fatal("索引应以换行结尾")
	}
}

func TestUpsertIndexReplacesTargetLineOnly(t *testing.T) {
	initial := "- [a](a.md) — 甲\n- [b](b.md) — 乙\n- [c](c.md) — 丙\n"
	updated, lines := UpsertIndex(initial, "b2", "b.md", "乙二")

	if lines != 3 {
		t.Fatalf("lines = %d, want 3", lines)
	}
	want := "- [a](a.md) — 甲\n- [b2](b.md) — 乙二\n- [c](c.md) — 丙\n"
	if updated != want {
		t.Fatalf("got:\n%s\nwant:\n%s", updated, want)
	}
	if strings.Contains(updated, "乙\n") {
		t.Fatal("旧行没被替换")
	}
}

func TestRemoveIndexLine(t *testing.T) {
	initial := "# 说明\n- [a](a.md) — 甲\n- [b](b.md)\n"
	updated, lines := RemoveIndexLine(initial, "a.md")
	if lines != 2 {
		t.Fatalf("lines = %d, want 2", lines)
	}
	if strings.Contains(updated, "a.md") {
		t.Fatalf("目标行没被移除:\n%s", updated)
	}
	if !strings.Contains(updated, "# 说明") || !strings.Contains(updated, "- [b](b.md)") {
		t.Fatalf("其他行被误删:\n%s", updated)
	}
}

func TestIndexLineOmitsEmptyDescription(t *testing.T) {
	if got := IndexLine("名字", "f.md", "  "); got != "- [名字](f.md)" {
		t.Fatalf("got %q", got)
	}
	long := strings.Repeat("字", 200)
	if got := IndexLine("名字", "f.md", long); len([]rune(got)) > len("- [名字](f.md) — ")+DescriptionLimit {
		t.Fatalf("description 没截断: %d", len([]rune(got)))
	}
}

func TestIndexWarningOverLimit(t *testing.T) {
	if w := IndexWarning(""); w != "" {
		t.Fatalf("空索引不应警告: %q", w)
	}
	lines := make([]string, 0, IndexMaxLines+1)
	for i := 0; i <= IndexMaxLines; i++ {
		lines = append(lines, fmt.Sprintf("- [n%d](f%d.md)", i, i))
	}
	content := strings.Join(lines, "\n") + "\n"
	if got := len(SplitIndexLines(content)); got != IndexMaxLines+1 {
		t.Fatalf("行数 = %d", got)
	}
	if w := IndexWarning(content); w == "" {
		t.Fatal("超过 200 行应给出警告")
	}

	big := strings.Repeat("x", IndexMaxBytes+10)
	if w := IndexWarning(big); w == "" {
		t.Fatal("超过 25KB 应给出警告")
	}
}

func TestIndexTargets(t *testing.T) {
	content := "# 标题\n- [a](a.md) — 甲\n普通行\n- [b](b.md)\n"
	got := IndexTargets(content)
	if len(got) != 2 || got[0] != "a.md" || got[1] != "b.md" {
		t.Fatalf("targets = %v", got)
	}
}
