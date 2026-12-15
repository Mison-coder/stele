package store

import (
	"fmt"
	"os"
	"path/filepath"
)

const (
	// HomeEnv 覆盖记忆根目录，默认 ~/.stele。
	HomeEnv = "STELE_HOME"

	globalDirName  = "global"
	projectDirName = "projects"
)

// Root 返回记忆根目录的绝对路径。
func Root() (string, error) {
	if v := os.Getenv(HomeEnv); v != "" {
		abs, err := filepath.Abs(v)
		if err != nil {
			return "", fmt.Errorf("无法解析 %s=%s: %w", HomeEnv, v, err)
		}
		return abs, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("无法确定用户主目录: %w", err)
	}
	return filepath.Join(home, ".stele"), nil
}

// Store 是记忆根目录加上调用方工作目录。
type Store struct {
	Root string
	Cwd  string
}

// Open 按环境与当前工作目录打开存储。
func Open() (*Store, error) {
	root, err := Root()
	if err != nil {
		return nil, err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return nil, fmt.Errorf("无法获取当前目录: %w", err)
	}
	return New(root, cwd), nil
}

// New 用显式根目录与工作目录构造，供测试使用。
func New(root, cwd string) *Store {
	return &Store{Root: root, Cwd: cwd}
}

// GlobalDir 是跨项目记忆目录。
func (s *Store) GlobalDir() string {
	return filepath.Join(s.Root, globalDirName)
}

// ProjectDir 是某个 repo-id 的记忆目录。
func (s *Store) ProjectDir(repoID string) string {
	return filepath.Join(s.Root, projectDirName, repoID)
}
