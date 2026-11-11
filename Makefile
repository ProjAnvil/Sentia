# Sentia — 常用命令
# 用法：make            （等同于 make help）
#       make start     构建并后台启动（PID 记录在 $(PID_FILE)，日志 $(LOG_FILE)）
#       make stop      停止后台进程
#       make restart   重启（stop + start）
#       make demo      生成 Jiade 演示数据并前台启动
#       make serve     前台直接启动（不重新构建）

BINARY   := bin/sentia
DATA_DIR ?= ./data
ADDR     ?= :8321
PID_FILE := .sentia.pid
LOG_FILE := $(DATA_DIR)/serve.log

.PHONY: help build start stop restart demo serve dev web clean reset test deps

help: ## 显示全部命令
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  make %-12s %s\n", $$1, $$2}'

build: web ## 构建前端 + 零 CGO 单二进制
	CGO_ENABLED=0 go build -o $(BINARY) ./cmd/sentia
	@echo "built: $(BINARY)"

start: build ## 构建并后台启动（数据目录 $(DATA_DIR)，端口 $(ADDR)，日志 $(LOG_FILE)）
	@mkdir -p $(DATA_DIR)
	@if [ -f $(PID_FILE) ] && kill -0 $$(cat $(PID_FILE)) 2>/dev/null; then \
		echo "already running: pid $$(cat $(PID_FILE)) addr $(ADDR)"; exit 0; fi
	@nohup $(BINARY) serve --addr $(ADDR) --data $(DATA_DIR) >> $(LOG_FILE) 2>&1 & \
		echo $$! > $(PID_FILE); sleep 0.5; \
		if kill -0 $$(cat $(PID_FILE)) 2>/dev/null; then \
			echo "started: pid $$(cat $(PID_FILE)) addr $(ADDR) log $(LOG_FILE)"; \
		else \
			echo "start failed, see $(LOG_FILE)"; rm -f $(PID_FILE); exit 1; \
		fi

stop: ## 停止后台进程（按 $(PID_FILE)，未运行则提示）
	@if [ -f $(PID_FILE) ] && kill -0 $$(cat $(PID_FILE)) 2>/dev/null; then \
		pid=$$(cat $(PID_FILE)); kill $$pid; \
		until ! kill -0 $$pid 2>/dev/null; do sleep 0.1; done; \
		echo "stopped: pid $$pid"; \
	else \
		echo "not running"; \
	fi
	@rm -f $(PID_FILE)

restart: stop start ## 重启（stop + start）

demo: build ## 生成 Jiade 演示数据并前台启动（演示账号 pm@jiade.demo / demo123）
	$(BINARY) demo --data $(DATA_DIR)
	$(BINARY) serve --addr $(ADDR) --data $(DATA_DIR)

serve: ## 前台直接启动（用已有二进制，不重新构建）
	$(BINARY) serve --addr $(ADDR) --data $(DATA_DIR)

dev: ## 前端热更新开发（5173 端口，/api 代理到 $(ADDR)）
	cd web && npm run dev

web: ## 构建前端产物（输出到 internal/webui/dist）
	cd web && npm run build

clean: ## 清理构建产物与数据目录（先停后台进程）
	@$(MAKE) --no-print-directory stop
	rm -rf $(BINARY) $(DATA_DIR)

reset: clean ## 清空数据并重新生成演示数据
	$(MAKE) demo

test: ## 编译检查全部包
	go build ./...
	go vet ./...

deps: ## 下载 Go 与前端依赖
	go mod tidy
	cd web && npm install
