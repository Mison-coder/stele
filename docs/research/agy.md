# Antigravity 扩展面调研（只读，收紧范围）

调研时间：本会话。约束：全部命令 `timeout 15`；只读；未使用 mdfind / find / du / 递归扫 node_modules / strings 大二进制。
JSON 只打印键名与结构；`remoteControlHostname` 等可能含敏感信息的值已标记 redacted、未打印。

---

## 1. 是否安装 Antigravity / 是否有 `agy` 命令

| 检查 | 命令 | 结果 |
| --- | --- | --- |
| CLI | `command -v agy` | 未找到（NOT_FOUND） |
| `~/.local/bin` | `ls ~/.local/bin`（共 76 项，已全看） | 无 `agy`、无任何含 `antig`/`agy` 的条目 |
| 应用 | `ls /Applications`（共 62 项，已全看） | 无 `Antigravity.app`，也无 Gemini 相关 app |
| 应用直查 | `ls -d /Applications/Antigravity.app` | No such file or directory |

**结论：本机未安装 Antigravity 应用，也没有 `agy` CLI（已验证）。**
但配置与运行态残留完整存在，说明曾安装过、后被移除：

- `~/.gemini/antigravity/` 存在，mtime 2025-11-12 ~ 11-17
- `~/.gemini/antigravity/bin/agentapi` 内容是一层 shim：
  `exec "/Applications/Antigravity.app/Contents/Resources/bin/language_server" agentapi "$@"`
  —— 该目标路径已不存在，此 shim 现在必然失败（已验证）。
- `~/.gemini/antigravity/antigravity_state.pbtxt` 记录 onboarding 已完成、迁移已完成、有 installation_uuid（值未展开）。

---

## 2. `~/.gemini/config/mcp_config.json`

真实内容（23 字节，全文，无密钥）：

```json
{
  "mcpServers": {}
}
```

- 顶层键：仅 `mcpServers`（object）。
- **当前配置的 server 数量：0**（没有 server 名可列）。
- 条目字段（本机为空，无法从实例读；以下来自随包文档 `builtin/skills/agy-customizations/docs/mcp_servers.md`，标**推断**）：
  - 本地 stdio 型：`command`（string，必需）、`args`（array[string]，可选）、`env`（object，可选）
  - 远程型：`url`（string，HTTPS，必需），走 Streamable HTTP
  - 文档未出现 `type` / `disabled` 字段；`disabled` 在 hooks 文档里是 hook 级字段，MCP 处未见（未确认）。
- 全局路径语义：文档明写 `~/.gemini/config/mcp_config.json` 为全球生效（已验证：文档原文）。

## 3. hooks

**关键发现：`~/.gemini/config/hooks.json` 是空对象 `{}`（3 字节）。真钩子挂在 `~/.gemini/settings.json`。**

`~/.gemini/settings.json` 顶层只有一个键：`hooks`。其下 4 个事件，每事件 1 条：

| 事件 | 条目结构 | handler 字段 | command 前 40 字符 |
| --- | --- | --- | --- |
| `BeforeAgent` | `[{ "hooks": [...] }]` | `type`=`command`, `command`, `timeout`=`10000` | `if [ -n "${ORCA_PANE_KEY-}${ORCA_AGENT_P` |
| `AfterAgent` | 同上 | 同上 | 同上 |
| `BeforeTool` | 同上 | 同上 | 同上 |
| `AfterTool` | 同上 | 同上 | 同上 |

- 条目是 `hooks` 数组包裹式；本机**没有** `matcher` 字段；`timeout` 是字符串 `"10000"`（毫秒）。
- command 内容是 Orca 注入的 pane/agent 环境判断脚本（前 40 字符已足够识别，未贴全文）。

**与 Antigravity 官方文档 schema 不一致（已验证差异，值得注意）：**
文档 `docs/hooks.md` 写的事件是 `SessionStart` / `PreToolUse` / `PostToolUse` / `PreInvocation` / `PostInvocation` / `Stop`；
其中 `PreToolUse`/`PostToolUse` 用 `matcher` + `hooks` 包裹，其余 4 个事件是**扁平**的 handler 数组；
hook 级还有 `enabled` 开关。
本机 settings.json 用的 `BeforeAgent/AfterAgent/BeforeTool/AfterTool` 属于 **Gemini CLI 风格**，与 Antigravity 文档事件名不重合 → 这些钩子在 Antigravity 里很可能根本不会被触发（推断；因应用未安装，无法实测）。

## 4. `~/.gemini/config/skills/`

