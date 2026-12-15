package store

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func makeRepo(t *testing.T, root, origin string) {
	t.Helper()
	config := "[core]\n\tbare = false\n"
	if origin != "" {
		config += "[remote \"origin\"]\n\turl = " + origin + "\n\tfetch = +refs/heads/*:refs/remotes/origin/*\n"
	}
	writeFile(t, filepath.Join(root, ".git", "config"), config)
}

func makeWorktree(t *testing.T, mainRoot, name string) string {
	t.Helper()
	wtRoot := filepath.Join(t.TempDir(), name)
	gitDir := filepath.Join(mainRoot, ".git", "worktrees", name)
	writeFile(t, filepath.Join(gitDir, "commondir"), "../..\n")
	writeFile(t, filepath.Join(wtRoot, ".git"), "gitdir: "+gitDir+"\n")
	return wtRoot
}

func TestNormalizeRemoteURL(t *testing.T) {
	cases := map[string]string{
		"git@github.com:example/repo.git":         "github.com/example/repo",
		"https://github.com/example/repo.git":     "github.com/example/repo",
		"https://github.com/example/repo/":        "github.com/example/repo",
		"https://user:token@github.com/a/b.git":   "github.com/a/b",
		"ssh://git@github.com/example/repo.git":   "github.com/example/repo",
		"ssh://git@host:2222/group/proj.git":      "host:2222/group/proj",
		"  https://GitHub.com/Example/Repo.GIT  ": "github.com/example/repo.git",
	}
	for raw, want := range cases {
		if got := NormalizeRemoteURL(strings.TrimSpace(raw)); got != want {
			t.Errorf("NormalizeRemoteURL(%q) = %q, want %q", raw, got, want)
		}
	}
}

func TestRepoIDWithOriginIsStableFixture(t *testing.T) {
	main := filepath.Join(t.TempDir(), "myapp")
	makeRepo(t, main, "git@github.com:example/repo.git")

	repo, err := FindRepo(main)
	if err != nil {
		t.Fatalf("FindRepo: %v", err)
	}
	// 固定样例：identity = "origin:github.com/example/repo"，sha256 前缀 aaaf9920。
	if want := "myapp-aaaf9920"; repo.ID != want {
		t.Fatalf("repo ID = %q, want %q (identity 算法漂移)", repo.ID, want)
	}
	if repo.MainRoot != main {
		t.Fatalf("MainRoot = %q, want %q", repo.MainRoot, main)
	}
	if repo.CommonDir != filepath.Join(main, ".git") {
		t.Fatalf("CommonDir = %q", repo.CommonDir)
	}
}

func TestRepoIDSharesAcrossWorktrees(t *testing.T) {
	main := filepath.Join(t.TempDir(), "myapp")
	makeRepo(t, main, "https://github.com/example/repo.git")
	wt := makeWorktree(t, main, "feature-x")

	mainRepo, err := FindRepo(main)
	if err != nil {
		t.Fatalf("FindRepo(main): %v", err)
	}
	wtRepo, err := FindRepo(wt)
	if err != nil {
		t.Fatalf("FindRepo(worktree): %v", err)
	}
	sub := filepath.Join(wt, "sub", "dir")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	subRepo, err := FindRepo(sub)
	if err != nil {
		t.Fatalf("FindRepo(worktree subdir): %v", err)
	}
	if mainRepo.ID != wtRepo.ID || mainRepo.ID != subRepo.ID {
		t.Fatalf("worktree ID %q / %q != main ID %q", wtRepo.ID, subRepo.ID, mainRepo.ID)
	}
	if wtRepo.MainRoot != main {
		t.Fatalf("worktree MainRoot = %q, want %q", wtRepo.MainRoot, main)
	}
}

