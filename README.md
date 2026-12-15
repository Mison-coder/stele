# mem

让多个 AI Agent 共用同一份 Markdown 记忆：**一个 CLI、一个 skill、一段规则**。不注册 hook，不接管客户端原生记忆，不往你的仓库里写任何文件。

[![Go](https://img.shields.io/badge/Go-1.25%2B-2370E8?style=flat-square&labelColor=0A0A0A)](https://go.dev)
[![Deps](https://img.shields.io/badge/Deps-Stdlib%20Only-2BA676?style=flat-square&labelColor=0A0A0A)](#设计取舍)
[![Cold Start](https://img.shields.io/badge/Cold%20Start-15ms-A98BF7?style=flat-square&labelColor=0A0A0A)](#验收)
[![Binary](https://img.shields.io/badge/Binary-4.8MB-F3ACF0?style=flat-square&labelColor=0A0A0A)](#验收)
[![Harness](https://img.shields.io/badge/Harness-5%20agents-FF5A5A?style=flat-square&labelColor=0A0A0A)](#五个-harness)
[![License](https://img.shields.io/badge/License-MIT-0A0A0A?style=flat-square)](LICENSE)

```
$ mem ls --manifest
# Project Memory Index (~/.mem/projects/demo-88e588b0)
- [发版审批人](project_发版审批人.md) — 涉及生产发布或上线交接时触发
project_发版审批人.md  project  today  cc73cc855ad9  发版审批人
```

## 为什么是这三样

跨 Agent 记忆的常见做法是装 hook 或注册 MCP。两者都把成本转嫁给了你的机器：hook 在每次会话、每次提示词都跑一个进程；MCP 要在每个客户端各注册一次、重启才生效；为了让客户端找到记忆，有些实现还会往每个仓库写配置。

`mem` 只做两件事：**把记忆放在磁盘上**，**把读写做成一条命令**。Agent 本来就会用 shell，不需要再给它一个常驻服务。

| | hook 方案 | MCP 方案 | `mem` |
|---|---|---|---|
| 每次会话都有进程开销 | 是 | 常驻 | 否，按需执行 |
| 需要重启客户端 | 是 | 是 | 否 |
| 改客户端配置 | settings/hooks.json | mcpServers | 一段规则 + 一个 skill |
| 往仓库里写文件 | 常见 | 少见 | 从不 |
| 回退 | 逐文件改回 | 逐客户端摘除 | 删一段 + 删软链 |

## 快速开始

```sh
git clone <this-repo> mem && cd mem
go build -o mem ./cmd/mem      # Go 1.25+
./install.sh --dry-run          # 先看要改什么
./install.sh                    # 装二进制、装 skill、插规则段
mem ls
```

`install.sh` 只做三件事：

1. 把二进制放到 `~/.local/bin/mem`（可用 `MEM_BIN_DIR` 覆盖）
2. 把 `SKILL.md` 放到 `~/.agents/skills/mem/`，并软链进已存在的 `~/.claude/skills`、`~/.codex/skills`
3. 往 `~/.agents/AGENTS.md` 插入一段 1013 字节的规则（带 `<!-- mem:start -->` 标记，可重复执行）

它**不**碰 `~/.claude.json`、`~/.claude/settings.json`、`~/.codex/config.toml`、`~/.codex/hooks.json`，也不碰任何 Git 仓库。`--uninstall` 会逐字节还原规则段。

## 用法

六个动词，全部支持 `--json`。

| 命令 | 作用 |
|---|---|
| `mem` / `mem ls` | 看索引（`--manifest` 带 etag、type、age） |
| `mem cat <file>` | 读正文（一次最多 5 个） |
| `mem write` | 新建或更新（更新必须带 `--file` + `--etag`） |
| `mem rm` | 删除（必须带 `--etag`） |
| `mem find <词>` | 检索（中英混排、中文二元切分） |
| `mem doctor` | 体检（`--fix` 从散落文件重建索引） |

真实输出：

```
$ mem write --type project --name "发版审批人" --desc "涉及生产发布或上线交接时触发" "本项目发版前必须由小周审批。"
已写入 project/project_发版审批人.md（etag cc73cc855ad9，索引 1 行）

$ mem cat project_发版审批人.md
# 发版审批人 (project/project_发版审批人.md)
type: project | age: today | etag: cc73cc855ad9
description: 涉及生产发布或上线交接时触发

本项目发版前必须由小周审批。

$ mem find 审批
8.00  project/project_发版审批人.md  发版审批人 — 涉及生产发布或上线交接时触发
```

## 五个 harness

调研记录与证据在 `docs/research/`，结论表在 `docs/HARNESS.md`。

| harness | 规则入口 | skill | 投递方式 |
|---|---|---|---|
| Claude Code | `~/.claude/CLAUDE.md` → `@~/.agents/AGENTS.md` | 软链 `~/.agents/skills/mem` | 规则 + skill |
| Codex CLI | `~/.codex/AGENTS.md` → 软链同一份 | 软链 | 规则 + skill |
| dsh / dsh-tui | `~/.dsh/AGENTS.md` → 软链同一份，只读前 65536 字节 | 不支持 | 只投规则，靠前 |
| omp | `<repo-rules>` 全文注入同一份 | 原生读 `~/.agents/skills` | 规则 + skill |
| agy (Antigravity) | 自动发现 `AGENTS.md` / `GEMINI.md` | 未验证 | 规则 + skill |

三段文本是同一份真源，所以「五个 harness」在磁盘上是三个软链加一个 import，没有第二份副本。

## 设计取舍

**存储格式兼容 Claude 原生记忆。** `MEMORY.md` 索引 + 三字段 frontmatter（`name`/`description`/`type`），`repo-id` 的算法与 SMem 逐字节一致，因此旧的记忆目录可以直接 `mv` 过来。已用上游二进制在 5 个仓库（含 worktree、无 origin、大写目录名）上逐一比对过 ID。

**写必须带 etag。** 覆盖和删除都要带读取时拿到的 etag，否则拒绝。这不是为了并发正确性（那是文件锁的事），而是为了不让模型凭记忆盲写。

**密钥拦截没有逃生口。** 17 类高置信度凭证正则命中即拒。刻意不提供 `--allow-secret`：一个能被 prompt 诱导使用的开关，等于没有防线。

**单二进制，纯标准库，无网络。** 冷启动 15ms，所有数据都在 `~/.mem` 下的 Markdown 里，`git` 二进制只用于识别仓库身份（读文件，不执行命令）。

## 验收

```sh
GOCACHE=/tmp/mem-gocache ./verify.sh
```

八步：构建 → `go vet` → `go test -race` → 冷启动计时 → 读写往返 → etag 冲突拒绝 → 密钥拦截与删除 → 安装脚本插入/幂等/卸载逐字节还原。全部在临时目录里跑，不碰 `~/.mem` 和任何 harness 配置。

## 回退

```sh
./install.sh --uninstall     # 删规则段（还原到原字节）、删 skill 软链与目录
rm -rf ~/.mem                # 记忆在这里；要留档就先拷走
rm ~/.local/bin/mem
```

## 许可

MIT，见 [LICENSE](LICENSE)。
