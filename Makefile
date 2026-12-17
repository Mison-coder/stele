# stele 工程入口。本地与 CI 跑同一条命令，避免「本地过了 CI 挂」。
#
#   make            构建（带版本元数据）
#   make check      全部质量门禁：格式 / vet / 单测 / 竞态 / 覆盖率 / lint
#   make ci         CI 用的那条（比 check 多跑验收与容器检查）
#
SHELL := /bin/sh
GO ?= go
BIN := stele
PKG := ./cmd/stele
VERSION_PKG := stele/internal/version

# 构建缓存默认放临时目录：外置盘上的 Go 缓存常常没有写权限。
GOCACHE ?= $(or $(TMPDIR),/tmp)/stele-gocache
export GOCACHE

VERSION := $(shell sed -n 's/^var Version = "\([^"]*\)".*/\1/p' internal/version/version.go)
COMMIT := $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
DATE := $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS := -s -w \
	-X $(VERSION_PKG).Version=$(VERSION) \
	-X $(VERSION_PKG).Commit=$(COMMIT) \
	-X $(VERSION_PKG).Date=$(DATE)
GOFLAGS := -trimpath

.DEFAULT_GOAL := build
.PHONY: all check ci build install test race cover lint fmt fmt-check vet fuzz bench verify acceptance docker release-check clean help

## all: 质量门禁全集（不含验收与容器检查）
all: fmt-check vet test race cover lint build

## ci: CI 跑的那条
ci: check verify acceptance docker

## version: 打印当前版本号（CI 与发版脚本用）
version:
	@echo $(VERSION)

## build: 构建带版本元数据的二进制
build:
	$(GO) build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o $(BIN) $(PKG)

## install: 把当前构建装到 ~/.local/bin（不碰任何 Agent 配置）
install: build
	install -m 0755 $(BIN) $(HOME)/.local/bin/stele
	@echo "已安装 $(HOME)/.local/bin/stele"

## test: 单元测试
test:
	$(GO) test ./...

## race: 竞态检测（比普通测试慢）
race:
	$(GO) test -race ./...

## cover: 覆盖率
cover:
	$(GO) test -coverprofile=coverage.out ./...
	$(GO) tool cover -func=coverage.out | tail -1

## lint: golangci-lint（缺了就跳过并提示）
lint:
	@if command -v golangci-lint >/dev/null 2>&1; then \
		GOLANGCI_LINT_CACHE="$${GOLANGCI_LINT_CACHE:-$$(pwd)/.golangci-cache}" golangci-lint run ./... ; \
	else \
		echo "跳过：没装 golangci-lint（brew install golangci-lint）"; \
	fi

## fmt: 格式化
fmt:
	gofmt -w .

## fmt-check: 格式检查（CI 用）
fmt-check:
	@out=$$(gofmt -l .); \
	if [ -n "$$out" ]; then echo "以下文件格式不对："; echo "$$out"; exit 1; fi

## vet: go vet
vet:
	$(GO) vet ./...

## fuzz: 模糊测试（用种子语料跑，不做长时间 fuzzing）
fuzz:
	$(GO) test -run Fuzz -fuzztime 30s ./internal/store ./internal/guard ./internal/cli

## bench: 基准测试
bench:
	$(GO) test -run '^$$' -bench . -benchmem ./internal/cli ./internal/search

## verify: 仓库自带的八步验收
verify:
	./verify.sh

## acceptance: 隔离安装验收（不触碰真实家目录）
acceptance:
	./tests/acceptance.sh

## docker: Linux 容器里的验收（含大小写碰撞等 Linux 专项）
docker:
	./tests/docker/run.sh

## release-check: 发版前检查：tag、版本号、CHANGELOG 是否一致
release-check:
	@echo "版本: $(VERSION)  commit: $(COMMIT)"
	@grep -q "^## \[$(VERSION)\]" CHANGELOG.md || { echo "CHANGELOG 里没有 [$(VERSION)] 段"; exit 1; }
	@grep -q "Version = \"$(VERSION)\"" internal/version/version.go || { echo "internal/version/version.go 的版本号与 Makefile 不一致"; exit 1; }
	@if [ -n "$(VERSION_TAG)" ]; then \
		[ "$(VERSION_TAG)" = "v$(VERSION)" ] || { echo "tag $(VERSION_TAG) 与代码版本 v$(VERSION) 不一致"; exit 1; }; \
	fi
	@echo "发版检查通过"

## clean: 清理构建产物
clean:
	rm -f $(BIN) coverage.out

## help: 列出所有目标
help:
	@grep -E '^## ' $(MAKEFILE_LIST) | sed 's/^## /  /'
