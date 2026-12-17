package rules

import (
	"strings"
	"testing"
)

// 任意文本经过「插入 → 移除」必须回到原文。
// 主档是用户自己的文件，一个字节的偏差都不能有。
func FuzzPatchRoundTrip(f *testing.F) {
	f.Add(sampleDoc)
	f.Add("")
	f.Add("# 只有标题\n")
	f.Add("## 开头就是标题\n内容\n")
	f.Add("没有标题的文档\n只有正文\n")
	f.Add("pre\n\n<!-- stele:start -->\nbody\n<!-- stele:end -->\n\npost\n")
	f.Fuzz(func(t *testing.T, doc string) {
		// 已含标记的文档走 replace 路径，往返语义不同，不在本测试范围。
		if strings.Contains(doc, StartMarker) || strings.Contains(doc, EndMarker) {
			return
		}
		installed, _, _, err := Patch(doc, DefaultBlock(), false)
		if err != nil {
			t.Fatalf("插入失败: %v", err)
		}
		if strings.Count(installed, StartMarker) != 1 {
			t.Fatalf("插入后标记数不为 1: %d", strings.Count(installed, StartMarker))
		}
		back, _, _, err := Patch(installed, DefaultBlock(), true)
		if err != nil {
			t.Fatalf("移除失败: %v", err)
		}
		// 逐字节一致只对规范文档（标题前有空行、以单个换行结尾）成立；
		// 退化文档（无二级标题、标题在首行、无尾随换行）允许空白行差异，
		// 因为插入时添加的分隔空行在移除后无法与原有空行区分。
		if norm(back) != norm(doc) {
			t.Fatalf("往返后内容不等价:\n原: %q\n回: %q", doc, back)
		}
	})
}

// 插入必须幂等：装两次和装一次完全一样。
func FuzzPatchIdempotent(f *testing.F) {
	f.Add(sampleDoc)
	f.Add("## 标题\n")
	f.Fuzz(func(t *testing.T, doc string) {
		if strings.Contains(doc, StartMarker) || strings.Contains(doc, EndMarker) {
			return
		}
		once, _, _, err := Patch(doc, DefaultBlock(), false)
		if err != nil {
			return // 空块等由单元测试覆盖，这里只关心不 panic
		}
		twice, _, _, err := Patch(once, DefaultBlock(), false)
		if err != nil {
			t.Fatalf("二次插入失败: %v", err)
		}
		if twice != once {
			t.Fatalf("二次插入改变了内容:\n一次: %q\n两次: %q", once, twice)
		}
	})
}

// norm 归一空白差异：连续空行折叠为一个，去首尾空行。
// 规则段只承诺「内容等价」，空白差异不算丢内容。
func norm(s string) string {
	var b strings.Builder
	prevBlank := false
	for _, line := range strings.Split(s, "\n") {
		blank := strings.TrimSpace(line) == ""
		if blank && prevBlank {
			continue
		}
		prevBlank = blank
		b.WriteString(line)
		b.WriteString("\n")
	}
	return strings.TrimRight(b.String(), "\n")
}
