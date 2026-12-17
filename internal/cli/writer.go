package cli

import "io"

// writer 包一层 io.Writer，记录第一次写错误。
//
// 为什么要有它：CLI 的输出写失败（下游管道关闭、磁盘满、只读重定向）如果被忽略，
// 进程会带着 0 退出——「命令成功，但结果没写出去」。这在脚本里是最难查的一类问题。
// 这里把第一次错误存下来，由 run() 决定退出码。
type writer struct {
	w   io.Writer
	err error
}

func (o *writer) Write(p []byte) (int, error) {
	n, err := o.w.Write(p)
	if err != nil && o.err == nil {
		o.err = err
	}
	return n, err
}

// failed 返回第一次写错误（如果有）。
func (o *writer) failed() error { return o.err }
