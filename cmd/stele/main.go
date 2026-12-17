// 命令 stele 读写跨 Agent 共享的 Markdown 记忆。
//
// 实现都在 internal/ 里，这里只负责把退出码传给进程。
package main

import (
	"os"

	"stele/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:]))
}
