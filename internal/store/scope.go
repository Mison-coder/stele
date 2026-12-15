package store

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"mem/internal/guard"
)

// Kind 是作用域类型。
type Kind string

const (
	// KindProject 是仓库级记忆。
	KindProject Kind = "project"
	// KindGlobal 是跨项目记忆。
	KindGlobal Kind = "global"
)

func (k Kind) String() string { return string(k) }

// Scope 是一个具体记忆目录。
type Scope struct {
	Kind Kind
	Dir  string
	Repo *Repo
}

// GlobalScope 返回 global 作用域。
func (s *Store) GlobalScope() *Scope {
	return &Scope{Kind: KindGlobal, Dir: s.GlobalDir()}
}

// ProjectScope 返回当前仓库的 project 作用域。
func (s *Store) ProjectScope() (*Scope, error) {
	repo, err := FindRepo(s.Cwd)
	if err != nil {
		return nil, err
	}
	return &Scope{Kind: KindProject, Dir: s.ProjectDir(repo.ID), Repo: repo}, nil
}

// Scope 按类型返回作用域；project 需要能识别仓库。
func (s *Store) Scope(kind Kind) (*Scope, error) {
	if kind == KindGlobal {
		return s.GlobalScope(), nil
	}
	return s.ProjectScope()
}

// Lock 获取作用域目录锁，返回解锁函数。供 CLI 的批量操作（如 doctor --fix）
// 与写路径共用同一把锁。
func (sc *Scope) Lock() (func(), error) {
	lock, err := acquireLock(sc.Dir)
	if err != nil {
		return nil, err
	}
	return func() { lock.release() }, nil
}

// Ensure 建目录，权限 0700。
func (sc *Scope) Ensure() error {
	return os.MkdirAll(sc.Dir, 0o700)
}

// IndexPath 是索引文件路径。
func (sc *Scope) IndexPath() string {
	return filepath.Join(sc.Dir, IndexFileName)
}

// Entry 是目录里一个主题文件的读取结果。
type Entry struct {
	File  string
	Doc   Doc
	ETag  string
	MTime time.Time
	Size  int
}

// FilePath 返回该文件的绝对路径。
func (sc *Scope) FilePath(file string) string {
	return filepath.Join(sc.Dir, file)
}

// Index 读取索引内容；不存在时返回空串。
func (sc *Scope) Index() (string, error) {
	data, err := os.ReadFile(sc.IndexPath())
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", nil
		}
		return "", fmt.Errorf("读取索引失败: %w", err)
	}
	return string(data), nil
}

// WriteIndex 原子写索引并返回行数与超限警告。
func (sc *Scope) WriteIndex(content string) (int, string, error) {
	if err := sc.Ensure(); err != nil {
		return 0, "", err
	}
	if err := WriteFileAtomic(sc.IndexPath(), []byte(content)); err != nil {
		return 0, "", fmt.Errorf("写入索引失败: %w", err)
	}
	return len(SplitIndexLines(content)), IndexWarning(content), nil
}

// List 扫描目录里的主题文件，按文件名排序。
func (sc *Scope) List() ([]Entry, error) {
	dirents, err := os.ReadDir(sc.Dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("读取记忆目录失败: %w", err)
	}
	entries := make([]Entry, 0, len(dirents))
	for _, de := range dirents {
		name := de.Name()
		if de.IsDir() || strings.HasPrefix(name, ".") || name == IndexFileName || !strings.HasSuffix(name, ".md") {
			continue
		}
		entry, err := sc.readEntry(name)
		if err != nil {
			return nil, err
		}
		entries = append(entries, *entry)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].File < entries[j].File })
	return entries, nil
}

// Read 读取单个主题文件；文件名不合法或不存在都返回错误。
func (sc *Scope) Read(file string) (*Entry, error) {
	if err := guard.ValidateFileName(file); err != nil {
		return nil, err
	}
	return sc.readEntry(file)
}

// Raw 返回文件原始字节，供体检扫描密钥。
func (sc *Scope) Raw(file string) ([]byte, error) {
	return os.ReadFile(sc.FilePath(file))
}

func (sc *Scope) readEntry(file string) (*Entry, error) {
	path := sc.FilePath(file)
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	fi, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	return &Entry{
		File:  file,
		Doc:   ParseDoc(file, string(data)),
		ETag:  ETag(data),
		MTime: fi.ModTime(),
		Size:  len(data),
	}, nil
}
