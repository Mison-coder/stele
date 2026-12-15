package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func runCLI(t *testing.T, stdin string, args ...string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := run(args, &out, &errOut, strings.NewReader(stdin))
	return code, out.String(), errOut.String()
}

// setup 准备独立的 MEM_HOME、工作目录（默认非 git 仓库），并把进程切过去。
func setup(t *testing.T) (string, string) {
	t.Helper()
	home := t.TempDir()
	work := t.TempDir()
	t.Setenv("MEM_HOME", home)
	t.Chdir(work)
	return home, work
}

func decodeJSON(t *testing.T, raw string) map[string]any {
	t.Helper()
	var payload map[string]any
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		t.Fatalf("JSON 解析失败: %v\n%s", err, raw)
	}
	return payload
}

func TestWriteCatRmRoundTrip(t *testing.T) {
	home, _ := setup(t)

	code, out, errOut := runCLI(t, "", "write", "--scope", "global", "--type", "user",
		"--name", "缩进偏好", "--desc", "写代码时触发", "统一用 tabs")
	if code != 0 {
		t.Fatalf("write 退出码 = %d, stderr=%s", code, errOut)
	}
	file := "user_缩进偏好.md"
	if !strings.Contains(out, "已写入 global/"+file+"（etag ") || !strings.Contains(out, "索引 1 行）") {
		t.Fatalf("write 输出不对: %q", out)
	}
	if _, err := os.Stat(filepath.Join(home, "global", file)); err != nil {
		t.Fatalf("文件没落盘: %v", err)
	}

	code, out, errOut = runCLI(t, "", "ls", "--scope", "global", "--json")
	if code != 0 {
		t.Fatalf("ls 退出码 = %d, stderr=%s", code, errOut)
	}
	payload := decodeJSON(t, out)
	global, ok := payload["global"].(map[string]any)
	if !ok {
		t.Fatalf("JSON 缺 global: %s", out)
	}
	if payload["project"] != nil {
		t.Fatalf("非仓库目录 project 应为 null: %s", out)
	}
	if !strings.Contains(global["index"].(string), "- [缩进偏好]("+file+") — 写代码时触发") {
		t.Fatalf("索引内容不对: %v", global["index"])
	}
	entries := global["entries"].([]any)
	if len(entries) != 1 {
		t.Fatalf("entries = %v", entries)
	}
	entry := entries[0].(map[string]any)
	etag := entry["etag"].(string)
	if len(etag) != 12 || entry["age"] != "today" || entry["type"] != "user" {
		t.Fatalf("entry 字段不对: %v", entry)
	}

	code, out, errOut = runCLI(t, "", "cat", "--scope", "global", file, "--json")
	if code != 0 {
		t.Fatalf("cat 退出码 = %d, stderr=%s", code, errOut)
	}
	var catEntries []any
	if err := json.Unmarshal([]byte(out), &catEntries); err != nil {
		t.Fatalf("cat --json 应为数组: %v\n%s", err, out)
	}
	if len(catEntries) != 1 {
		t.Fatalf("cat entries = %v", catEntries)
	}
	body := catEntries[0].(map[string]any)["body"].(string)
	if body != "统一用 tabs" {
		t.Fatalf("body = %q", body)
	}

	code, out, _ = runCLI(t, "", "cat", "--scope", "global", file)
	if code != 0 {
		t.Fatalf("cat 文本退出码 = %d", code)
	}
	for _, want := range []string{"# 缩进偏好 (global/" + file + ")", "type: user | age: today | etag: " + etag, "description: 写代码时触发", "统一用 tabs"} {
		if !strings.Contains(out, want) {
			t.Fatalf("cat 文本缺少 %q:\n%s", want, out)
		}
	}

	// 不带 etag 重复写入必须被拒。
	code, _, errOut = runCLI(t, "", "write", "--scope", "global", "--type", "user", "--name", "缩进偏好", "改成 spaces")
	if code != 1 {
		t.Fatalf("重复写入退出码 = %d, want 1", code)
	}
	if !strings.Contains(errOut, "先读再写") {
		t.Fatalf("错误信息应提示先读再写: %s", errOut)
	}

	// 错误 etag 被拒。
	code, _, errOut = runCLI(t, "", "write", "--scope", "global", "--type", "user", "--name", "缩进偏好",
		"--file", file, "--etag", "000000000000", "改成 spaces")
	if code != 1 || !strings.Contains(errOut, "etag 不匹配") {
		t.Fatalf("期望 etag 冲突: code=%d stderr=%s", code, errOut)
	}

	// 正确 etag 可以更新。
	code, out, errOut = runCLI(t, "", "write", "--scope", "global", "--type", "user", "--name", "缩进偏好",
		"--file", file, "--etag", etag, "改成 spaces")
	if code != 0 {
		t.Fatalf("正确 etag 更新失败: code=%d stderr=%s", code, errOut)
	}
	if strings.Contains(out, "etag "+etag) {
		t.Fatal("更新后 etag 应当变化")
	}

	// rm 必须带 etag。
	if code, _, _ = runCLI(t, "", "rm", "--scope", "global", file); code != 2 {
		t.Fatalf("缺少 --etag 的 rm 退出码 = %d, want 2", code)
	}
	if code, _, _ = runCLI(t, "", "rm", "--scope", "global", "--etag", etag, file); code != 1 {
		t.Fatalf("错误 etag 的 rm 退出码 = %d, want 1", code)
	}

	code, out, _ = runCLI(t, "", "ls", "--scope", "global", "--json")
	fresh := decodeJSON(t, out)["global"].(map[string]any)["entries"].([]any)[0].(map[string]any)["etag"].(string)
	code, out, errOut = runCLI(t, "", "rm", "--scope", "global", "--etag", fresh, file)
	if code != 0 || !strings.Contains(out, "已删除 global/"+file) {
		t.Fatalf("rm 失败: code=%d out=%s stderr=%s", code, out, errOut)
	}
	if _, err := os.Stat(filepath.Join(home, "global", file)); !os.IsNotExist(err) {
		t.Fatal("文件没被删除")
	}

	code, out, _ = runCLI(t, "", "ls", "--scope", "global")
	if !strings.Contains(out, "（暂无记忆）") {
		t.Fatalf("删除后应为空索引: %s", out)
	}
}

