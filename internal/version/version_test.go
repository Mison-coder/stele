package version

import "testing"

func TestGetAlwaysReportsVersionAndGo(t *testing.T) {
	info := Get()
	if info.Version == "" {
		t.Fatal("版本号不能为空")
	}
	if info.Go == "" {
		t.Fatal("Go 版本不能为空")
	}
}

func TestStringShape(t *testing.T) {
	origV, origC, origD := Version, Commit, Dirty
	defer func() { Version, Commit, Dirty = origV, origC, origD }()

	Version, Commit, Dirty = "1.2.3", "abcdef0", ""
	if got := Get().String(); got != "stele v1.2.3 (abcdef0)" {
		t.Fatalf("单行形式不对: %q", got)
	}
	Dirty = "true"
	if got := Get().String(); got != "stele v1.2.3 (abcdef0+dirty)" {
		t.Fatalf("dirty 标记不对: %q", got)
	}
	Commit = ""
	if got := Get().String(); got != "stele v1.2.3 (dirty)" {
		t.Fatalf("无 commit 时不该留空括号: %q", got)
	}
}

func TestDetailReportsTreeState(t *testing.T) {
	origV, origD := Version, Dirty
	defer func() { Version, Dirty = origV, origD }()
	Version, Dirty = "1.2.3", ""
	if got := Get().Detail(); !contains(got, "tree:   clean") {
		t.Fatalf("干净树应报 clean:\n%s", got)
	}
	Dirty = "true"
	if got := Get().Detail(); !contains(got, "tree:   modified") {
		t.Fatalf("改动过的树应报 modified:\n%s", got)
	}
}

func contains(haystack, needle string) bool {
	return len(haystack) >= len(needle) && (haystack == needle || indexOf(haystack, needle) >= 0)
}

func indexOf(h, n string) int {
	for i := 0; i+len(n) <= len(h); i++ {
		if h[i:i+len(n)] == n {
			return i
		}
	}
	return -1
}
