#!/bin/sh
# release-notes.sh — 从 CHANGELOG 提取指定版本的发布说明。
#
#   scripts/release-notes.sh 0.4.0        # 打印 [0.4.0] 段的正文
#   scripts/release-notes.sh v0.4.0       # 带 v 前缀也认
#   scripts/release-notes.sh 0.4.0 --file # 写到 stdout 供 CI 用 body_path
#
# 发布说明要能让人直接决定升不升：这版有什么、修了什么、破坏性变更、怎么升。
# GitHub Release 的正文从这里取，保证「Release = CHANGELOG 对应段」，不另写一套。
set -eu

[ $# -ge 1 ] || { sed -n '2,7p' "$0"; exit 2; }

HERE=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
VERSION=${1#v}
shift || true

CHANGELOG="$HERE/CHANGELOG.md"
[ -f "$CHANGELOG" ] || { echo "release-notes: 找不到 CHANGELOG.md" >&2; exit 1; }

# 提取 ## [VER] 段：从该行之后到下一个 ## [ 开头的行（或 EOF）。
# 用 awk 保持零依赖；没有该段就报错退出——宁可失败也不要发空说明。
awk -v ver="$VERSION" '
  /^## \[/ {
    if (printing) { exit }
    if ($0 ~ "^## \\[" ver "\\]") { printing = 1; next }
  }
  printing { print }
' "$CHANGELOG" > /tmp/stele-release-notes.$$ || true

if [ ! -s /tmp/stele-release-notes.$$ ]; then
  rm -f /tmp/stele-release-notes.$$
  echo "release-notes: CHANGELOG 里没有 [$VERSION] 段" >&2
  exit 1
fi

# 段正文按原样输出；GitHub Release 会追加自动生成的 PR 列表。
cat /tmp/stele-release-notes.$$
rm -f /tmp/stele-release-notes.$$
