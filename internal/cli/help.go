package cli

import "fmt"

func (c *ctx) printActions() {
	fmt.Fprint(c.out, `
可用动作:
  mem ls                              列出记忆索引
  mem cat <file>                      读取记忆正文
  mem write --type project --name 标题  写入一条记忆
  mem rm <file> --etag <etag>          删除一条记忆
  mem find <关键词>                    检索记忆
  mem doctor                           体检记忆目录
`)
}

func (c *ctx) printHelp() {
	fmt.Fprint(c.out, `mem - 跨 Agent 的纯 Markdown 记忆层

用法:
  mem                              无参数等价于 mem ls，并附可用动作
  mem ls [--scope all|project|global] [--manifest] [--json]
  mem cat [--scope all] <file> [file...] [--json]
  mem write --type <t> --name <名> [--desc <触发条件>] [--scope project]
            [--file <文件名> --etag <etag>] [--stdin] [--json] [正文...]
  mem rm [--scope project] --etag <etag> <file> [--json]
  mem find [--scope all] [--type <t>] [--limit 8] <关键词...> [--json]
  mem doctor [--scope all] [--fix] [--json]
  mem version

作用域:
  all       project（若在 git 仓库内）+ global
  project   当前仓库共享的记忆（worktree 归到主仓库）
  global    跨项目记忆

写入规则:
  更新已有文件必须带 --etag：先 mem cat 读出 etag，再带 --file 与 --etag 写入。
  带 --file 更新时可省略 --type / --name / --desc，三者从原有 frontmatter 继承。
  多行正文用 --stdin（位置参数会按空格拼接成一行）。
  rm 同样必须带 --etag。

退出码:
  0 成功  1 运行错误  2 用法错误
`)
}
