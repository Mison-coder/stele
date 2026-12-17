#!/bin/sh
# stele 安装脚本：放进二进制、装一个 skill、往共享主档插一段规则。
# 不注册 hook，不写 MCP 配置，不碰任何仓库里的文件。
#
#   ./install.sh              # 安装
#   ./install.sh --dry-run    # 只打印将要做的事
#   ./install.sh --uninstall  # 移除（保留 ~/.stele 里的记忆）
#
# 规则段的插入/移除由 stele 自己完成（stele rules install/uninstall）：
# 没有宿主依赖，规则块随二进制内嵌。
set -eu

HERE=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
DRY=0
UNINSTALL=0
for arg in "$@"; do
  case "$arg" in
    --dry-run) DRY=1 ;;
    --uninstall) UNINSTALL=1 ;;
    -h|--help) sed -n '2,10p' "$0"; exit 0 ;;
    *) echo "未知参数：$arg" >&2; exit 2 ;;
  esac
done

AGENTS_HOME=${AGENTS_HOME:-$HOME/.agents}
RULES="$AGENTS_HOME/AGENTS.md"
SKILL_DIR="$AGENTS_HOME/skills/stele"
BIN_DIR=${STELE_BIN_DIR:-$HOME/.local/bin}
CLAUDE_SKILLS=${CLAUDE_SKILLS:-$HOME/.claude/skills}
CODEX_SKILLS=${CODEX_SKILLS:-$HOME/.codex/skills}

say() { printf '%s\n' "$*"; }
run() {
  if [ "$DRY" -eq 1 ]; then say "  [dry-run] $*"; else "$@"; fi
}

# rules_target 选出用来执行规则段操作的二进制：
# 卸载时机器上通常已经有 ~/.local/bin/stele；全新安装则用刚构建的那个。
# 都没有就明确失败——绝不能用 python3 或临时正则代替，那正是要消灭的东西。
rules_target() {
  if [ -x "$BIN_DIR/stele" ]; then
    echo "$BIN_DIR/stele"
    return 0
  fi
  if [ -x "$HERE/stele" ]; then
    echo "$HERE/stele"
    return 0
  fi
  return 1
}

if [ "$DRY" -eq 1 ]; then say "stele 安装（dry-run）"; else say "stele 安装"; fi

if [ "$UNINSTALL" -eq 1 ]; then
  say "- 移除规则段"
  if RB=$(rules_target); then
    run "$RB" rules uninstall --agents-file "$RULES"
  else
    say "  找不到 stele 二进制，无法移除规则段；可从仓库重新构建后运行 stele rules uninstall"
  fi
  say "- 移除 skill 软链与目录"
  for d in "$CLAUDE_SKILLS/stele" "$CODEX_SKILLS/stele"; do
    if [ -L "$d" ]; then run rm -f "$d"; fi
  done
  if [ -d "$SKILL_DIR" ]; then
    run rm -f "$SKILL_DIR/SKILL.md"
    run rmdir "$SKILL_DIR" 2>/dev/null || true
  fi
  say "- 保留：$BIN_DIR/stele 与 ~/.stele（记忆在里面，需要彻底清理时手动删）"
  exit 0
fi

if [ ! -x "$HERE/stele" ]; then
  say "- 仓库根没有编译好的 stele，先构建"
  if [ "$DRY" -eq 1 ]; then
    say "  [dry-run] go build -o $HERE/stele ./cmd/stele"
  else
    ( cd "$HERE" && GOCACHE="${GOCACHE:-${TMPDIR:-/tmp}/stele-gocache}" go build -o "$HERE/stele" ./cmd/stele ) \
      || { echo "构建失败；请先执行 go build -o stele ./cmd/stele" >&2; exit 1; }
  fi
fi

say "- 安装二进制到 $BIN_DIR/stele"
run mkdir -p "$BIN_DIR"
run install -m 0755 "$HERE/stele" "$BIN_DIR/stele"

say "- 安装 skill 到 $SKILL_DIR"
run mkdir -p "$SKILL_DIR"
run install -m 0644 "$HERE/skills/stele/SKILL.md" "$SKILL_DIR/SKILL.md"

say "- 软链 skill 进各 harness（存在才链）"
if [ -d "$CLAUDE_SKILLS" ]; then run ln -sfn "$SKILL_DIR" "$CLAUDE_SKILLS/stele"; fi
if [ -d "$CODEX_SKILLS" ]; then run ln -sfn "$SKILL_DIR" "$CODEX_SKILLS/stele"; fi

say "- 往共享主档插规则段（${RULES}）"
if [ "$DRY" -eq 1 ]; then
  # dry-run 只打印计划，不要求二进制已就位：全新 checkout 上也要能跑。
  say "  [dry-run] stele rules install --agents-file $RULES"
else
  RB=$(rules_target) || { echo "找不到 stele 二进制" >&2; exit 1; }
  "$RB" rules install --agents-file "$RULES"
fi

say ""
say "完成。验证："
say "  stele ls; stele doctor"
say "  stele rules status              # 规则段位置与状态"
say "  omp render-system | grep -A2 '<repo-rules>'   # omp 侧注入确认"
say "规则段体积小（约 0.8KB），远小于 dsh 的 65536 字节预算，位置在文件前部。"
if [ "$DRY" -eq 0 ]; then
  say ""
  "$BIN_DIR/stele" rules status --agents-file "$RULES" | sed 's/^/  /'
fi
