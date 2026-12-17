package guard

import (
	"strings"
	"testing"
)

// Slug 的输出要能当文件名：不能有路径分隔符，不能构造 .. 逃逸。
func FuzzSlug(f *testing.F) {
	f.Add("正常标题")
	f.Add("with spaces and /slashes/")
	f.Add("..\\..\\escape")
	f.Add("超长" + strings.Repeat("字", 200))
	f.Fuzz(func(t *testing.T, name string) {
		s := Slug(name)
		if strings.ContainsAny(s, `/\`) {
			t.Fatalf("slug 含路径分隔符: %q", s)
		}
		if s == "." || s == ".." || strings.Contains(s, "..") {
			t.Fatalf("slug 含 ..: %q", s)
		}
	})
}

// 密钥扫描不能 panic；也不该把没有密钥的普通文本误报成密钥。
func FuzzScanSecrets(f *testing.F) {
	f.Add("普通中文内容，没有任何凭证。\n")
	f.Add("ghp_" + strings.Repeat("a", 40))
	f.Add("sk-proj-abc123 " + strings.Repeat("x", 30))
	f.Add("-----BEGIN RSA PRIVATE KEY-----\nabc\n-----END RSA PRIVATE KEY-----\n")
	f.Fuzz(func(t *testing.T, text string) {
		// 主要目标是「不 panic」；误报由单元测试的规则用例覆盖。
		_, _ = ScanSecrets(text)
	})
}
