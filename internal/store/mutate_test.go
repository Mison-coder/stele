package store

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

func newTestScope(t *testing.T) *Scope {
	t.Helper()
	root := t.TempDir()
	return New(root, root).GlobalScope()
}

func sampleDoc() Doc {
	return Doc{
		Name:        "发版审批",
		Description: "涉及生产发布时触发",
		Type:        "project",
		Body:        "发版前找小周审批。",
	}
}

func TestWriteCreatesFileAndIndex(t *testing.T) {
	sc := newTestScope(t)
	doc := sampleDoc()
	res, err := sc.Write(WriteRequest{File: "project_release.md", Doc: doc})
	if err != nil {
		t.Fatalf("Write: %v", err)
	}
	if res.ETag == "" || len(res.ETag) != 12 {
		t.Fatalf("etag = %q", res.ETag)
	}
	if res.IndexLines != 1 {
		t.Fatalf("index lines = %d", res.IndexLines)
	}
	data, err := os.ReadFile(sc.FilePath("project_release.md"))
	if err != nil {
		t.Fatal(err)
	}
	if ETag(data) != res.ETag {
		t.Fatal("返回的 etag 与落盘内容不一致")
	}
	index, err := sc.Index()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(index, "- [发版审批](project_release.md) — 涉及生产发布时触发") {
		t.Fatalf("索引内容不对:\n%s", index)
	}
}

func TestWriteRejectsOverwriteWithoutETag(t *testing.T) {
	sc := newTestScope(t)
	if _, err := sc.Write(WriteRequest{File: "project_a.md", Doc: sampleDoc()}); err != nil {
		t.Fatal(err)
	}
	doc := sampleDoc()
	doc.Body = "改过的正文"

	// 不带 --file 的重复写入（Update=false）视为新建，必须拒绝覆盖。
	if _, err := sc.Write(WriteRequest{File: "project_a.md", Doc: doc}); !errors.Is(err, ErrFileExists) {
		t.Fatalf("err = %v, want ErrFileExists", err)
	}
	// 带 --file 但不带 etag。
	if _, err := sc.Write(WriteRequest{File: "project_a.md", Doc: doc, Update: true}); !errors.Is(err, ErrETagRequired) {
		t.Fatalf("err = %v, want ErrETagRequired", err)
	}
	// 错误 etag。
	err := func() error {
		_, err := sc.Write(WriteRequest{File: "project_a.md", ETag: "deadbeef0000", Doc: doc, Update: true})
		return err
	}()
	if !errors.Is(err, ErrETagMismatch) {
		t.Fatalf("err = %v, want ErrETagMismatch", err)
	}
	var mismatch *ETagMismatchError
	if !errors.As(err, &mismatch) || len(mismatch.Current) != 12 {
		t.Fatalf("当前 etag 未带回: %v", err)
	}

	entry, err := sc.Read("project_a.md")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sc.Write(WriteRequest{File: "project_a.md", ETag: entry.ETag, Doc: doc, Update: true}); err != nil {
		t.Fatalf("正确 etag 应写入成功: %v", err)
	}
	updated, err := sc.Read("project_a.md")
	if err != nil {
		t.Fatal(err)
	}
	if updated.ETag == entry.ETag {
		t.Fatal("内容变了 etag 应当变")
	}
	if updated.Doc.Body != "改过的正文" {
		t.Fatalf("body = %q", updated.Doc.Body)
	}
	if tops := strings.Count(mustIndex(t, sc), "(project_a.md)"); tops != 1 {
		t.Fatalf("索引里出现 %d 次，want 1:\n%s", tops, mustIndex(t, sc))
	}
}

func TestWriteUpdateMissingFile(t *testing.T) {
	sc := newTestScope(t)
	if _, err := sc.Write(WriteRequest{File: "project_missing.md", ETag: "aaaaaaaaaaaa", Doc: sampleDoc(), Update: true}); !errors.Is(err, ErrFileNotExists) {
		t.Fatalf("err = %v, want ErrFileNotExists", err)
	}
}

