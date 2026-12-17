package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 基准不是炫技：这几个操作在 agent 的热路径上——
// 每次会话开始跑 ls，每次写入跑 add，每次收尾可能跑 doctor。
// 冷启动超过几十毫秒，agent 就会「忘了」去跑它。
func BenchmarkLs(b *testing.B) {
	dir := b.TempDir()
	b.Setenv("STELE_HOME", dir)
	if err := seedMemories(dir, 50); err != nil {
		b.Fatal(err)
	}
	restore := quiet()
	defer restore()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if code := Run([]string{"ls"}); code != 0 {
			b.Fatalf("ls 退出码 %d", code)
		}
	}
}

func BenchmarkAdd(b *testing.B) {
	dir := b.TempDir()
	b.Setenv("STELE_HOME", dir)
	restore := quiet()
	defer restore()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		title := fmt.Sprintf("基准第 %d 条", i)
		if code := Run([]string{"add", "--scope", "global", "--title", title, "--when", "基准", "内容"}); code != 0 {
			b.Fatalf("add 退出码 %d", code)
		}
	}
}

func BenchmarkDoctor(b *testing.B) {
	dir := b.TempDir()
	b.Setenv("STELE_HOME", dir)
	if err := seedMemories(dir, 100); err != nil {
		b.Fatal(err)
	}
	restore := quiet()
	defer restore()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if code := Run([]string{"doctor", "--json"}); code != 0 && code != 1 {
			b.Fatalf("doctor 退出码 %d", code)
		}
	}
}

func BenchmarkFind(b *testing.B) {
	dir := b.TempDir()
	b.Setenv("STELE_HOME", dir)
	if err := seedMemories(dir, 200); err != nil {
		b.Fatal(err)
	}
	restore := quiet()
	defer restore()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if code := Run([]string{"find", "部署"}); code != 0 && code != 1 {
			b.Fatalf("find 退出码 %d", code)
		}
	}
}

// seedMemories 在 global 作用域里直接铺文件（不经 CLI，避免测量噪声）。
func seedMemories(dir string, n int) error {
	g := filepath.Join(dir, "global")
	if err := os.MkdirAll(g, 0o700); err != nil {
		return err
	}
	for i := 0; i < n; i++ {
		body := strings.Join([]string{
			"---",
			fmt.Sprintf("title: 记忆第 %d 条", i),
			"when: 涉及部署或发布时",
			"---",
			"",
			fmt.Sprintf("第 %d 条记忆的正文，包含部署相关关键词。", i),
			"",
		}, "\n")
		name := fmt.Sprintf("记忆第_%d_条.md", i)
		if err := os.WriteFile(filepath.Join(g, name), []byte(body), 0o600); err != nil {
			return err
		}
	}
	return nil
}

// quiet 把 CLI 的输出重定向到 io.Discard 并返回还原函数。
// 基准要测的是逻辑，不是终端渲染。
func quiet() func() {
	oldOut, oldErr := stdout, stderr
	stdout, stderr = io.Discard, io.Discard
	return func() { stdout, stderr = oldOut, oldErr }
}
