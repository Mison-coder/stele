# dsh / dsh-tui 扩展面（本机实测）

`dsh --version` = `0.2.2-rc.5`。启动方式：`dsh [--profile] <name> [--patch <file>]`；每个 profile 是「plugin bundle 层 + 自己的 patch + home 层 patch + --patch 覆盖」叠加出来的。

## profile 组成（已验证）
- `~/.dsh/profiles/dsh-tui/cordis.yml` 内容就是一个空数组 `[]`——真正的树由 `package.json` 的 `dsh.profile.bundles` 组合：
  `@deepseek-ai/dsh-base`、`@deepseek-harness-tui/dsh-tui`、`dsh-union-search`、`dsh-plugin`。
- home 层 `~/.dsh/cordis.patch.yml` 覆盖所有 profile（渠道、模型路由、沙箱策略都在这里）。
- profile 自身 patch 里配了：web search provider、`sandbox-policy: danger-full-access`、`approval: never`、`subagent.maxActiveSubagents: 20`。

## 指令加载（已验证）
- `~/.dsh/AGENTS.md` 是**软链** → `~/.agents/AGENTS.md`（108277 字节）。
- 预算 **65536 字节，截尾巴**：本机会话里实际出现 `Workspace instruction budget 65536 bytes: truncated ~/.dsh/AGENTS.md from 108277 to 65128 bytes`。
- 没找到可调的配置键（`cordis.yml`/`cordis.patch.yml` 里没有 budget/instructions 相关键）。
- **后果**：任何要 dsh 看得到的规则段，必须落在主档前 65KB 内。追加到 108KB 末尾等于只对 Codex/Claude/omp 生效，对 dsh 无效。

## Hooks（已验证，且槽位已被占用）
- `~/.dsh/cordis.patch.yml` 第 1-7 行：Orca 托管，挂 `@deepseek-ai/dsh-hooks-claude-code`，`configPath: ~/.orca/agent-hooks/dsh-hooks.json`。
- 该桥接包默认 `defaultTimeoutMs = 600000`，只在 hook 自己没写 timeout 时生效。
- **结论**：dsh 的 hook 通道已经归 Orca 管（文件头写「managed by Orca; do not edit」）。`stele` 去抢这条通道会和 Orca 打架，直接放弃。

## Skills
- profile 依赖与 bundle 里没有任何 skill 相关包（`@deepseek-ai/` 下只有 cosmokit、dsh-hook-protocol、dsh-hooks-claude-code、schemastery）。
- `~/.dsh/plugins/` 只有一个 visual-journal 的 tgz 和一个 env 快照。
- 结论：**未发现 SKILL.md 支持**（`未确认`——本想用 `dsh --profile dsh-tui --dump-config` 拿组合后的完整插件树，但该命令会写 `profiles/dsh-tui/cordis.yml`，在只读沙箱下报 `EPERM`，所以没能验证到底）。

## MCP
- bundle 与依赖列表里同样没有 mcp 相关包（`未确认`，原因同上）。

## Shell
- `sandbox-policy.mode = danger-full-access`、`approval.policy = never`（dsh-tui 档案），agent 可自由执行 shell。记忆臂评测里 dsh 就是靠 shell 调 `smem` 通过的。

## 对 stele 的结论
- 投递通道：只靠 `~/.agents/AGENTS.md` 里**靠前**的规则段（< 65KB 位置）。
- 不用：skill（不支持）、hook（槽位被 Orca 占了）、MCP（未确认且不必要）。
- 验证手段：开一个新会话看 workspace instruction 提示里有没有截断，或 grep 主档前 64KB。
