package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"stele/internal/guard"
)

// syncTimeout 给每条 git 子命令设上限：本地操作远小于这个值，
// push 遇到网络问题也不会无限挂住。
const syncTimeout = 60 * time.Second

// syncResult 是 stele sync 的 JSON 形态。
type syncResult struct {
	Dir       string `json:"dir"`
	Init      bool   `json:"init"`
	Remote    string `json:"remote,omitempty"`
	Committed bool   `json:"committed"`
	Commit    string `json:"commit,omitempty"`
	Pushed    bool   `json:"pushed"`
	Files     int    `json:"files"`
	DryRun    bool   `json:"dry_run"`
}

// runSync 把 global 作用域同步到一个私有 Git 仓库。
// 只碰 global 目录：project 记忆属于具体仓库，不该进个人同步仓库。
// 提交前对全部文件做密钥扫描——CLI 写入已经拦过，但人手改的文件绕过了那条路。
func (c *ctx) runSync(argv []string) int {
	p, err := parseFlags(flagSpec{
		"push": false, "dry-run": false, "json": false,
		"remote": true, "message": true, "scope": true,
	}, argv)
	if err != nil {
		return c.usage("%v", err)
	}
	if len(p.pos) > 0 {
		return c.usage("sync 不接受位置参数")
	}
	if sc := p.str("scope", "global"); sc != "global" {
		return c.usage("sync 只同步 global 作用域（project 记忆属于具体仓库，不放进个人同步仓库）")
	}
	dir := c.store.GlobalDir()
	dry := p.boolean("dry-run")

	// 1. 密钥扫描：人手改的文件不受写入守卫保护，提交前必须再扫一遍。
	files, secretHits := scanSyncSources(dir)
	if len(secretHits) > 0 {
		fmt.Fprintln(c.errw, "错误: 拒绝同步，以下文件命中密钥规则（原文不展示）：")
		for _, h := range secretHits {
			fmt.Fprintf(c.errw, "  %s: %s（第 %d 行）\n", h.file, h.rule, h.line)
		}
		fmt.Fprintln(c.errw, "先处理这些文件（移除凭证或改用手写占位），再重试。")
		return 1
	}

	res := syncResult{Dir: dir, Files: len(files), DryRun: dry}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return c.fail("创建全局目录失败: %v", err)
	}

	// 2. 没仓库就初始化，并忽略锁文件与临时文件。
	if _, err := os.Stat(filepath.Join(dir, ".git")); errors.Is(err, os.ErrNotExist) {
		res.Init = true
		if dry {
			fmt.Fprintf(c.out, "[dry-run] 将在 %s 初始化 git 仓库\n", dir)
		} else {
			if _, err := git(dir, "init", "-q"); err != nil {
				return c.fail("git init 失败: %v", err)
			}
		}
	}
	ignore := filepath.Join(dir, ".gitignore")
	if _, err := os.Stat(ignore); errors.Is(err, os.ErrNotExist) && !dry {
		if err := os.WriteFile(ignore, []byte(".stele.lock\n*.tmp\n.stele-trash-*\n"), 0o600); err != nil {
			return c.fail("写 .gitignore 失败: %v", err)
		}
	}

	// 3. --remote：没有就加，已有就改。
	remoteURL := strings.TrimSpace(p.str("remote", ""))
	if remoteURL != "" {
		res.Remote = remoteURL
		if !dry {
			if out, err := git(dir, "remote", "get-url", "origin"); err == nil {
				if strings.TrimSpace(out) != remoteURL {
					if _, err := git(dir, "remote", "set-url", "origin", remoteURL); err != nil {
						return c.fail("设置 remote 失败: %v", err)
					}
				}
			} else if _, err := git(dir, "remote", "add", "origin", remoteURL); err != nil {
				return c.fail("添加 remote 失败: %v", err)
			}
		}
	}

	// 4. 暂存并判断有没有变更。
	if dry {
		fmt.Fprintf(c.out, "[dry-run] 将提交 %d 个文件到 %s 的 git 仓库\n", len(files), dir)
		if p.boolean("push") {
			fmt.Fprintln(c.out, "[dry-run] 将推送到 origin")
		}
		return c.finishSync(res, p)
	}
	// 显式列出要提交的文件：与扫描清单严格一致，未扫描的内容进不了提交。
	args := []string{"add", "--"}
	for _, f := range files {
		args = append(args, f)
	}
	args = append(args, ".gitignore")
	if _, err := git(dir, args...); err != nil {
		return c.fail("git add 失败: %v", err)
	}
	if isCleanIndex(dir) {
		fmt.Fprintln(c.out, "没有变更，无需同步。")
		return c.finishSync(res, p)
	}

	// 5. 提交。
	msg := strings.TrimSpace(p.str("message", ""))
	if msg == "" {
		msg = "stele sync " + time.Now().Format("2006-01-02 15:04")
	}
	if _, err := git(dir, "commit", "-q", "-m", msg); err != nil {
		return c.fail("git commit 失败（可能需要先配置 git user.name / user.email）: %v", err)
	}
	res.Committed = true
	if out, err := git(dir, "rev-parse", "--short", "HEAD"); err == nil {
		res.Commit = strings.TrimSpace(out)
	}

	// 6. 推送（显式 --push 才做，永不 force）。
	if p.boolean("push") {
		if _, err := git(dir, "remote", "get-url", "origin"); err != nil {
			return c.fail("--push 需要先配置 remote：stele sync --remote <私有仓库地址>")
		}
		args := []string{"push"}
		if branch, err := git(dir, "symbolic-ref", "--short", "HEAD"); err == nil && strings.TrimSpace(branch) != "" {
			// 首次推送需要建立上游跟踪，否则 git 会要求先 --set-upstream。
			args = append(args, "--set-upstream", "origin", strings.TrimSpace(branch))
		}
		if _, err := git(dir, args...); err != nil {
			return c.fail("git push 失败: %v", err)
		}
		res.Pushed = true
	}

	if !p.boolean("json") {
		fmt.Fprintf(c.out, "已同步 %d 个文件到 %s（commit %s）\n", res.Files, dir, res.Commit)
		if res.Pushed {
			fmt.Fprintln(c.out, "已推送到 origin。")
		} else if remoteURL == "" {
			fmt.Fprintln(c.out, "尚未推送；加 --push 可推到 origin。")
		}
	}
	return c.finishSync(res, p)
}