func TestRemoveRequiresMatchingETag(t *testing.T) {
	sc := newTestScope(t)
	res, err := sc.Write(WriteRequest{File: "project_b.md", Doc: sampleDoc()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sc.Remove("project_b.md", "000000000000"); !errors.Is(err, ErrETagMismatch) {
		t.Fatalf("err = %v, want ErrETagMismatch", err)
	}
	if _, err := sc.Remove("project_b.md", ""); !errors.Is(err, ErrETagRequired) {
		t.Fatalf("err = %v, want ErrETagRequired", err)
	}
	if _, err := os.Stat(sc.FilePath("project_b.md")); err != nil {
		t.Fatalf("错误的 etag 不应删文件: %v", err)
	}
	if _, err := sc.Remove("project_b.md", res.ETag); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if _, err := os.Stat(sc.FilePath("project_b.md")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("文件应已删除")
	}
	if strings.Contains(mustIndex(t, sc), "project_b.md") {
		t.Fatalf("索引里还留着已删文件:\n%s", mustIndex(t, sc))
	}
}

func TestWriteReportsIndexOverLimitWithoutTruncating(t *testing.T) {
	sc := newTestScope(t)
	if err := sc.Ensure(); err != nil {
		t.Fatal(err)
	}
	lines := make([]string, 0, IndexMaxLines+5)
	for i := 0; i < IndexMaxLines+5; i++ {
		lines = append(lines, fmt.Sprintf("- [手工 %d](manual_%d.md)", i, i))
	}
	prefill := strings.Join(lines, "\n") + "\n"
	if err := os.WriteFile(sc.IndexPath(), []byte(prefill), 0o600); err != nil {
		t.Fatal(err)
	}

	res, err := sc.Write(WriteRequest{File: "project_new.md", Doc: sampleDoc()})
	if err != nil {
		t.Fatalf("超限也应照常写入: %v", err)
	}
	if res.Warning == "" {
		t.Fatal("超限应返回警告")
	}
	index := mustIndex(t, sc)
	if got := len(SplitIndexLines(index)); got != IndexMaxLines+6 {
		t.Fatalf("索引行数 = %d, 不应被截断", got)
	}
	if !strings.Contains(index, "(project_new.md)") {
		t.Fatal("新条目没写进索引")
	}
}

func TestConcurrentWritesKeepIndexConsistent(t *testing.T) {
	sc := newTestScope(t)
	const n = 20

	var wg sync.WaitGroup
	errs := make(chan error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			doc := Doc{
				Name:        fmt.Sprintf("并发条目 %02d", i),
				Description: "并发写入测试",
				Type:        "project",
				Body:        strings.Repeat("正文", i+1),
			}
			_, err := sc.Write(WriteRequest{File: fmt.Sprintf("project_conc%02d.md", i), Doc: doc})
			errs <- err
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("并发写入失败: %v", err)
		}
	}

	entries, err := sc.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(entries) != n {
		t.Fatalf("文件数 = %d, want %d", len(entries), n)
	}
	index := mustIndex(t, sc)
	if got := len(IndexTargets(index)); got != n {
		t.Fatalf("索引条目 = %d, want %d:\n%s", got, n, index)
	}
	seen := make(map[string]bool, n)
	for _, target := range IndexTargets(index) {
		if seen[target] {
			t.Fatalf("索引里 %s 重复出现", target)
		}
		seen[target] = true
	}
	for _, e := range entries {
		data, err := os.ReadFile(sc.FilePath(e.File))
		if err != nil {
			t.Fatalf("%s 损坏: %v", e.File, err)
		}
		if ETag(data) != e.ETag {
			t.Fatalf("%s etag 与内容不一致", e.File)
		}
		if !strings.HasPrefix(string(data), "---\nname: ") {
			t.Fatalf("%s 内容被写坏:\n%s", e.File, data)
		}
	}
}

// 记忆目录本身是软链是合法用法（把 ~/.mem/global 链到私有仓库），应当正常读写。
func TestWriteFollowsSymlinkedScopeRoot(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.Symlink(outside, New(root, root).GlobalDir()); err != nil {
		t.Skipf("当前环境不支持软链: %v", err)
	}
	sc := New(root, root).GlobalScope()
	if _, err := sc.Write(WriteRequest{File: "project_x.md", Doc: sampleDoc()}); err != nil {
		t.Fatalf("作用域根目录是软链时应允许写入: %v", err)
	}
	if _, err := os.Stat(filepath.Join(outside, "project_x.md")); err != nil {
		t.Fatalf("文件应落在软链指向的真实目录里: %v", err)
	}
}

// 但目录内出现软链就必须拒绝：那是把写入引到记忆目录之外的路径。
func TestWriteRejectsSymlinkInsideScope(t *testing.T) {
	root := t.TempDir()
	sc := New(root, root).GlobalScope()
	if err := sc.Ensure(); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(sc.Dir, "link.md")); err != nil {
		t.Skipf("当前环境不支持软链: %v", err)
	}
	if _, err := sc.Write(WriteRequest{File: "link.md", Doc: sampleDoc()}); err == nil {
		t.Fatal("目标文件是软链时必须拒绝写入")
	}
}

// 索引文件不能被大小写变体绕过：APFS 默认大小写不敏感，
// memory.md 与 MEMORY.md 是同一个文件，覆盖它等于毁掉索引。
func TestWriteRejectsIndexCaseVariants(t *testing.T) {
	sc := New(t.TempDir(), t.TempDir()).GlobalScope()
	if err := sc.Ensure(); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"memory.md", "Memory.md", "MEMORY.MD"} {
		if _, err := sc.Write(WriteRequest{File: name, ETag: "x", Doc: sampleDoc(), Update: true}); err == nil {
			t.Fatalf("%s 必须被拒绝", name)
		}
	}
}

func mustIndex(t *testing.T, sc *Scope) string {
	t.Helper()
	index, err := sc.Index()
	if err != nil {
		t.Fatal(err)
	}
	return index
}

func TestFileAndDirPermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows 不使用 unix 权限位")
	}
	sc := newTestScope(t)
	if _, err := sc.Write(WriteRequest{File: "project_perm.md", Doc: sampleDoc()}); err != nil {
		t.Fatal(err)
	}
	check := func(path string, want os.FileMode) {
		t.Helper()
		fi, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if got := fi.Mode().Perm(); got != want {
			t.Fatalf("%s 权限 = %o, want %o", path, got, want)
		}
	}
	check(sc.Dir, 0o700)
	check(sc.FilePath("project_perm.md"), 0o600)
	check(sc.IndexPath(), 0o600)
	check(sc.FilePath(lockFileName), 0o600)
}
