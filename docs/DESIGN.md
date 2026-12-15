# mem 设计

一个只做一件事的工具：**让多个 Agent 读写同一份纯 Markdown 记忆**。

不注册 hook，不接管客户端原生记忆，不往你的每个仓库里写配置文件。

## 0. 一句话

```
mem ls | mem cat F | mem write | mem rm | mem find Q | mem doctor
```

记忆是磁盘上的 Markdown；`mem` 是唯一入口；其他都靠 Agent 自己调命令。

## 1. 目标与非目标

**目标**

- 一份记忆，五个 harness 都能用：codex、claude code、dsh/dsh-tui、agy、omp。
- 安装 = 放一个二进制 + 一个 SKILL.md + 一小段全局规则。零配置文件生成。
- 冷启动 < 10ms，单文件二进制，纯标准库，无守护进程、无数据库、无网络。
- 与 Claude Code 原生记忆格式、SMem 存储布局兼容，旧记忆可以直接搬过来。
- 可回退：删掉三样东西即完全消失，不留残留文件。

**非目标**

- 不做向量检索、不做 embedding、不做自动摘要。
- 不做自动注入（那是 hook 的活，也是侵入的来源）。
- 不支持 Windows 以外的花活（代码保持可移植，但不为它上 CI 矩阵）。
- v1 不提供 MCP server。理由见 §5。

## 2. 存储布局

```
${MEM_HOME:-~/.mem}/
├── global/                    # 跨项目个人偏好
│   ├── MEMORY.md              # 索引，≤200 行 / 25KB
│   └── <slug>.md              # 主题
└── projects/
    └── <repo-id>/             # 一个仓库一份
        ├── MEMORY.md
        └── <slug>.md
```

`repo-id` = `<仓库目录名 slug>-<8 位 hash>`，hash 取 `git remote.origin.url` 归一化后的 SHA-256 前 8 位；没有 origin 时取主仓库真实路径。嵌套 worktree 归到主仓库，因此 worktree 自动共享同一份记忆。

选择这个算法而不是自造一个，是为了让 `~/.smem/projects/*` 能直接 `mv` 过来。

### 主题文件格式

```markdown
---
name: 生产发版审批人约定
description: 涉及生产发布、上线交接或部署审批时触发
type: project
---

本项目每次生产发版前必须由小周审批放行。

**Why:** 2026-11-23 起由小周接替。
**How to apply:** 准备交接单时固定填小周。
```

- 三个字段固定：`name`、`description`、`type`。
- `type` ∈ `user` | `feedback` | `project` | `reference`。
- 兼容读取无 frontmatter 的手写 `.md`（`name` 取文件名，`description` 取首行）。
- 正文是唯一真相；`MEMORY.md` 只是指针，格式 `- [name](file.md) — description`。

## 3. CLI 面

六个动词，全部支持 `--json`。

| 命令 | 作用 | 关键参数 |
|---|---|---|
| `mem` | 无参 = 打印索引 + 可用动作提示 | `--scope` |
| `mem ls` | 索引 | `--scope all\|project\|global`，`--manifest` 带 etag/type/age |
| `mem cat` | 读正文 | `--scope`，多个文件一次读完 |
| `mem write` | 新建或更新 | `--type`、`--name`、`--desc`、`--scope`、`--file`+`--etag`、`--stdin` |
| `mem rm` | 删除 | `--scope`、`--etag`（必填，防盲删） |
| `mem find` | 检索 | `--scope`、`--type`、`--limit` |
| `mem doctor` | 体检 | `--fix`：补索引、报告超限与未登记文件 |

设计约束

- **写必须带 etag 才能覆盖**。读的时候返回 12 位 SHA-256 前 12 位；不带 etag 的 `write` 落到同名文件时直接报错，逼调用方先读。
- **删除必须带 etag**。
- **所有命令在非 git 目录下失败并给出可操作提示**（`--scope global` 除外）。
- 输出人类可读为主；`--json` 供脚本与测试使用。`ls`/`doctor` 返回对象，`cat`/`find` 返回顶层数组。
- `find` 只返回分数大于 0 的条目（一个 token 都没对上的不列出）。
- 非 git 目录下 `--scope all` 的 project 段返回 `null`，显式 `--scope project` 才报错。
- `doctor` 只报告、退出码恒为 0；缺 `--etag` 的 `rm` 归用法错误（2），etag 不符归运行错误（1）。
- 索引上限按 200 行 / 25×1024 字节判断。

## 4. 安全