func (c *ctx) finishSync(res syncResult, p *parsed) int {
	if p.boolean("json") {
		return c.writeJSON(res)
	}
	return 0
}

// scanSyncSources 列出 global 作用域要提交的文件，并做密钥扫描。
// 只认顶层的 .md：sync 提交范围与扫描范围必须一致——
// 若用 git add -A，则 notes.txt、子目录里未经扫描的文件会被一并提交。
func scanSyncSources(dir string) ([]string, []struct {
	file, rule string
	line       int
}) {
	var files []string
	var hits []struct {
		file, rule string
		line       int
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, nil
	}
	for _, e := range entries {
		if e.IsDir() || strings.HasPrefix(e.Name(), ".") || !strings.EqualFold(filepath.Ext(e.Name()), ".md") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		files = append(files, e.Name())
		if f, hit := guard.ScanSecrets(string(raw)); hit {
			hits = append(hits, struct {
				file, rule string
				line       int
			}{e.Name(), f.Rule, f.Line})
		}
	}
	sort.Strings(files)
	return files, hits
}

// git 在 dir 里跑一条 git 子命令，带超时。
func git(dir string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), syncTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	// 非交互，避免卡在凭据提示上。
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			return "", err
		}
		return string(out), errors.New(msg)
	}
	return string(out), nil
}

// isCleanIndex 报告暂存区是否没有改动。
func isCleanIndex(dir string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), syncTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "diff", "--cached", "--quiet")
	cmd.Dir = dir
	err := cmd.Run()
	return err == nil
}
