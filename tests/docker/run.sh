#!/bin/sh
# 在 Docker 里跑全部验收。仓库以只读方式挂进容器，测试在容器内的副本里做，
# 不会改宿主仓库、更不会碰宿主家目录。
set -eu

HERE=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)
IMAGE=${STELE_TEST_IMAGE:-stele-test:local}

echo "== 构建测试镜像 =="
docker build -q -t "$IMAGE" -f "$HERE/tests/docker/Dockerfile" "$HERE/tests/docker"

echo "== 在容器里跑验收 =="
docker run --rm \
  -v "$HERE":/src:ro \
  --workdir /work \
  "$IMAGE" sh -c '
    set -e
    cp -R /src /work/repo
    cd /work/repo
    chmod -R u+w .
    ./verify.sh
    ./tests/acceptance.sh
    ./tests/docker/linux-checks.sh
  '