- 写盘前扫 17 类凭证正则（私钥头、Anthropic/OpenAI key、GitHub token/PAT、GitLab PAT、AWS AK、Google API key、Slack token 与 webhook、Stripe live、JWT、HuggingFace/npm token、`Bearer` 头、URL 里的 access_token、带密码的 DB URI），命中即拒，**不提供任何绕过开关**——agent 能被诱导使用逃生口，等于没有防线。误伤方向可接受：宁可让说明性文字换个说法，也不放行真凭证。
- 自动剥离 `<private>...</private>`。
- 文件名只允许单段 `*.md`，禁止路径分隔符、`..`、`MEMORY.md`；逐级 `Lstat` 拒绝软链目录写入。
- 权限：目录 `0700`，文件 `0600`。
- 原子写：同目录临时文件 + `fsync` + `rename`；目录级 `flock` 串行化写。
- 已知限制：Windows 上没有跨进程锁（`lock_other.go` 是 `//go:build !unix` 的空实现），多进程并发写同一作用域可能丢索引行。Unix 上是完整的。

## 5. 投递方式（为什么不要 MCP）

Agent 已经有 shell。给它一条命令，比给它一个 server 更省：不需要进程常驻、不需要客户端重启、不需要维护 JSON-RPC、出错时错误信息直接可读。

| 通道 | 需要什么 | 失效场景 |
|---|---|---|
| 全局规则段 | 客户端读 AGENTS.md/CLAUDE.md | 文档超预算被截断 |
| SKILL.md | 客户端支持 skills | 客户端不看 skills |
| MCP | 每个客户端各注册一次 | 要重启、要维护协议 |

三条通道互补：**规则段保证「知道有这个工具」，skill 给「怎么用」，CLI 才是执行**。三者都不改客户端行为。

## 6. 各 harness 落点

调研结论最重要的发现：**这台机器已经有一个事实上的共享中枢**，`mem` 不需要新造接口，只要插进去。

```
~/.agents/AGENTS.md            ← 唯一规则主档
   ├─ ~/.claude/CLAUDE.md        109 字节，内容就是 @~/.agents/AGENTS.md
   ├─ ~/.codex/AGENTS.md         软链
   ├─ ~/.dsh/AGENTS.md           软链（但只读前 65536 字节）
   └─ omp                       直接作为 <repo-rules> 全文注入

~/.agents/skills/<name>/SKILL.md  ← 唯一 skill 源
   ├─ ~/.claude/skills/<name>    软链（本机 66 个）
   ├─ ~/.codex/skills/<name>     软链（本机 19 个）
   └─ omp                        skills.enableAgentsUser = true，直接读
```

| harness | 版本 | 全局规则入口 | skill | shell | mem 怎么投递 |
|---|---|---|---|---|---|
| claude code | 本机已装 | `~/.claude/CLAUDE.md` → `@import` 主档 | `~/.claude/skills`（软链） | 有 | 规则 + skill |
| codex | 本机已装 | `~/.codex/AGENTS.md` → 软链主档；项目链预算本机 163840 | `~/.codex/skills`（软链） | 有 | 规则 + skill |
| dsh / dsh-tui | 0.2.2-rc.5 | `~/.dsh/AGENTS.md` → 软链主档，**只读前 65536 字节** | 未发现支持 | 有（danger-full-access） | 只投规则，且必须靠前 |
| agy (Antigravity) | **本机未安装** | 自动发现 `GEMINI.md`/`AGENTS.md`，单文件 24KB、always-on 20k token | `config/skills`（本机不存在，仅内置 13 个） | 有 | 规则 + skill（置信度低） |
| omp | 19.6.0 | 主档全文进 `<repo-rules>` | `~/.agents/skills`（原生读） | 有 | 规则 + skill |

三条约束直接决定实现：

1. **规则段必须靠前**。dsh 截断 65536 字节，主档已 108KB，追加到末尾对 dsh 无效。
2. **skill 只放一份**，放在 `~/.agents/skills/mem/SKILL.md`，其余靠软链，别再复制四份。
3. **不要碰 hook**。Claude 的 hooks 由 Orca 注入，Codex 的 hooks.json 同样是 Orca 的，dsh 的桥接 configPath 也指向 `~/.orca/agent-hooks/`。抢这条通道必然冲突，而 `mem` 根本不需要它。

## 7. 验收

`verify.sh` 八步：构建 → `go vet` → `go test -race` → 冷启动计时 → 读写往返 → etag 冲突拒绝 → 密钥拦截与删除 → 安装脚本插入/幂等/卸载逐字节还原。全部在临时目录里跑。

harness 侧的验收靠各客户端自证：`omp render-system` 能打印真实注入的系统提示，其余靠软链与 import 的实际解析结果。真机验收清单只记录事实：命令、退出码、输出片段。
