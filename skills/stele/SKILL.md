---
name: stele
description: 跨 Agent 的持久记忆（纯 Markdown）。需要回忆项目约定或用户偏好、保存长期决定、更正或遗忘旧记忆时使用。全部通过 `stele` CLI 读写，本环境不提供 MCP。
---

# stele · 用法

记忆就是 `~/.stele/` 下的 `.md` 文件，没有索引文件。两条作用域：`project`（当前仓库）、`global`（跨项目）。

## 先跑这条

```sh
stele ls
```

每行是 `ID  AGE  TITLE — WHEN`。**ID 可以直接拿去用**，`stele cat 发版审批人` 和 `stele cat 发版审批人.md` 等价。
不带参数的 `stele` 等价于 `stele ls` 并附动作提示。

## 命令

| 目的 | 命令 |
|---|---|
| 看有什么 | `stele ls` |
| 读一条（顺带拿 etag） | `stele cat <id> [id...]` |
| 新建 | `stele add --title "标题" --when "什么场景该想起它" "正文"` |
| 更新 | `stele cat <id>` 取 etag → `stele edit <id> --etag <e> "新正文"` |
| 删除 | `stele rm <id> --etag <e>` |
| 检索 | `stele find <关键词>` |
| 体检 | `stele doctor`（只读，不改文件） |

## 三个容易错的点

1. **`edit` 只改你给的东西**。只给正文就只换正文，`title`/`when` 保持原样；只想改触发条件就只给 `--when`。
2. **多行正文用 `--stdin`**。位置参数会按空格拼成一行。
3. **统一错误带当前 etag**。`edit`/`rm` 忘了带 etag 会直接告诉你当前值，重跑带上即可；带了但不匹配会被拒绝，说明你读之后文件变了，重新 `cat` 一次。

## 文件长什么样

```markdown
---
title: 发版审批人
when: 涉及生产发布或上线交接时触发
---

本项目每次发版前必须由小周审批。
```

- `when` 写**触发条件**（什么场景该想起它），不是内容摘要。
- 两个字段都能省：`title` 退到首个 `# 标题`、再退到文件名；`when` 退到首个非空非标题行。
- `stele edit` 不会动你手写的其他 frontmatter 字段。

## 纪律

- 不记代码或 `git log` 能直接查到的、一次性临时要求、任何密钥凭证（`stele` 会拦并报规则名，没有绕过开关）。
- 记忆只作参考：涉及代码、路径、命令前先核对当前源码。
- 更新只保留现行结论，不把旧值留在正文；日期写绝对日期。
