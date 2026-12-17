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

// IndexFileName 是 v0.1 的索引文件名，现在是保留名：不再读写，也不当作记忆。
const IndexFileName = "MEMORY.md"

// SlugLimit 是 slug 的最大字符数。
const SlugLimit = 48

// FileNameFor 按 <slug(title)>.md 生成文件名；标题里没有任何可用字符时退化为 note.md。
func FileNameFor(title string) string {
	if slug := Slug(title); slug != "" {
		return slug + ".md"
	}
	return "note.md"
}

// Slug 保留中英文、数字与下划线，其余转下划线，最多 48 字。
func Slug(name string) string {
	var b strings.Builder
	count := 0
	for _, r := range name {
		if count >= SlugLimit {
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
	return strings.Trim(b.String(), "_")
}

// IsReservedName 判断是否是保留文件名（大小写不敏感）。
func IsReservedName(name string) bool {
	return strings.EqualFold(name, IndexFileName)
}

// IsMemoryName 判断目录项是否是记忆文件：以 .md 结尾（大小写不敏感），且不是保留名。
func IsMemoryName(name string) bool {
	return strings.EqualFold(filepath.Ext(name), ".md") && !IsReservedName(name)
}

// ValidateFileName 只接受单段、以 .md 结尾、不含分隔符与 .. 且不是保留名的文件名。
func ValidateFileName(name string) error {
	switch {
	case name == "":
		return fmt.Errorf("%w: 文件名为空", ErrInvalidName)
	case strings.ContainsAny(name, `/\`):
		return fmt.Errorf("%w: 文件名不能包含路径分隔符", ErrInvalidName)
	case name == "." || name == ".." || strings.Contains(name, ".."):
		return fmt.Errorf("%w: 文件名不能包含 .. 路径片段", ErrInvalidName)
	case name != filepath.Base(name):
		return fmt.Errorf("%w: 文件名必须是单段", ErrInvalidName)
	case IsReservedName(name):
		// 大小写不敏感的文件系统上 memory.md 与 MEMORY.md 是同一个文件，
		// 精确比较会被绕过；这个名字保留给 v0.1 的索引，不当作记忆。
		return fmt.Errorf("%w: %s 是保留文件名", ErrInvalidName, IndexFileName)
	case name != strings.TrimSpace(name):
		return fmt.Errorf("%w: 文件名首尾不能有空白", ErrInvalidName)
	case strings.ContainsAny(name, "\n\r\t"):
		return fmt.Errorf("%w: 文件名不能包含换行或制表符", ErrInvalidName)
	case !strings.HasSuffix(name, ".md"):
		return fmt.Errorf("%w: 文件名必须以 .md 结尾", ErrInvalidName)
	}
	return nil
}

// EnsureNoSymlink 从 root 逐级 Lstat 到 target，任何一级是软链都拒绝。
func EnsureNoSymlink(root, target string) error {
	// 记忆目录本身允许是软链（例如用户把 ~/.stele/global 链到私有仓库）；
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