func TestRepoIDWithoutOriginUsesPath(t *testing.T) {
	main := filepath.Join(t.TempDir(), "Plain Repo")
	makeRepo(t, main, "")

	repo, err := FindRepo(main)
	if err != nil {
		t.Fatalf("FindRepo: %v", err)
	}
	if !strings.HasPrefix(repo.ID, "plain-repo-") {
		t.Fatalf("repo ID = %q, want prefix plain-repo-（上游对小写敏感）", repo.ID)
	}
	if len(repo.ID) != len("plain-repo-")+8 {
		t.Fatalf("repo ID = %q, want 8 hex chars suffix", repo.ID)
	}

	withOrigin := filepath.Join(t.TempDir(), "Plain Repo")
	makeRepo(t, withOrigin, "https://example.com/x/y.git")
	other, err := FindRepo(withOrigin)
	if err != nil {
		t.Fatalf("FindRepo: %v", err)
	}
	if other.ID == repo.ID {
		t.Fatalf("有 origin 与无 origin 应得到不同 ID，都是 %q", repo.ID)
	}
	if !strings.HasPrefix(other.ID, "plain-repo-") {
		t.Fatalf("slug 丢失: %q", other.ID)
	}
}

func TestFindRepoOutsideGit(t *testing.T) {
	dir := t.TempDir()
	if _, err := FindRepo(dir); !errors.Is(err, ErrNoRepo) {
		t.Fatalf("err = %v, want ErrNoRepo", err)
	}
}

func TestOriginURLParsing(t *testing.T) {
	config := `# comment
[core]
	repositoryformatversion = 0
[remote "upstream"]
	url = https://example.com/upstream.git
[remote "origin"]
	url = git@github.com:example/repo.git
	url = https://example.com/backup.git
[remote "origin2"]
	url = https://example.com/ignore.git
`
	if got := originURL(config); got != "git@github.com:example/repo.git" {
		t.Fatalf("originURL = %q", got)
	}
	if got := originURL("[core]\n\tbare = true\n"); got != "" {
		t.Fatalf("originURL = %q, want empty", got)
	}
}

func TestDirSlug(t *testing.T) {
	cases := map[string]string{
		"my_app":      "my-app",
		"a  b":        "a-b",
		"---x---":     "x",
		"中文项目":        "repo",
		"Proj.Name-2": "proj-name-2",
	}
	for in, want := range cases {
		if got := dirSlug(in); got != want {
			t.Errorf("dirSlug(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestRepoIDParityWithUpstream 锁定与上游 SMem 的逐字节一致性。
// 期望值由独立实现（Python hashlib + 相同归一化规则）算出，不是从本包反推。
func TestRepoIDParityWithUpstream(t *testing.T) {
	dir := t.TempDir()
	repo := filepath.Join(dir, "Widget") // 大写目录名：必须被小写成 widget
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	cases := []struct{ url, wantID string }{
		{"git@github.com:Acme/Widget.git", "widget-752c87b8"},
		{"https://github.com/Acme/Widget.git", "widget-752c87b8"},
		{"git@github.com:mison/Widget.git", "widget-bfd5389e"},
	}
	for _, c := range cases {
		cfg := "[core]\n\tbare = false\n[remote \"origin\"]\n\turl = " + c.url + "\n\tfetch = +refs/heads/*:refs/remotes/origin/*\n"
		if err := os.WriteFile(filepath.Join(repo, ".git", "config"), []byte(cfg), 0o600); err != nil {
			t.Fatal(err)
		}
		got, err := FindRepo(repo)
		if err != nil {
			t.Fatalf("%s: %v", c.url, err)
		}
		if got.ID != c.wantID {
			t.Fatalf("%s: repo-id = %q, 期望 %q（与上游不一致会让旧记忆搬不过来）", c.url, got.ID, c.wantID)
		}
	}

	// 无 origin 时退化为路径 identity。
	if err := os.WriteFile(filepath.Join(repo, ".git", "config"), []byte("[core]\n\tbare = false\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := FindRepo(repo)
	if err != nil {
		t.Fatal(err)
	}
	canon, _ := filepath.EvalSymlinks(repo)
	want := "widget-" + sha256hex8("path:"+filepath.ToSlash(filepath.Clean(canon)))
	if got.ID != want {
		t.Fatalf("无 origin 时 repo-id = %q, 期望 %q", got.ID, want)
	}
}

func sha256hex8(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])[:8]
}
