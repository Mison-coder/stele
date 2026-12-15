package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeGlobalFile(t *testing.T, home, name, content string) {
	t.Helper()
	dir := filepath.Join(home, "global")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestDoctorFixRebuildsIndex(t *testing.T) {
	home, _ := setup(t)
	writeGlobalFile(t, home, "user_with_fm.md", "---\nname: 有头\ndescription: 已有记忆\ntype: user\n---\n\n正文一\n")
	writeGlobalFile(t, home, "project_loose.md", "散落的手写记忆\n第二行\n")
	writeGlobalFile(t, home, "MEMORY.md", "# 手工索引\n- [已经不在了](user_gone.md) — 悬空\n")

	code, out, errOut := runCLI(t, "", "doctor", "--scope", "global")
	if code != 0 {
		t.Fatalf("doctor 退出码 = %d, stderr=%s", code, errOut)
	}
	for _, want := range []string{
		"global/project_loose.md: 未在 MEMORY.md 登记",
		"global/MEMORY.md: 索引指向不存在的文件 user_gone.md",
		"global/project_loose.md: 文件缺少 frontmatter",
		"共 4 个问题",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("缺少报告 %q:\n%s", want, out)
		}
	}

	code, _, errOut = runCLI(t, "", "doctor", "--scope", "global", "--fix")
	if code != 0 {
		t.Fatalf("doctor --fix 退出码 = %d, stderr=%s", code, errOut)
	}
	index, err := os.ReadFile(filepath.Join(home, "global", "MEMORY.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(index), "- [有头](user_with_fm.md) — 已有记忆") {
		t.Fatalf("索引没按文件重建:\n%s", index)
	}
	if !strings.Contains(string(index), "- [project_loose](project_loose.md) — 散落的手写记忆") {
		t.Fatalf("无 frontmatter 的文件没进索引:\n%s", index)
	}
	if strings.Contains(string(index), "手工索引") || strings.Contains(string(index), "user_gone.md") {
		t.Fatalf("重建应丢掉手工行与悬空链接:\n%s", index)
	}

	// 只剩缺 frontmatter 的问题，修掉后应报健康。
	if code, out, _ = runCLI(t, "", "doctor", "--scope", "global"); !strings.Contains(out, "共 1 个问题") {
		t.Fatalf("重建后应只剩 1 个问题:\n%s", out)
	}
	writeGlobalFile(t, home, "project_loose.md", "---\nname: 散落的手写记忆\ndescription: 散落的手写记忆\ntype: project\n---\n\n正文\n")
	if _, out, _ = runCLI(t, "", "doctor", "--scope", "global", "--fix"); !strings.Contains(out, "记忆目录健康") {
		t.Fatalf("应报健康:\n%s", out)
	}
}

func TestDoctorReportsSecretsAndOversize(t *testing.T) {
	home, _ := setup(t)
	lines := make([]string, 0, 210)
	for i := 0; i < 205; i++ {
		lines = append(lines, "- [n](manual_"+string(rune('a'+i%26))+".md)")
	}
	writeGlobalFile(t, home, "MEMORY.md", strings.Join(lines, "\n")+"\n")
	writeGlobalFile(t, home, "user_leak.md", "---\nname: 泄漏\ndescription: 泄漏\ntype: user\n---\n\ntoken ghp_AbCdEfGhIjKlMnOpQrStUvWxYz0123456789\n")

	code, out, _ := runCLI(t, "", "doctor", "--scope", "global")
	if code != 0 {
		t.Fatalf("doctor 退出码 = %d", code)
	}
	if !strings.Contains(out, "索引超过 200 行上限") {
		t.Fatalf("应报告索引超限:\n%s", out)
	}
	if !strings.Contains(out, "global/user_leak.md: 命中密钥规则 github_token") {
		t.Fatalf("应报告密钥命中:\n%s", out)
	}
	if strings.Contains(out, "ghp_AbCdEf") {
		t.Fatalf("doctor 不应回显密钥原文:\n%s", out)
	}

	code, out, _ = runCLI(t, "", "doctor", "--scope", "global", "--json")
	if code != 0 {
		t.Fatal("doctor --json 失败")
	}
	payload := decodeJSON(t, out)
	if payload["ok"] != false {
		t.Fatalf("ok 应为 false: %s", out)
	}
	if issues := payload["issues"].([]any); len(issues) < 3 {
		t.Fatalf("issues 太少: %v", issues)
	}

	// --fix 只重建索引，不清理密钥文件。
	if _, out, _ = runCLI(t, "", "doctor", "--scope", "global", "--fix"); !strings.Contains(out, "命中密钥规则 github_token") {
		t.Fatalf("--fix 不应自动清理密钥:\n%s", out)
	}
	// 重建后索引只剩两个真实文件，超限告警应当消失。
	if strings.Contains(out, "索引超过") {
		t.Fatalf("重建后不应再报超限:\n%s", out)
	}
}

func TestDoctorHealthyWhenEmpty(t *testing.T) {
	setup(t)
	code, out, _ := runCLI(t, "", "doctor", "--scope", "global")
	if code != 0 || !strings.Contains(out, "记忆目录健康") {
		t.Fatalf("空目录应健康: code=%d out=%s", code, out)
	}
}
