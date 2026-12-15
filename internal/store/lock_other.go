//go:build !unix

package store

// 非 unix 平台没有 flock，退化成本进程内串行（外部进程不互斥）。
type fileLock struct{}

func acquireLock(dir string) (*fileLock, error) {
	return &fileLock{}, nil
}

func (l *fileLock) release() {}