func TestWriteStdinAndFind(t *testing.T) {
	setup(t)
	if code, _, errOut := runCLI(t, "来自标准输入的正文", "write", "--scope", "global", "--type", "project",
		"--name", "发版审批", "--desc", "生产发布时触发", "--stdin"); code != 0 {
		t.Fatalf("stdin 写入失败: %s", errOut)
	}
	if code, _, _ := runCLI(t, "x", "write", "--scope", "global", "--type", "project",
		"--name", "发版审批", "--stdin", "额外正文"); code != 2 {
		t.Fatalf("--stdin 与位置参数同时出现应算用法错误")
	}

	_, out, _ := runCLI(t, "", "find", "--scope", "global", "生产发布")
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 1 {
		t.Fatalf("find 输出 = %q", out)
	}
	if !strings.Contains(lines[0], "global/project_发版审批.md") || !strings.Contains(lines[0], "发版审批 — 生产发布时触发") {
		t.Fatalf("find 输出不对: %q", lines[0])
	}

	code, out, _ := runCLI(t, "", "find", "--scope", "global", "--json", "--limit", "1", "生产")
	if code != 0 {
		t.Fatal("find --json 失败")
	}
	results := decodeJSON(t, out)["results"].([]any)
	if len(results) != 1 {
		t.Fatalf("limit 未生效: %v", results)
	}
	if results[0].(map[string]any)["score"].(float64) <= 0 {
		t.Fatalf("分数应为正: %v", results[0])
	}

	if code, _, _ := runCLI(t, "", "find", "--scope", "global"); code != 2 {
		t.Fatalf("缺少关键词应算用法错误")
	}
	if code, _, _ := runCLI(t, "", "find", "--scope", "global", "--limit", "0", "x"); code != 2 {
		t.Fatalf("非法 limit 应算用法错误")
	}
}

