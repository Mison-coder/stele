---
name: mem
description: 跨 Agent 的持久记忆（纯 Markdown）。需要回忆项目约定或用户偏好、保存长期决定、更正或遗忘旧记忆时使用。全部通过 `mem` CLI 读写，本环境不提供 MCP。
---

# mem · 用法

记忆是磁盘上的 Markdown，两条作用域：`project`（当前仓库）、`global`（跨项目个人偏好）。
每条记忆一个 `.md`，三个 frontmatter 字段：`name`、`description`、`type`；`MEMORY.md` 是索引。

## 先跑这条

```sh
mem ls --manifest
```

不带参数的 `mem` 等价于 `mem ls` 并附带可用动作提示。索引里的 `description` 是触发条件，不是摘要。

## 命令

| 目的 | 命令 |
|---|---|
| 看索引（带 etag） | `mem ls --manifest` |
| 读正文 | `mem cat <file> [file...]`（默认两个作用域都找，一次最多 5 个） |
| 新增 | `mem write --type feedback --name "标题" --desc "什么场景该想起它" "正文"` |
| 更新 | `mem cat <f>` 取 etag，再 `mem write --file <f> --etag <e> "新正文"` |
| 删除 | `mem rm --etag <e> <file>` |
| 检索 | `mem find <关键词>` |
| 体检 | `mem doctor`（`--fix` 重建索引） |

两条容易错的：

- **更新只需要 `--file` + `--etag`**：`name`、`description`、`type` 从原文件继承，不用重写；只想改触发条件时才加 `--desc`。
- **多行正文用 `--stdin`**：位置参数会按空格拼成一行。

`write` / `rm` 要在目标仓库目录内执行；读操作在仓库外也能用（读到的是 `global`）。跨项目偏好写入时加 `--scope global`。

## 纪律

- `type` 只有四种：`user`（个人画像）、`feedback`（纠错与工作纪律）、`project`（项目决策与约束）、`reference`（外部系统指针）。
- `description` 写成触发条件，不是内容摘要。
- 不记代码或 `git log` 能直接查到的、一次性临时要求、任何密钥凭证（`mem` 会拦并报规则名，没有绕过开关）。
- 记忆只作参考：涉及代码、路径、命令前先核对当前源码。
- 更新只保留现行结论，不把旧值留在正文；日期写绝对日期。
