# Claude Code 扩展面（本机实测）

`claude --version` = `2.1.335 (Claude Code)`。`~/.claude` 是软链 → `<外部卷>/dev-home/claude`。

## 指令加载（已验证）
- `~/.claude/CLAUDE.md` 全文只有 109 字节：一句说明 + `@~/.agents/AGENTS.md` 的 import。
  也就是 Claude Code 实际读的是**共享主档**，与 Codex/dsh/omp 同一份文件。
- 工作区指令的实际观测：本机会话里出现 `~/.dsh/AGENTS.md` 被截到 65128 字节（dsh 侧），Claude 侧是整份 import（`@` 导入不省上下文）。

## Skills（已验证）
- 目录 `~/.claude/skills/<name>/SKILL.md`，本机 **64 项，其中 46 个是软链**，软链全部指向 `~/.agents/skills/<name>`。
- frontmatter 必填 `name` + `description`；`description` 写成触发条件（本机 `qiyu` 的写法可作范式：先说「什么时候用」，再说「怎么做」）。
- 结论：`~/.agents/skills/stele` + 一条软链就够，不需要复制文件。

## MCP（已验证存在，stele 不用）
- 配置在 `~/.claude.json` 顶层的 `mcpServers` 键（该文件 345KB、76 个顶层键，含大量项目记录与缓存）。
- 本机 `mcpServers` 当前 **0 个 server**，说明这个键是空的、可以安全地不碰。
- 结论：写 `mcpServers.smem` 需要整文件重序列化 345KB 配置——这正是 `stele` 要避免的成本。

## Hooks（已验证，16 个事件）
`~/.claude/settings.json` 里实际出现的事件：
`SessionStart`、`SessionEnd`、`UserPromptSubmit`、`Stop`、`StopFailure`、`SubagentStart`、`SubagentStop`、`TeammateIdle`、`PreToolUse`、`PostToolUse`、`PostToolUseFailure`、`PermissionRequest`、`PostCompact`、`Elicitation`、`ElicitationResult`、`PostToolBatch`。
- 条目形状：`[ { "hooks": [ { "type": "command", "command": "..." } ] } ]`。
- 本机的 hook 全部由 Orca 注入（`ORCA_PANE_KEY` / `ORCA_AGENT_HOOK_ROOT`）。
- 结论：hook 槽位是 Orca 的地盘，`stele` 不碰。

## 原生记忆
- `autoMemoryDirectory` / `autoMemoryEnabled` 目前**没有出现在** `~/.claude/settings.json` 里（`未确认` 这两个键在 2.1.335 的语义与生效条件）。
- 第三方工具（SMem）会往**项目级** `.claude/settings.local.json` 写这两个键，把 Claude 原生 Auto Memory 指到自己的目录。`stele` 不做这件事：接管客户端的原生记忆，代价大于收益。

## Shell
- agent 可执行任意 shell 命令（评测里 `claude -p ... --dangerously-skip-permissions` 跑通）。

## 对 stele 的结论
- 投递通道：共享主档规则段（通过 `@~/.agents/AGENTS.md` 已经生效）+ `~/.claude/skills/stele` 软链。
- 不需要：`~/.claude.json`、`~/.claude/settings.json`、项目 `.claude/settings.local.json` 的任何改动。
- 回退：删软链 + 删规则段，`~/.claude.json` 345KB 一个字节都不动。