func TestProjectScopeRequiresRepo(t *testing.T) {
	_, work := setup(t)

	code, _, errOut := runCLI(t, "", "ls", "--scope", "project")
	if code != 1 || !strings.Contains(errOut, "--scope global") || !strings.Contains(errOut, "git init") {
		t.Fatalf("非仓库应给出可操作提示: code=%d stderr=%s", code, errOut)
	}
	code, _, errOut = runCLI(t, "", "write", "--type", "user", "--name", "x", "正文")
	if code != 1 || !strings.Contains(errOut, "--scope global") {
		t.Fatalf("默认 project 作用域应失败: code=%d stderr=%s", code, errOut)
	}

	// 无参数 mem 在非仓库里只输出 global，并附可用动作。
	code, out, _ := runCLI(t, "")
	if code != 0 {
		t.Fatalf("mem 无参数退出码 = %d", code)
	}
	if !strings.Contains(out, "# Global Memory Index ("+filepath.Join(os.Getenv("MEM_HOME"), "global")+")") {
		t.Fatalf("缺少 global 索引标题:\n%s", out)
	}
	if strings.Contains(out, "# Project Memory Index") {
		t.Fatalf("非仓库不应有 project 段落:\n%s", out)
	}
	for _, action := range []string{"mem ls", "mem cat", "mem write", "mem rm", "mem find", "mem doctor"} {
		if !strings.Contains(out, action) {
			t.Fatalf("可用动作缺少 %q:\n%s", action, out)
		}
	}

	// 仓库里 project 可用，且与 global 一起出现在 all 里。
	gitDir := filepath.Join(work, ".git")
	if err := os.MkdirAll(gitDir, 0o755); err != nil {
		t.Fatal(err)
	}
	config := "[remote \"origin\"]\n\turl = https://github.com/example/repo.git\n"
	if err := os.WriteFile(filepath.Join(gitDir, "config"), []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, errOut = runCLI(t, "", "write", "--type", "project", "--name", "仓库约定", "发版前找小周")
	if code != 0 {
		t.Fatalf("仓库内写入失败: %s", errOut)
	}
	code, out, _ = runCLI(t, "", "ls", "--json")
	payload := decodeJSON(t, out)
	if payload["project"] == nil {
		t.Fatalf("仓库内 project 不应为 null: %s", out)
	}
	dir := payload["project"].(map[string]any)["dir"].(string)
	if ok, _ := regexp.MatchString(`[/\\][0-9A-Za-z-]+-[0-9a-f]{8}$`, dir); !ok {
		t.Fatalf("project 目录应为 <slug>-<8 位 hash>: %s", dir)
	}
	code, out, _ = runCLI(t, "", "ls")
	if !strings.Contains(out, "# Project Memory Index") || !strings.Contains(out, "# Global Memory Index") {
		t.Fatalf("all 应包含两个索引:\n%s", out)
	}
}

func TestSecretBlockedAndPrivateStripped(t *testing.T) {
	setup(t)
	secret := "sk-ant-api03-AaBbCcDdEeFfGgHh"
	code, _, errOut := runCLI(t, "", "write", "--scope", "global", "--type", "user", "--name", "泄漏", "token "+secret)
	if code != 1 {
		t.Fatalf("密钥应被拒绝: code=%d stderr=%s", code, errOut)
	}
	if !strings.Contains(errOut, "anthropic_key") {
		t.Fatalf("应报告规则名: %s", errOut)
	}
	if strings.Contains(errOut, secret) {
		t.Fatalf("错误信息不应回显原文: %s", errOut)
	}

	code, _, errOut = runCLI(t, "", "write", "--scope", "global", "--type", "user", "--name", "隐私",
		"公开部分\n<private>不该落盘的内容</private>\n结尾")
	if code != 0 {
		t.Fatalf("剥离 private 后应成功: %s", errOut)
	}
	_, out, _ := runCLI(t, "", "cat", "--scope", "global", "user_隐私.md")
	if strings.Contains(out, "不该落盘的内容") {
		t.Fatalf("<private> 没被剔除:\n%s", out)
	}
	if !strings.Contains(out, "公开部分") || !strings.Contains(out, "结尾") {
		t.Fatalf("正文被误删:\n%s", out)
	}
}

func TestCatLimitsAndMissingFile(t *testing.T) {
	home, _ := setup(t)
	for _, name := range []string{"user_a.md", "user_b.md"} {
		if err := os.MkdirAll(filepath.Join(home, "global"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(home, "global", name), []byte("正文 "+name+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	code, _, errOut := runCLI(t, "", "cat", "--scope", "global", "user_missing.md")
	if code != 1 {
		t.Fatalf("缺文件退出码 = %d", code)
	}
	if !strings.Contains(errOut, "user_a.md") || !strings.Contains(errOut, "user_b.md") {
		t.Fatalf("错误信息应列出现有文件: %s", errOut)
	}

	args := []string{"cat", "--scope", "global"}
	for i := 0; i < 6; i++ {
		args = append(args, "f"+string(rune('a'+i))+".md")
	}
	if code, _, _ := runCLI(t, "", args...); code != 2 {
		t.Fatalf("超过 5 个文件应算用法错误，得到 %d", code)
	}

	code, out, _ := runCLI(t, "", "cat", "--scope", "global", "user_a.md", "user_b.md")
	if code != 0 {
		t.Fatalf("cat 多文件失败")
	}
	if !strings.Contains(out, "\n---\n") {
		t.Fatalf("多文件之间应有分隔线:\n%s", out)
	}
}

func TestVersionAndUsageErrors(t *testing.T) {
	setup(t)
	code, out, _ := runCLI(t, "", "version")
	if code != 0 || strings.TrimSpace(out) != "mem v0.1.0" {
		t.Fatalf("version 输出 = %q, code=%d", out, code)
	}
	if code, _, _ := runCLI(t, "", "nope"); code != 2 {
		t.Fatalf("未知命令应算用法错误")
	}
	if code, _, _ := runCLI(t, "", "ls", "--scope", "bogus"); code != 2 {
		t.Fatalf("非法 scope 应算用法错误")
	}
	if code, _, _ := runCLI(t, "", "ls", "--nope"); code != 2 {
		t.Fatalf("未知参数应算用法错误")
	}
	if code, _, _ := runCLI(t, "", "write", "--scope", "global", "--type", "bogus", "--name", "x", "正文"); code != 2 {
		t.Fatalf("非法 type 应算用法错误")
	}
	if code, _, _ := runCLI(t, "", "write", "--scope", "global", "--type", "user", "--name", "x"); code != 2 {
		t.Fatalf("空正文应算用法错误")
	}
	if code, _, _ := runCLI(t, "", "help"); code != 0 {
		t.Fatalf("help 应返回 0")
	}
}

func TestHelpFlagsAndManifestWithEmptyIndex(t *testing.T) {
	home, _ := setup(t)
	for _, arg := range []string{"help", "-h", "--help"} {
		code, out, _ := runCLI(t, "", arg)
		if code != 0 || !strings.Contains(out, "mem ls") {
			t.Fatalf("%s 应输出帮助: code=%d", arg, code)
		}
	}

	// 有文件但索引为空时，--manifest 仍应列出清单。
	writeGlobalFile(t, home, "user_orphan.md", "---\nname: 孤儿\ndescription: 没登记\ntype: user\n---\n\n正文\n")
	code, out, _ := runCLI(t, "", "ls", "--scope", "global", "--manifest")
	if code != 0 {
		t.Fatalf("ls 退出码 = %d", code)
	}
	if !strings.Contains(out, "（暂无记忆）") {
		t.Fatalf("空索引应提示暂无记忆:\n%s", out)
	}
	if !strings.Contains(out, "user_orphan.md  user  today  ") {
		t.Fatalf("空索引时清单也要打印:\n%s", out)
	}
}