- **不存在**：`ls ~/.gemini/config/skills/` → No such file or directory（已验证）。
- `~/.gemini/config/` 一层实际内容：`.migrated`(0B)、`config.json`、`hooks.json`、`mcp_config.json`、`node_modules/`、`plugins/`、`projects/`、`sidecars/`。
- 但**内置 skills 存在**：`~/.gemini/antigravity/builtin/skills/` 有 13 个目录：
  `agy-customizations`, `antigravity_guide`, `automation`, `generative_ui`, `migrate-agent-settings`, `migrate-workflows`, `native_swarm`, `permissioned-github`, `plugin`, `run-workflow`, `swarm_monitor`, `swarm_narrator`, `ui-plugin-navigation`
- 抽读 `agy-customizations/SKILL.md` 的 frontmatter（仅两个字段 + 正文首标题）：

```yaml
name: agy-customizations
description: >-
  Comprehensive guide and reference for the Antigravity Customization System.
  Use to explain how customizations work, their loading priority, discovery
  mechanisms, and to guide the creation of skills, rules, plugins, hooks, and
  MCP servers.
```
  目录内还有 `docs/{rules,hooks,mcp_servers,plugins,skills,json_configs}.md`。
- 该 skill 的 `skills.md` 说：skill = 某个 customization root 下 `skills/<name>/SKILL.md`，`SKILL.md` 必需、带 YAML frontmatter；支持 progressive disclosure（正文只引用，按需再读 references）。
- 用户级 customization root 文档口径：项目内 `.agents/`；全局 `~/.gemini/config/`（`json_configs.md` 原文）。所以全局用户 skill 的规范位置应是 `~/.gemini/config/skills/`（推断，由文档 + 目录缺失推得；应用不在，无法实测）。

## 5. 规则 / skills / memory / sandbox 相关键名

### `~/.gemini/settings.json`
- 顶层键只有 `hooks`。**没有** `rules`/`systemPrompt`/`memory`/`sandbox`/`GEMINI.md`/`AGENTS.md` 相关键（已验证）。

### `~/.gemini/config/config.json`（666B，0600）
顶层键：`plugins`、`sidecars`、`userSettings`。
- `plugins.swarm.enabled` : bool
- `sidecars["swarm/swarm_board"]` : { `projectId`, `resolvedPermissions`(空对象), `schemaVersion` }
- `userSettings`（8 键，与 sandbox/approval 强相关，值均为枚举/bool，无敏感信息）：
  - `enableTerminalSandbox` = `true`
  - `sandboxEnabledAtV2Migration` = `true`
  - `autoExecutionPolicy` = `CASCADE_COMMANDS_AUTO_EXECUTION_AUTO`
  - `permissionPreset` = `AGENT_PERMISSION_PRESET_AUTO`
  - `nonWorkspaceFileAccessPolicy` = `AGENT_SETTING_POLICY_ASK`
  - `permissionGrantsV2Migrated` = `true`
  - `themeMode` = `THEME_MODE_INHERIT`
  - `remoteControlHostname` = `<redacted>`
- **注意：全局规则文件的位置不在这些 JSON 里配置**，是目录发现制（见下）。不存在 `~/.gemini/GEMINI.md`、`~/.gemini/AGENTS.md`（已验证：两条 ls 均 No such file）。

### 规则机制（来自随包 `docs/rules.md`，**已验证为文档原文**）
- 位置：任意目录下的 `GEMINI.md` / `AGENTS.md`，系统从 cwd 向上走到仓库根，逐层加载；作用于该目录及子目录（层级式）。
- 格式：纯 Markdown，**不支持 frontmatter**，目录作用域内总是生效。
- 合并：自动去重，同一规则每会话只应用一次；plugin 内的规则在 plugin 启用时加载。
- 限额：单文件 **24,000 字节**（含 `@[label](path)` 展开后），超出按行截断；全局/always-on 规则共享 **20,000 token** 规则预算（`defaultRulesBudget`），超预算的规则从整段内联降级为**文件路径指针**（agent 需要时自己去读）。builtin plugin 附带的规则不计入该预算、始终全文内联。
- 另有 `plugins.json` / `skills.json`（同一 schema：`inherits[]` + `entries[]`，entries 支持 `path` + `include_only`/`exclude` 正则），可显式注册默认发现路径之外的目录；`inherits` 可继承其他配置文件并做 include/exclude。

## 6. `~/.gemini/antigravity/` 与 `~/.gemini/config/projects/`

`~/.gemini/antigravity/`（一层，19 项）= Antigravity 的**运行态/数据目录**，不是配置目录：

