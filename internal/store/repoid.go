package store

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// ErrNoRepo 表示当前目录不在 git 仓库内。
var ErrNoRepo = errors.New("不在 git 仓库内")

// Repo 描述一次仓库识别结果。
type Repo struct {
	// MainRoot 是主仓库工作区根目录；worktree 归到它。
	MainRoot string
	// CommonDir 是 git common dir，通常是 <主根>/.git。
	CommonDir string
	// ID 是 <主根名 slug>-<identity 的 sha256 前 8 位>。
	ID string
}

// FindRepo 从 start 向上查找 .git，并解析出主仓库。
func FindRepo(start string) (*Repo, error) {
	abs, err := filepath.Abs(start)
	if err != nil {
		return nil, err
	}
	dotGit, err := findDotGit(abs)
	if err != nil {
		return nil, err
	}
	common, mainRoot, err := resolveCommonDir(dotGit)
	if err != nil {
		return nil, err
	}
	id, err := repoID(mainRoot, common)
	if err != nil {
		return nil, err
	}
	return &Repo{MainRoot: mainRoot, CommonDir: common, ID: id}, nil
}

func findDotGit(dir string) (string, error) {
	for {
		candidate := filepath.Join(dir, ".git")
		if _, err := os.Lstat(candidate); err == nil {
			return candidate, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", ErrNoRepo
		}
		dir = parent
	}
}

// resolveCommonDir 返回 common dir 与主仓库根目录。
func resolveCommonDir(dotGit string) (string, string, error) {
	fi, err := os.Stat(dotGit)
	if err != nil {
		return "", "", err
	}
	if fi.IsDir() {
		return dotGit, filepath.Dir(dotGit), nil
	}
	data, err := os.ReadFile(dotGit)
	if err != nil {
		return "", "", err
	}
	gitDir := ""
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if rest, ok := strings.CutPrefix(line, "gitdir:"); ok {
			gitDir = strings.TrimSpace(rest)
			break
		}
	}
	if gitDir == "" {
		return "", "", errors.New(".git 文件里没有 gitdir 行")
	}
	if !filepath.IsAbs(gitDir) {
		gitDir = filepath.Join(filepath.Dir(dotGit), gitDir)
	}
	gitDir = filepath.Clean(gitDir)

	common := gitDir
	if data, err := os.ReadFile(filepath.Join(gitDir, "commondir")); err == nil {
		if v := strings.TrimSpace(string(data)); v != "" {
			if !filepath.IsAbs(v) {
				v = filepath.Join(gitDir, v)
			}
			common = filepath.Clean(v)
		}
	}
	return common, filepath.Dir(common), nil
}

func repoID(mainRoot, commonDir string) (string, error) {
	// 无 origin 时的 identity 必须与上游逐字节一致：先解析软链，只在 Windows 上小写。
	canonical := mainRoot
	if resolved, err := filepath.EvalSymlinks(mainRoot); err == nil {
		canonical = resolved
	}
	if runtime.GOOS == "windows" {
		canonical = strings.ToLower(canonical)
	}
	identity := "path:" + filepath.ToSlash(filepath.Clean(canonical))
	if data, err := os.ReadFile(filepath.Join(commonDir, "config")); err == nil {
		if url := originURL(string(data)); url != "" {
			identity = "origin:" + NormalizeRemoteURL(url)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	sum := sha256.Sum256([]byte(identity))
	return dirSlug(filepath.Base(mainRoot)) + "-" + hex.EncodeToString(sum[:])[:8], nil
}

// originURL 从 git config 文本里取 [remote "origin"] 的第一条 url。
func originURL(config string) string {
	section := ""
	for _, raw := range strings.Split(config, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "[") {
			end := strings.Index(line, "]")
			if end < 0 {
				section = ""
				continue
			}
			section = strings.ToLower(strings.TrimSpace(line[1:end]))
			continue
		}
		if section != `remote "origin"` {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok || !strings.EqualFold(strings.TrimSpace(key), "url") {
			continue
		}
		return strings.TrimSpace(value)
	}
	return ""
}

// NormalizeRemoteURL 归一化 origin url：去尾斜杠与 .git，去 scheme/userinfo 或
// scp-like 形式的 user@，把第一个冒号换成斜杠，最后小写。
func NormalizeRemoteURL(raw string) string {
	u := strings.TrimRight(raw, "/")
	u = strings.TrimSuffix(u, ".git")
	if i := strings.Index(u, "://"); i >= 0 {
		rest := u[i+3:]
		slash := strings.Index(rest, "/")
		if at := strings.Index(rest, "@"); at >= 0 && (slash < 0 || at < slash) {
			rest = rest[at+1:]
		}
		u = rest
	} else {
		if at := strings.Index(u, "@"); at >= 0 {
			u = u[at+1:]
		}
		if c := strings.Index(u, ":"); c >= 0 {
			u = u[:c] + "/" + u[c+1:]
		}
	}
	return strings.ToLower(u)
}

// dirSlug 把目录名压成 [a-z0-9-] 形式的 slug。
// 与上游 SMem 的 sanitizeIDSegment 逐字节一致：先小写，只保留 a-z0-9。
func dirSlug(name string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		if isASCIILowerAlnum(r) {
			b.WriteRune(r)
			dash = false
			continue
		}
		if !dash {
			b.WriteByte('-')
			dash = true
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "repo"
	}
	return out
}

func isASCIILowerAlnum(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= '0' && r <= '9'
}
