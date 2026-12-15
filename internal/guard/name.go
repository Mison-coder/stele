package guard

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

// ErrInvalidName 表示文件名不合法。
var ErrInvalidName = errors.New("非法文件名")

// FileNameFor 按 <type>_<slug(name)>.md 生成文件名。
func FileNameFor(typ, name string) string {
	slug := fileSlug(name)
	if slug == "" {
		return typ + "_note.md"
	}
	return typ + "_" + slug + ".md"
}

// fileSlug 保留字母（含中文）、数字与下划线，其余转下划线，最多 48 字。
func fileSlug(name string) string {
	var b strings.Builder
	count := 0
	for _, r := range name {
		if count >= 48 {
			break
		}
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_':
			b.WriteRune(r)
			count++
		default:
			b.WriteByte('_')
			count++
		}
	}
	return b.String()
}

// ValidateFileName 只接受单段、以 .md 结尾、不含分隔符与 .. 且不是索引文件名。
func ValidateFileName(name string) error {
	switch {
	case name == "":
		return fmt.Errorf("%w: 文件名为空", ErrInvalidName)
	case strings.ContainsAny(name, `/\`):
		return fmt.Errorf("%w: 文件名不能包含路径分隔符", ErrInvalidName)
	case name == "." || name == ".." || strings.Contains(name, ".."):
		return fmt.Errorf("%w: 文件名不能包含 ..", ErrInvalidName)
	case name != filepath.Base(name):
		return fmt.Errorf("%w: 文件名必须是单段", ErrInvalidName)
	case strings.EqualFold(name, IndexFileName):
		// 大小写不敏感的文件系统上 memory.md 与 MEMORY.md 是同一个文件，
		// 精确比较会被绕过，进而把索引整体覆盖成主题文档。
		return fmt.Errorf("%w: 不能直接操作索引文件 %s", ErrInvalidName, IndexFileName)
	case name != strings.TrimSpace(name):
		return fmt.Errorf("%w: 文件名首尾不能有空白", ErrInvalidName)
	case strings.ContainsAny(name, "\n\r\t"):
		return fmt.Errorf("%w: 文件名不能包含换行或制表符", ErrInvalidName)
	case !strings.HasSuffix(name, ".md"):
		return fmt.Errorf("%w: 文件名必须以 .md 结尾", ErrInvalidName)
	}
	return nil
}

// IndexFileName 是索引文件名，禁止作为主题文件。
const IndexFileName = "MEMORY.md"

// EnsureNoSymlink 从 root 逐级 Lstat 到 target，任何一级是软链都拒绝。
func EnsureNoSymlink(root, target string) error {
	// 记忆目录本身允许是软链（例如用户把 ~/.mem/global 链到私有仓库）；
	// 解析后再比较，避免把合法的目录软链误判成越界写入。
	if resolved, err := filepath.EvalSymlinks(root); err == nil {
		rest, rerr := filepath.Rel(root, target)
		if rerr == nil {
			root = resolved
			target = filepath.Join(resolved, rest)
		}
	}
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return fmt.Errorf("%w: 无法解析相对路径", ErrInvalidName)
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return fmt.Errorf("%w: 路径越界", ErrInvalidName)
	}
	currents := []string{root}
	for _, part := range strings.Split(rel, string(os.PathSeparator)) {
		if part == "" || part == "." {
			continue
		}
		parent := currents[len(currents)-1]
		currents = append(currents, filepath.Join(parent, part))
	}
	for _, current := range currents {
		fi, err := os.Lstat(current)
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if fi.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%w: %s 是软链，拒绝写入", ErrInvalidName, current)
		}
	}
	return nil
}
