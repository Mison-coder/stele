package rules

import (
	"fmt"
	"os"
	"path/filepath"
)

// writePreserving 原子写一个文件，并保留原权限。
//
// 与 store 里的写入不同，这里的目标是用户的主档：它原来是 0644 就还是 0644，
// 不能因为 stele 改写过就变成只有自己能读——很多 harness 用别的用户或容器读它。
//
// 主档所在目录通常不是 stele 管的，所以不能用 store 里那套 0700/0600 约定。
func writePreserving(path string, data []byte, mode os.FileMode) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".stele-agents-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}
	if err := tmp.Chmod(mode); err != nil {
		cleanup()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("替换主档失败: %w", err)
	}
	return nil
}
