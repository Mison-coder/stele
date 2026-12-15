package store

import (
	"errors"
	"fmt"
	"os"

	"mem/internal/guard"
)

// 写入相关的哨兵错误，CLI 负责翻译成可操作的中文提示。
var (
	ErrFileExists    = errors.New("文件已存在")
	ErrFileNotExists = errors.New("文件不存在")
	ErrETagRequired  = errors.New("缺少 etag")
	ErrETagMismatch  = errors.New("etag 不匹配")
)

// ETagMismatchError 带上当前 etag，方便调用方先读再写。
type ETagMismatchError struct {
	Current string
}

func (e *ETagMismatchError) Error() string { return "etag 不匹配（当前 " + e.Current + "）" }

// Is 让 errors.Is(err, ErrETagMismatch) 成立。
func (e *ETagMismatchError) Is(target error) bool { return target == ErrETagMismatch }

// PartialWriteError 表示主题文件已落盘但索引更新失败。
// 调用方不能当成「什么都没发生」重试——重试会撞 etag 不匹配。
type PartialWriteError struct {
	File string
	ETag string
	Err  error
}

func (e *PartialWriteError) Error() string {
	return "文件 " + e.File + " 已写入（etag " + e.ETag + "），但索引更新失败：" + e.Err.Error()
}

func (e *PartialWriteError) Unwrap() error { return e.Err }

// WriteRequest 是一次写入。Update 为 true 表示按已有文件更新。
type WriteRequest struct {
	File   string
	ETag   string
	Doc    Doc
	Update bool
}

// WriteResult 是写入结果。
type WriteResult struct {
	File       string
	ETag       string
	IndexLines int
	Warning    string
}

// Write 在目录锁内完成「校验 → 写文件 → 更新索引」。
func (sc *Scope) Write(req WriteRequest) (*WriteResult, error) {
	if err := guard.ValidateFileName(req.File); err != nil {
		return nil, err
	}
	path := sc.FilePath(req.File)
	if err := guard.EnsureNoSymlink(sc.Dir, path); err != nil {
		return nil, err
	}
	if err := sc.Ensure(); err != nil {
		return nil, fmt.Errorf("创建记忆目录失败: %w", err)
	}
	lock, err := acquireLock(sc.Dir)
	if err != nil {
		return nil, fmt.Errorf("获取锁失败: %w", err)
	}
	defer lock.release()

	current, statErr := os.ReadFile(path)
	switch {
	case errors.Is(statErr, os.ErrNotExist):
		if req.Update {
			return nil, ErrFileNotExists
		}
	case statErr != nil:
		return nil, statErr
	case !req.Update:
		return nil, ErrFileExists
	case req.ETag == "":
		return nil, ErrETagRequired
	case ETag(current) != req.ETag:
		return nil, &ETagMismatchError{Current: ETag(current)}
	}

	content := RenderDoc(req.Doc)
	if err := WriteFileAtomic(path, []byte(content)); err != nil {
		return nil, fmt.Errorf("写入 %s 失败: %w", req.File, err)
	}

	index, err := sc.Index()
	if err != nil {
		return nil, &PartialWriteError{File: req.File, ETag: ETag([]byte(content)), Err: err}
	}
	updated, lines := UpsertIndex(index, req.Doc.Name, req.File, req.Doc.Description)
	_, warning, err := sc.WriteIndex(updated)
	if err != nil {
		return nil, &PartialWriteError{File: req.File, ETag: ETag([]byte(content)), Err: err}
	}
	return &WriteResult{File: req.File, ETag: ETag([]byte(content)), IndexLines: lines, Warning: warning}, nil
}

// Remove 校验 etag 后删除文件并移除索引行。
func (sc *Scope) Remove(file, etag string) (*WriteResult, error) {
	if err := guard.ValidateFileName(file); err != nil {
		return nil, err
	}
	if etag == "" {
		return nil, ErrETagRequired
	}
	path := sc.FilePath(file)
	if err := guard.EnsureNoSymlink(sc.Dir, path); err != nil {
		return nil, err
	}
	if _, err := os.Stat(sc.Dir); errors.Is(err, os.ErrNotExist) {
		return nil, ErrFileNotExists
	}
	lock, err := acquireLock(sc.Dir)
	if err != nil {
		return nil, fmt.Errorf("获取锁失败: %w", err)
	}
	defer lock.release()

	current, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrFileNotExists
	} else if err != nil {
		return nil, err
	}
	if ETag(current) != etag {
		return nil, &ETagMismatchError{Current: ETag(current)}
	}
	if err := os.Remove(path); err != nil {
		return nil, fmt.Errorf("删除 %s 失败: %w", file, err)
	}
	index, err := sc.Index()
	if err != nil {
		return nil, &PartialWriteError{File: file, ETag: etag, Err: err}
	}
	updated, lines := RemoveIndexLine(index, file)
	_, warning, err := sc.WriteIndex(updated)
	if err != nil {
		return nil, &PartialWriteError{File: file, ETag: etag, Err: err}
	}
	return &WriteResult{File: file, ETag: etag, IndexLines: lines, Warning: warning}, nil
}
