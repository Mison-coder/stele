# Codex CLI 扩展面（本机实测）

版本线索：`~/.codex` 为软链指向 `<外部卷>/dev-home/codex`；config.toml 1031 行，225 个 `[projects."..."]`。

## 指令加载
- 全局 `$CODEX_HOME/AGENTS.md` 整份注入，不占项目预算。
- `~/.codex/AGENTS.md` 在本机是**软链** → `~/.agents/AGENTS.md`（108277 字节）。
- 项目级从仓库根到 cwd 的 `AGENTS.md` 链，受 `project_doc_max_bytes` 限制。**本机显式设为 163840**（config.toml:13），而全局文档里记录的默认值是 32768。
- `AGENTS.override.md` 非空时顶掉同目录 `AGENTS.md`；本机 `~/.codex/AGENTS.override.md` 不存在。
- 结论（已验证）：`stele` 的规则段只要写进 `~/.agents/AGENTS.md`，Codex 全局可见，且不受项目预算裁剪。

## Skills
- 目录：`$CODEX_HOME/skills/<name>/SKILL.md`，本机 46 项，其中 **19 个是软链**（指向 `~/.agents/skills/*` 或仓库内目录）。
- `$CODEX_HOME/skills/.system/` 是内置 skill（create-statusline / imagegen / match-settings-to-the-task / openai-docs / review-agent）。
- 结论（已验证）：软链可被识别，因此 `~/.agents/skills/stele` + 软链到 `~/.codex/skills/stele` 可行。

## MCP
- `config.toml` 的 `[mcp_servers.<name>]`：字段见过 `command`、`args`、`env`（子表）、`startup_timeout_sec`；远程 server 用 `url`。
- 本机已配 2 个：`node_repl`（本地 stdio）、`openaiDeveloperDocs`（远程 url）。
- 结论（已验证）：MCP 可用，但 `stele` v1 不依赖它。

## Hooks
- `$CODEX_HOME/hooks.json`，9 个事件：SessionStart / UserPromptSubmit / PreToolUse / PermissionRequest / PostToolUse / SubagentStart / SubagentStop / Stop / Interrupt。
- 条目形状：`[{ "hooks": [{ "type": "command", "command": "..." }] }]`，本机全部由 Orca 注入（`orca-agent-hook-form=2`）。
- 结论：hook 是 Codex 的既有扩展点，但 `stele` 不用它——用它就要在每次会话/每次提示词付一次进程开销，且与 Orca 的 hook 抢同一份配置。

## Shell
- `codex exec` 支持 `--skip-git-repo-check`、`--dangerously-bypass-approvals-and-sandbox`；记忆臂的评测就是靠 shell 调 `smem` 二进制完成的。

## 对 stele 的结论
- 投递通道：`~/.agents/AGENTS.md` 规则段（必选）+ `~/.codex/skills/stele/SKILL.md`（软链）。
- 不需要：MCP 注册、hooks、任何 `[projects]` 级配置。
- 代价：模型必须记得「先跑 `stele ls`」，靠规则段的强制措辞保证。
