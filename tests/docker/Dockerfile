# stele 的 Linux 验收镜像：只要工具链，不含任何宿主状态。
# gcc + musl-dev 是 go test -race（需要 CGO）的编译依赖。
FROM golang:1.26-alpine
RUN apk add --no-cache git python3 bash coreutils gcc musl-dev
ENV CGO_ENABLED=1
WORKDIR /work
