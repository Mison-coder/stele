#!/bin/sh
# mem 一键验收。全部在临时目录里跑，不碰 ~/.mem 与任何 harness 配置。
#   ./verify.sh          # 正常跑
#   ./verify.sh --quick  # 跳过 -race（省时间）
set -eu

HERE=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
QUICK=0
[ "${1:-}" = "--quick" ] && QUICK=1

# Go 的默认缓存可能落在只读/外置路径上，这里固定到临时目录。
export GOCACHE=${GOCACHE:-${TMPDIR:-/tmp}/mem-gocache}
export GOTMPDIR=${TMPDIR:-/tmp}

WORK=$(mktemp -d "${TMPDIR:-/tmp}/mem-verify.XXXXXX")
trap 'rm -rf "$WORK"' EXIT

step=0
say() { step=$((step + 1)); printf '\n== %d/8 %s ==\n' "$step" "$1"; }
die() { printf '  失败：%s\n' "$1" >&2; exit 1; }

say "构建"
( cd "$HERE" && go build -o "$WORK/mem" ./cmd/mem ) || die "go build 失败"
"$WORK/mem" version > /dev/null || die "二进制无法执行"
printf '  %s\n' "$("$WORK/mem" version)"

say "静态检查"
( cd "$HERE" && go vet ./... ) || die "go vet 报错"

say "单元测试"
if [ "$QUICK" -eq 1 ]; then
  ( cd "$HERE" && go test ./... ) || die "单元测试失败"
else
  ( cd "$HERE" && go test -race ./... ) || die "单元测试（-race）失败"
fi

say "冷启动"
start=$(python3 -c 'import time;print(int(time.time()*1000))')
i=0
while [ $i -lt 20 ]; do "$WORK/mem" version > /dev/null; i=$((i + 1)); done
end=$(python3 -c 'import time;print(int(time.time()*1000))')
per=$(( (end - start) / 20 ))
printf '  20 次平均 %s ms\n' "$per"
[ "$per" -le 50 ] || die "冷启动太慢（${per}ms > 50ms）"

# 用临时 MEM_HOME + 临时 git 仓库，完全隔离。
export MEM_HOME="$WORK/home"
REPO="$WORK/repo"
mkdir -p "$REPO"
( cd "$REPO" && git init -q . && git remote add origin git@github.com:example/demo-repo.git )

say "读写往返"
MEM="$WORK/mem"
cd "$REPO"
"$MEM" write --type project --name "发版审批人" --desc "涉及生产发布时触发" "本项目发版前必须由小周审批。" > /dev/null || die "write 失败"
[ -f "$MEM_HOME"/projects/*/MEMORY.md ] || die "没有生成 MEMORY.md"
"$MEM" ls | grep -q "发版审批人" || die "索引里没有新条目"
file=$("$MEM" ls --manifest --json | python3 -c 'import json,sys;d=json.load(sys.stdin);print(d["project"]["entries"][0]["file"])')
etag=$("$MEM" cat "$file" --json | python3 -c 'import json,sys;print(json.load(sys.stdin)[0]["etag"])')
"$MEM" cat "$file" | grep -q "小周" || die "cat 读不到正文"
"$MEM" find 审批人 | grep -q "$file" || die "find 没有命中"
printf '  索引 / cat / find 通过（file=%s etag=%s）\n' "$file" "$etag"

say "etag 冲突拒绝"
if "$MEM" write --type project --name "发版审批人" --desc "改一下" "新的正文" --file "$file" > /dev/null 2>&1; then
  die "无 etag 的覆盖被允许了"
fi
if "$MEM" write --type project --name "发版审批人" --desc "改一下" "新的正文" --file "$file" --etag deadbeefdead > /dev/null 2>&1; then
  die "错误 etag 的覆盖被允许了"
fi
"$MEM" write --type project --name "发版审批人" --desc "涉及生产发布时触发" "改为走 CI 自动审批。" --file "$file" --etag "$etag" > /dev/null || die "正确 etag 的更新失败"
"$MEM" cat "$file" | grep -q "CI 自动审批" || die "更新没生效"
printf '  无 etag 与错 etag 均被拒，正确 etag 通过\n'

say "密钥拦截与删除"
if "$MEM" write --type reference --name "测试凭证" --desc "不该落盘" "token: ghp_0123456789abcdefghijklmnopqrstuvwx" > /dev/null 2>&1; then
  die "GitHub token 没有被拦截"
fi
if "$MEM" rm --scope project "$file" > /dev/null 2>&1; then
  die "没有 etag 的删除被允许了"
fi
etag=$("$MEM" cat "$file" --json | python3 -c 'import json,sys;print(json.load(sys.stdin)[0]["etag"])')
"$MEM" rm --scope project --etag "$etag" "$file" > /dev/null || die "正确 etag 的删除失败"
"$MEM" ls | grep -q "发版审批人" && die "删除后索引里还有条目"
printf '  密钥被拦、删除需要 etag\n'

say "安装脚本往返"
cp "$HERE/rules/AGENTS.md.block" "$WORK/block.md"
printf '# 主档\n\n## 第一节\n内容\n' > "$WORK/AGENTS.md"
cp "$WORK/AGENTS.md" "$WORK/AGENTS.orig.md"
awk '/^  python3 - /{f=1;next} /^PY$/{f=0} f' "$HERE/install.sh" > "$WORK/patch.py"
python3 "$WORK/patch.py" "$WORK/AGENTS.md" "$WORK/block.md" 0 0 > /dev/null
grep -q 'mem:start' "$WORK/AGENTS.md" || die "规则段没插进去"
python3 "$WORK/patch.py" "$WORK/AGENTS.md" "$WORK/block.md" 1 0 > /dev/null
cmp -s "$WORK/AGENTS.md" "$WORK/AGENTS.orig.md" || die "卸载后没有逐字节还原"
printf '  插入 / 幂等 / 卸载逐字节还原 通过\n'

printf '\n全部通过\n'
