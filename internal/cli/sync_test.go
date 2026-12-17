package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// 本地 git 环境：避免污染真实配置，全部显式指定身份。
func gitEnv(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("本机没有 git，跳过 sync 测试")
	}
	t.Setenv("GIT_AUTHOR_NAME", "Test")
	t.Setenv("GIT_AUTHOR_EMAIL", "test@example.com")
	t.Setenv("GIT_COMMITTER_NAME", "Test")
	t.Setenv("GIT_COMMITTER_EMAIL", "test@example.com")
}

func TestSyncCommitsGlobalMemory(t *testing.T) {
	gitEnv(t)
	home, _ := setup(t)
	_, _, _ = runCLI(t, "", "add", "--scope", "global", "--title", "发版审批", "--when", "涉及生产发布时", "找小周。")

	code, out, errOut := runCLI(t, "", "sync", "--scope", "global")
	if code != 0 {
		t.Fatalf("sync 失败: code=%d out=%s err=%s", code, out, errOut)
	}
	// git 仓库在 global 目录里，锁文件必须被忽略。
	gdir := filepath.Join(home, "global")
	if _, err := os.Stat(filepath.Join(gdir, ".git")); err != nil {
		t.Fatal("sync 后应在 global 目录里存在 .git")
	}
	status := exec.Command("git", "status", "--porcelain")
	status.Dir = gdir
	status.Env = append(os.Environ(), "HOME="+home)
	if b, err := status.CombinedOutput(); err != nil || strings.TrimSpace(string(b)) != "" {
		t.Fatalf("sync 后工作区应干净: %v %s", err, b)
	}
	if !strings.Contains(out, "已同步") {
		t.Fatalf("输出应说明已同步:\n%s", out)
	}

	// 第二次没有变更。
	code, out, _ = runCLI(t, "", "sync", "--scope", "global")
	if code != 0 || !strings.Contains(out, "没有变更") {
		t.Fatalf("无变更时应提示: code=%d\n%s", code, out)
	}
}

func TestSyncRefusesSecrets(t *testing.T) {
	gitEnv(t)
	home, _ := setup(t)
	// 绕过 CLI 直接手写一个带密钥的文件（模拟人改的 / 别的工具写的）。
	dir := filepath.Join(home, "global")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "泄漏.md"), []byte("token ghp_AbCdEfGhIjKlMnOpQrStUvWxYz0123456789\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	code, _, errOut := runCLI(t, "", "sync", "--scope", "global")
	if code != 1 {
		t.Fatalf("带密钥应拒绝同步，code=%d", code)
	}
	if !strings.Contains(errOut, "泄漏.md") || !strings.Contains(errOut, "github_token") {
		t.Fatalf("应指出文件与规则名:\n%s", errOut)
	}
	if strings.Contains(errOut, "ghp_AbCdEf") {
		t.Fatalf("不应回显密钥原文:\n%s", errOut)
	}
	if _, err := os.Stat(filepath.Join(dir, ".git")); !os.IsNotExist(err) {
		t.Fatal("拒绝时不应初始化 git 仓库")
	}
}

func TestSyncPushToLocalBareRemote(t *testing.T) {
	gitEnv(t)
	_, _ = setup(t)
	// 本地裸仓库作为 remote，不触网。
	remote := filepath.Join(t.TempDir(), "remote.git")
	if out, err := exec.Command("git", "init", "-q", "--bare", remote).CombinedOutput(); err != nil {
		t.Fatalf("init bare: %v %s", err, out)
	}
	_, _, _ = runCLI(t, "", "add", "--scope", "global", "--title", "同步条目", "--when", "同步测试", "内容")

	code, _, errOut := runCLI(t, "", "sync", "--scope", "global", "--remote", remote, "--push")
	if code != 0 {
		t.Fatalf("sync --remote --push 失败: %s", errOut)
	}
	out, err := exec.Command("git", "--git-dir", remote, "log", "--oneline").CombinedOutput()
	if err != nil || !strings.Contains(string(out), "stele sync") {
		t.Fatalf("remote 应有提交: err=%v out=%s", err, out)
	}
}

func TestSyncDryRunDoesNotTouchRepo(t *testing.T) {
	gitEnv(t)
	home, _ := setup(t)
	_, _, _ = runCLI(t, "", "add", "--scope", "global", "--title", "干跑条目", "--when", "干跑测试", "内容")

	code, out, _ := runCLI(t, "", "sync", "--scope", "global", "--dry-run")
	if code != 0 || !strings.Contains(out, "dry-run") {
		t.Fatalf("dry-run 应成功且说明: code=%d\n%s", code, out)
	}
	if _, err := os.Stat(filepath.Join(home, "global", ".git")); !os.IsNotExist(err) {
		t.Fatal("dry-run 不应创建仓库")
	}
}

// sync 的提交范围必须等于扫描范围：非 .md 与子目录不得被 git add -A 顺带提交。
func TestSyncDoesNotCommitUnscannedFiles(t *testing.T) {
	gitEnv(t)
	home, _ := setup(t)
	dir := filepath.Join(home, "global")
	if err := os.MkdirAll(filepath.Join(dir, "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ok.md"), []byte("---\ntitle: 好\nwhen: 测试\n---\n\n内容\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("token ghp_AbCdEfGhIjKlMnOpQrStUvWxYz0123456789\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sub", "deep.md"), []byte("password: hunter2secret\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	code, _, errOut := runCLI(t, "", "sync", "--scope", "global")
	if code != 0 {
		t.Fatalf("sync 失败: %s", errOut)
	}
	out, err := exec.Command("git", "-C", dir, "ls-files").CombinedOutput()
	if err != nil {
		t.Fatal(err)
	}
	files := string(out)
	if strings.Contains(files, "notes.txt") || strings.Contains(files, "sub/deep.md") {
		t.Fatalf("未扫描的文件被提交了:\n%s", files)
	}
	if !strings.Contains(files, "ok.md") {
		t.Fatalf("应提交已扫描的 ok.md:\n%s", files)
	}
}
