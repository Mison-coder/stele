#!/bin/sh
# stele 安装脚本：放进二进制、装一个 skill、往共享主档插一段规则。
# 不注册 hook，不写 MCP 配置，不碰任何仓库里的文件。
#
#   ./install.sh              # 安装
#   ./install.sh --dry-run    # 只打印将要做的事
#   ./install.sh --uninstall  # 移除（保留 ~/.stele 里的记忆）
set -eu

HERE=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
DRY=0
UNINSTALL=0
for arg in "$@"; do
  case "$arg" in
    --dry-run) DRY=1 ;;
    --uninstall) UNINSTALL=1 ;;
    -h|--help) sed -n '2,9p' "$0"; exit 0 ;;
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

# 用 python3 做带标记的块替换：可重复执行，不会重复插入。
patch_rules() {
  python3 - "$RULES" "$HERE/rules/AGENTS.md.block" "$UNINSTALL" "$DRY" <<'PY'
import sys, pathlib
target, block, uninstall, dry = sys.argv[1], sys.argv[2], sys.argv[3] == "1", sys.argv[4] == "1"
START, END = "<!-- stele:start -->", "<!-- stele:end -->"
p = pathlib.Path(target)
text = p.read_text(encoding="utf-8") if p.exists() else ""
body = pathlib.Path(block).read_text(encoding="utf-8").rstrip("\n")

if START in text and END in text:
    head, rest = text.split(START, 1)
    _, tail = rest.split(END, 1)
    rebuilt = head.rstrip("\n") + ("\n\n" if uninstall and head.strip() else "") + tail.lstrip("\n") if uninstall else head + body + tail
elif uninstall:
    print("  规则段不存在，跳过")
    sys.exit(0)
else:
    lines = text.split("\n")
    insert_at = 0
    for i, line in enumerate(lines):
        if i > 0 and line.startswith("## "):
            insert_at = i
            break
    else:
        insert_at = len(lines)
    head = "\n".join(lines[:insert_at]).rstrip("\n")
    tail = "\n".join(lines[insert_at:])
    rebuilt = head + "\n\n" + body + "\n\n" + tail.lstrip("\n")

if rebuilt == text:
    print("  主档内容未变化")
    sys.exit(0)
if dry:
    print("  [dry-run] 将更新", target)
    sys.exit(0)
shutil = __import__("shutil")
b = p.with_suffix(p.suffix + ".bak-stele")
if p.exists() and not b.exists():
    shutil.copy2(p, str(b))
p.write_text(rebuilt, encoding="utf-8")
print("  已更新", target, "（原文件备份为 AGENTS.md.bak-stele）")
PY
}

if [ "$DRY" -eq 1 ]; then say "stele 安装（dry-run）"; else say "stele 安装"; fi

if [ "$UNINSTALL" -eq 1 ]; then
  say "- 移除规则段"
  patch_rules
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
patch_rules

say ""
say "完成。验证："
say "  stele ls; stele doctor"
say "  grep -c 'stele:start' \"$RULES\"    # 期望 1"
say "  omp render-system | grep -A2 '<repo-rules>'   # omp 侧注入确认"
say "规则段体积约 $(wc -c < "$HERE/rules/AGENTS.md.block" | tr -d " ") 字节，远小于 dsh 的 65536 预算，位置在文件前部。"