| 名称 | 观感用途 |
| --- | --- |
| `agyhub_summaries_proto.pb` (286B) | 会话摘要 protobuf |
| `conversation_summaries.db` (+ `-shm`/`-wal`, 49KB) | 会话摘要 SQLite（**最接近"长期记忆"的落盘物**） |
| `conversations/` | 会话库，里面 1 个 `*.db`（`1ad2960b-...db` + shm/wal） |
| `antigravity_state.pbtxt` (888B) | onboarding / 迁移状态 |
| `installation_id` (36B) | 安装标识 |
| `bin/` | `agentapi`(shim, 指向已删除的 app)、`webm_encoder` |
| `brain/` | 1 个 uuid 目录，其下 `.system_generated/logs/`、`.user_uploaded/`(空)、`scratch/`(空) —— 是**产物/附件区，不是知识库** |
| `builtin/` | `.checksum`、`.manifest`、`keep.txt`、`plugins/swarm`、`skills/`(13 个) |
| `plugin_data/swarm`、`sidecar_data/`、`lib/node_modules`、`cache/`、`annotations/`、`presence/*.lock`、`scratch/`(空)、`crashes/`(空)、`daemon/`(空) | 支撑目录 |

没有名为 `memory`/`knowledge`/`rules`/`agents` 的目录（浅层 grep 仅命中 `brain`，即上述产物区）。

`~/.gemini/config/projects/`：每个 project 一个 `<uuid>.json`，本机只有 1 个：
`5aa4b234-...json` → `{ id, name: "swarm/swarm_board", projectResources: {}, permissionGrants: { permissionGrants: {}, v2Migrated: true }, settings: { artifactReviewMode: "ARTIFACT_REVIEW_MODE_TURBO" } }`。是**项目级权限/设置快照**，无记忆类字段。

`~/.gemini/projects.json`：`{ "projects": { "/private/tmp/gemini-ws": "gemini-ws", "/private/tmp/agent-test/work-gemini": "work-gemini", "<用户文档目录>/… project/smem-eval": "smem-eval" } }` —— 路径→项目名的映射，3 条。

其余空目录（`config/plugins/`、`config/sidecars/` 均为空）说明插件系统未落地任何第三方插件。

---

## 7. 是否支持「全局规则文件 + SKILL.md + shell 命令」式的外部 Markdown 记忆

逐条给结论与置信度：

1. **全局规则文件可用**：Antigravity 支持 `GEMINI.md`/`AGENTS.md` 层级发现，且**没有**要求必须放在 `~/.gemini/`；但"全局"这一级在本机并不存在实体文件。文档只描述了「从 cwd 向上到仓库根」的目录链，没有明说 `~/.gemini/GEMINI.md` 这类用户级全局 rule 文件——**高置信**（机制存在）；用户级全局文件的确切落点 **未确认**（应用不在，无法验证；文档只说 attention 到 repo root 为止，另设 20k token 的 "always-on and global rules" 预算，暗示确实有全局级来源，但没给路径）。
2. **SKILL.md 机制可用**：skill = `skills/<name>/SKILL.md` + YAML frontmatter（`name`、`description`），带 progressive disclosure；可放在任意 customization root，全局根为 `~/.gemini/config/`，也可用 `skills.json` 的 `entries[].path` 指向任意目录（比如外部 Markdown 记忆仓库）。**高置信**（文档 + 13 个内置实例 + 目录结构三重印证）。注意：用户没有 `~/.gemini/config/skills/`，也没有 `skills.json`，即当前**没有**自定义 skill 在用。
3. **shell 命令可用**：hooks 的 handler `type: "command"` + `timeout` 是文档化能力，事件覆盖工具调用前后与模型调用前后，理论上可在会话开始/工具调用后跑 `cat memory.md` 或写回记忆文件。**机制中置信**：本机唯一实例（Orca 那 4 条）用的是**不匹配文档的事件名**，说明要么文档版本与已装版本不同，要么这些钩子本就无效——因此"能跑自定义 shell 记忆钩子"在本机**未确认**。
4. **组合结论**：把外部 Markdown 记忆接进来，最稳的两条路是（a）规则文件——会话目录链内的 `GEMINI.md`/`AGENTS.md`，24KB/20k token 双重预算，超预算降级为指针；（b）skill——`SKILL.md` 只做索引、正文用 Read 工具按需读外部记忆文件（这正是 progressive disclosure 的设计意图）。用 hook 做"自动读写记忆"风险最高（schema 漂移已实证）。**整体：支持，但当前机器没有任何一条在生效**（无 app、无 CLI、全局 skill 目录与 skills.json 均缺失）。

### 未确认项
- 文档版本 vs 本机残留版本的对应关系（无 CLI 可查版本）。
- `~/.gemini/config/projects/*.json` 与 `agyhub` 摘要库是否参与模型上下文注入（无 app 可测）。
- MCP 条目是否支持 `type`/`disabled` 字段（本机 0 个 server，文档未列）。

### 只读声明
本次未修改、未创建、未删除除本文件外的任何用户文件；未安装任何东西；未启动任何服务。
