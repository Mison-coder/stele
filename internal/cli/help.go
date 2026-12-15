package cli

import "fmt"

func (c *ctx) printActions() {
	fmt.Fprint(c.out, `
可用动作:
  mem ls                            列出记忆（最近改过的在前）
  mem cat <id>                      读一条记忆，顺便拿到 etag
  mem add --title 标题 "正文"        新建一条记忆
  mem edit <id> --etag <e> "新正文"  更新一条记忆
  mem rm <id> --etag <e>            删除一条记忆
  mem find <关键词>                  检索记忆
  mem doctor                        只读体检，不改任何文件
`)
}

func (c *ctx) printHelp() {
	fmt.Fprint(c.out, `mem - 跨 Agent 的纯 Markdown 记忆层

用法:
  mem                                   无参数等价于 mem ls --scope all，并附可用动作
  mem ls   [--scope all|project|global] [--json]
  mem cat  [--scope all] <id>... [--json]            一次最多 5 条
  mem add  --title <标题> [--when <什么场景该想起它>]
           [--scope project] [--stdin] [--json] [正文...]
  mem edit <id> [--scope project] --etag <etag>
           [--title <标题>] [--when <场景>] [--stdin] [--json] [正文...]
  mem rm   <id> [--scope project] --etag <etag> [--json]
  mem find <关键词...> [--scope all] [--limit 8] [--json]
  mem doctor [--scope all] [--json]
  mem version

作用域:
  all       project（若在 git 仓库内）+ global
  project   当前仓库共享的记忆（worktree 归到主仓库）
  global    跨项目记忆

存储:
  每条记忆就是一个 .md 文件，没有索引。目录里任何 *.md 都是一条记忆。
  frontmatter 只有两个字段：title（标题）、when（什么场景该想起它）；
  都可以省略，title 依次退化到 `+"`# 标题`"+` 与文件名，when 退化到首个非空非标题行。
  人写的自定义键原样保留，edit 只改它认识的键。

纪律:
  add 撞名会报错并给出当前 etag，改用 mem edit 更新，绝不覆盖。
  edit / rm 必须带 --etag：etag 缺失时错误信息会直接给出当前 etag。
  edit 未给的 --title / --when 继承原值，未给正文则正文不变。
  多行正文用 --stdin（位置参数会按空格拼成一行）。

退出码:
  0 成功  1 运行错误  2 用法错误
`)
}
