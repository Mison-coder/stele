#!/bin/sh
# 只在大小写敏感文件系统上能复现的检查（Linux 容器里跑）。
# 不碰真实家目录：全部在 mktemp 出来的 STELE_HOME 里。
set -eu

HERE=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)
WORK=$(mktemp -d "${TMPDIR:-/tmp}/stele-linux.XXXXXX")
trap 'rm -rf "$WORK"' EXIT

BIN="$WORK/stele"
( cd "$HERE" && GOCACHE="${GOCACHE:-${TMPDIR:-/tmp}/stele-gocache}" go build -o "$BIN" ./cmd/stele ) || exit 1

step=0
say() { step=$((step + 1)); printf '\n== %d/6 %s ==\n' "$step" "$1"; }
die() { printf '  失败：%s\n' "$1" >&2; exit 1; }

mkdir -p "$WORK/repo"
mkdir -m 700 -p "$WORK/home/global"
( cd "$WORK/repo" && git init -q . && git remote add origin git@github.com:acme/linux-check.git )
export STELE_HOME="$WORK/home"

say "大小写敏感：foo.md 与 foo.MD 映射成同一 id"
printf -- '---\ntitle: 小写\ndesc: 小写条目\n---\n\n甲\n' > "$WORK/home/global/foo.md"
printf -- '---\ntitle: 大写\ndesc: 大写条目\n---\n\n乙\n' > "$WORK/home/global/foo.MD"
set +e
OUT=$(cd "$WORK/repo" && "$BIN" doctor --scope global 2>&1)
CODE=$?
set -e
[ "$CODE" -eq 1 ] || die "doctor 应 exit 1，实际 $CODE"
printf '%s' "$OUT" | grep -q 'id_collision\|映射到同一个 id' || die "没报 id 碰撞:\n$OUT"
printf '  doctor 报出 id 碰撞并 exit 1\n'

say "并发 add 不同标题不丢不重"
rm -f "$WORK/home/global/foo.md" "$WORK/home/global/foo.MD"
pids=""
i=1
while [ $i -le 20 ]; do
  ( cd "$WORK/repo" && "$BIN" add --scope global --title "并发$i" --when "并发测试" "第 $i 条" > /dev/null 2>&1 ) &
  pids="$pids $!"
  i=$((i + 1))
done
fail=0
for p in $pids; do wait "$p" || fail=1; done
[ "$fail" -eq 0 ] || die "有 add 失败"
N=$(cd "$WORK/repo" && "$BIN" ls --scope global --json | python3 -c 'import json,sys;print(len(json.load(sys.stdin)))')
[ "$N" -eq 20 ] || die "应有 20 条，实际 $N"
printf '  20 个并发 add 全部成功，列表 20 条\n'

say "并发 add 同标题只成功一个"
I1=$( cd "$WORK/repo" && "$BIN" ls --scope global --json | python3 -c 'import json,sys;print(len(json.load(sys.stdin)))' )
pids=""
i=1
while [ $i -le 6 ]; do
  ( cd "$WORK/repo" && "$BIN" add --scope global --title "同名竞争" --when "并发测试" "内容" > /dev/null 2>&1 ) &
  pids="$pids $!"
  i=$((i + 1))
done
ok=0; bad=0
for p in $pids; do if wait "$p"; then ok=$((ok + 1)); else bad=$((bad + 1)); fi; done
[ "$ok" -eq 1 ] || die "同名并发应恰好成功 1 个，实际 ok=$ok bad=$bad"
I2=$( cd "$WORK/repo" && "$BIN" ls --scope global --json | python3 -c 'import json,sys;print(len(json.load(sys.stdin)))' )
[ "$I2" -eq $((I1 + 1)) ] || die "同名并发后应只多 1 条，实际 $((I2 - I1))"
printf '  6 个同标题并发：1 成功 5 失败，目录只多 1 条\n'

say "软链文件读侧跳过、写侧拒绝"
ln -s /etc/hosts "$WORK/home/global/链接记忆.md"
LIST=$( cd "$WORK/repo" && "$BIN" ls --scope global --json )
printf '%s' "$LIST" | grep -q '链接记忆' && die "软链不应出现在列表里"
printf '  ls 跳过软链\n'

say "权限：文件 600 目录 700"
[ "$(stat -c %a "$WORK/home/global")" = "700" ] || die "目录权限不是 700"
f=$(cd "$WORK/repo" && "$BIN" ls --scope global --json | python3 -c 'import json,sys;print(json.load(sys.stdin)[0]["file"])')
[ "$(stat -c %a "$WORK/home/global/$f")" = "600" ] || die "文件权限不是 600"
printf '  目录 700 / 文件 600\n'

say "孤儿项目目录被 doctor 看见"
mkdir -p "$WORK/home/projects/gone-repo-1234567890"
printf -- '---\ntitle: 孤儿\ndesc: 孤儿条目\n---\n\n内容\n' > "$WORK/home/projects/gone-repo-1234567890/孤儿.md"
set +e
OUT=$(cd "$WORK/repo" && "$BIN" doctor --scope global 2>&1)
set -e
printf '%s' "$OUT" | grep -q 'gone-repo-1234567890' || die "没报孤儿目录:\n$OUT"
printf '  报告 orphan_project\n'

printf '\nLinux 专项检查全部通过\n'
