# stele 设计

一个只做一件事的工具：让多个 Agent 共用同一份 **纯 Markdown 记忆**。

## 0. 一句话

文件就是真相，CLI 只是渲染器。

```
stele ls | stele cat F | stele add | stele edit F | stele rm F | stele find Q | stele doctor
```

## 1. 目标与非目标

**目标**

- 五个 harness 共用一份记忆：Claude Code、Codex、dsh/dsh-tui、omp、agy。
- 安装 = 一个二进制 + 一个 `SKILL.md` + 一段全局规则。零配置文件生成。
- 冷启动 < 20ms，单文件二进制，纯标准库，无守护进程、无数据库、无网络。
- 人手可以直接往目录里丢 `.md`，不需要「重建索引」这种仪式。

**非目标**

- 不追求与任何既有工具（SMem、Claude 原生记忆）的存储或 ID 兼容。
- 不做向量检索、embedding、自动摘要。
- 不做自动注入（那是 hook 的活，也是侵入的来源）。
- 不提供 MCP server（见 §5）。

## 2. 存储：没有索引

```
${STELE_HOME:-~/.stele}/
├── global/                 # 跨项目偏好
│   └── <slug>.md
└── projects/
    └── <repo-id>/          # 一个仓库一份
        └── <slug>.md
```

**没有 `MEMORY.md`，没有索引文件，没有清单需要维护。** 目录里任何 `*.md` 就是一条记忆；`stele ls` 每次现场渲染。

这是 v0.2 相对 v0.1 最重要的决定，理由是可数的：

| 有索引 | 无索引 |
|---|---|
| 索引会与文件漂移，要 `doctor --fix` | 不可能漂移 |
| 文件名含括号要转义，否则解析错位 | 不存在解析 |
| upsert 去重、悬空链接、重复行 | 不存在 |
| 文件写成、索引写失败 → 部分成功 | 单文件原子写，要么成要么不成 |
| 手工加的文件不出现，要重建 | 放进去就出现 |

代价是 `ls` 要读一遍所有文件。实测 100 条 × 2KB 仍在 10ms 量级，且 `cat`/`find` 本来就要读。

## 3. 文件格式

```markdown
---
title: 发版审批人
desc: 涉及生产发布或上线交接时触发
---

本项目每次发版前必须由小周审批，再执行 scripts/deploy.sh。

**Why:** 2026-11-23 起由小周接替。
**How to apply:** 准备交接单时固定填小周。
```

- 只有两个字段：`title`（标题）、`desc`（**什么场景该想起它**，不是内容摘要）。
- 两个字段都可省略：`title` 退化到首个 `# 标题`，再退化到文件名；`desc` 退化到首个非空非标题行。
- **其他 frontmatter 键原样保留**：`stele edit` 只改它认识的键，人写的自定义字段不会被抹掉。
- 文件名 = `<slug(title)>.md`，保留中英文与数字，其余转 `_`，≤ 48 字。
- **同名记忆视为重复**：`add` 报错并提示改用 `edit`（附带当前 etag），不静默产生两份。
  只有当「不同标题、同一个 slug」撞车（如 `a b` 与 `a/b`）时，才追加 `-2`、`-3`。

## 4. CLI

```
stele                                     # = stele ls --scope all，并附动作提示
stele ls   [--scope all|project|global] [--json]
stele cat  [--scope all] <id>...          # 一次最多 5 个
stele add  --title T [--desc D] [--scope project] [--stdin] [正文...]
stele edit <id> [--scope project] --etag E [--title T] [--desc D] [--stdin] [正文...]
stele rm   <id> [--scope project] --etag E
stele find <关键词...> [--scope all] [--limit 8]
stele doctor [--scope all]
stele version
```

设计要点：

- **`add` 与 `edit` 分开**。v0.1 用一个 `write` 带模式开关，导致「按文档更新会失败」这类问题；拆开以后每个动词只有一种语义。
- **`add` 撞名直接报错**，提示改用 `stele edit`（附当前 etag），绝不静默覆盖。
- **`edit` 的元数据自动继承**：只给 `--etag` 和新正文也能改，`title`/`desc` 保持原样；只给 `--desc` 则只改描述、正文不动。
- **`rm` 必须带 etag**。
- `ls` 按 mtime 倒序（最近的在前），每行 `ID  AGE  TITLE — DESC`。
- 全部支持 `--json`：`ls`/`cat`/`find` 返回数组，`doctor` 返回对象。

## 5. 投递：为什么不要 MCP

Agent 已经有 shell。一条命令比一个 server 省：不用常驻、不用重启、不用维护 JSON-RPC，出错信息直接可读。

| 通道 | 职责 | 失效场景 |
|---|---|---|
| 全局规则段（~1KB） | 让 Agent **知道**有这个工具 | 文档超预算被截断 |
| `SKILL.md` | 教**怎么用** | 客户端不看 skills |
| CLI | 真正**执行** | 没有 shell |

三条都不改客户端行为：不注册 hook、不接管 `autoMemoryDirectory`、不往仓库写文件。

## 6. 各 harness 落点

（见 `docs/HARNESS.md`，含证据与置信度）

## 7. 安全

- 写盘前扫 17 类凭证正则，命中即拒，**无绕过开关**。
- 自动剥离 `<private>...</private>`。
- 文件名只允许单段 `*.md`（大小写不敏感地排除 `MEMORY.md` 之类保留名）；逐级 `Lstat` 拒绝软链文件写入（允许记忆目录本身是软链）。
- 权限：目录 `0700`，文件 `0600`；原子写（临时文件 + `fsync` + `rename`）。
- `add` 在目录锁内完成「查重名 → 落盘」，并发不会产生两个同名文件。
- 已知限制：Windows 上没有跨进程锁。

## 8. 验收

`verify.sh` 八步：构建 → `go vet` → `go test -race` → 冷启动 → add/cat/edit/rm 往返 → etag 冲突 → 密钥拦截 → 安装脚本插入/幂等/卸载逐字节还原。全部在临时目录里跑。
