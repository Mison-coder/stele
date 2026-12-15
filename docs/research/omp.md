# omp 扩展面（本机实测）

`omp` = `~/.local/bin/omp`，Mach-O x86_64 单二进制，`omp/19.6.0`。支持 `--model/--smol/--slow/--plan/--preset/--goal/--prewalk`，`PI_*` 环境变量前缀。

## 权威证据来源
`omp render-system` 会打印「一个新会话在本目录下真正发送的系统提示」，包含 settings、skills、rules、context files、extensions、MCP tools。这是全五个 harness 里唯一能自证注入内容的命令，验证时直接拿它对比。

## 指令加载（已验证）
- `<repo-rules>` 段落开头：`MUST follow these context files for all tasks:`，随后是 `<file path="~/.agents/AGENTS.md">` 的**全文**。
- 也就是 omp 直接吃共享主档 `~/.agents/AGENTS.md`，与 Claude/Codex/dsh 同一份。
- 另有 `<project-context>` / `<workstation>`（OS、Arch、当前模型）。

## Skills（已验证）
- `<skills>` 区块逐条列出 `name: description`，与 `~/.agents/skills/` 的目录一致。
- 配置键（`omp config list --json` 实测）：
  - `skills.enabled = true`
  - `skills.enableAgentsUser = true`（读 `~/.agents/skills`）
  - `skills.enablePiUser = true`、`skills.enablePiProject = true`
  - `skills.enableClaudeProject = true`（读项目 `.claude/skills`）
  - `skills.enableSkillCommands = true`（注册成 `/skill:<name>`）
  - `skills.registryUrl = https://skills.omp.sh`
- `omp skill list --json` / `omp skill install <dir> -g` 可管理；`-g` 指用户全局。
- 技能正文用 `skill://<name>` URI 按需读取（系统提示里明确写 `Matching skill → MUST read skill://<name> first`）。
- 结论：`~/.agents/skills/stele/SKILL.md` 一次投放，omp 与 Claude/Codex 同时生效，**不需要额外注册**。

## MCP（已验证存在，v1 不用）
- 系统提示的 Tool Inventory 包含 MCP tools；配置层在 `omp config`（支持 `--scope global|project`），项目层是 `<cwd>/.omp`。

## 其它相关键（实测）
- `contextFiles.extra`：额外指令文件名列表，「loaded beside AGENTS.md」——说明 AGENTS.md 是默认入口。
- `skillful`：控制是否在系统提示里列 skills；关掉可省上下文。
- `compaction.experimentalContextManagement`、`mnemopi.recallContextTurns`、`hindsight.*`：omp 自带的记忆/回顾机制（未深挖）。
- `ttsr.builtinRules` / `ttsr.disabledRules`：与我们的记忆规则无关，别混。

## 对 stele 的结论
- 投递通道：`~/.agents/AGENTS.md` 规则段 + `~/.agents/skills/stele/SKILL.md`，**零额外配置**。
- 验证手段：`omp render-system | grep -A2 '<repo-rules>'` 与 `<skills>` 段落。
- 注意：omp 会把整份 AGENTS.md 注入系统提示，规则段越短越好；写长了是每个会话都付费。
