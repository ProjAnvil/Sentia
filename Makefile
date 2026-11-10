# Sentia — 常用命令
# 用法：make            （等同于 make help）
#       make run        构建并启动（含演示数据初始化提示）
#       make demo       生成 Jiade 演示数据并启动
#       make serve      直接启动（不重新构建）

BINARY   := bin/sentia
DATA_DIR ?= ./data
ADDR     ?= :8321

.PHONY: help build run demo serve dev web clean reset test

help: ## 显示全部命令
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  make %-12s %s\n", $$1, $$2}'

build: web ## 构建前端 + 零 CGO 单二进制
	CGO_ENABLED=0 go build -o $(BINARY) ./cmd/sentia
	@echo "built: $(BINARY)"

run: build ## 构建并启动（数据目录 $(DATA_DIR)，端口 $(ADDR)）
	$(BINARY) serve --addr $(ADDR) --data $(DATA_DIR)

demo: build ## 生成 Jiade 演示数据并启动（演示账号 pm@jiade.demo / demo123）
	$(BINARY) demo --data $(DATA_DIR)
	$(BINARY) serve --addr $(ADDR) --data $(DATA_DIR)

serve: ## 直接启动（用已有二进制，不重新构建）
	$(BINARY) serve --addr $(ADDR) --data $(DATA_DIR)

dev: ## 前端热更新开发（5173 端口，/api 代理到 $(ADDR)）
	cd web && npm run dev

web: ## 构建前端产物（输出到 internal/webui/dist）
	cd web && npm run build

clean: ## 清理构建产物与数据目录
	rm -rf $(BINARY) $(DATA_DIR)

reset: clean ## 清空数据并重新生成演示数据
	$(MAKE) demo

test: ## 编译检查全部包
	go build ./...
	go vet ./...

deps: ## 下载 Go 与前端依赖
	go mod tidy
	cd web && npm install
