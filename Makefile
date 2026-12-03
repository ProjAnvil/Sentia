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

.PHONY: help build start stop restart demo serve dev web clean reset test cover cover-web cover-kbcli cover-p0 cover-logx deps lint-error-codes build-windows release example example-serve integration-test integration-serve

help: ## 显示全部命令
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  make %-12s %s\n", $$1, $$2}'

build: web ## 构建前端 + 零 CGO 单二进制
	CGO_ENABLED=0 go build -o $(BINARY) ./cmd/sentia
	@echo "built: $(BINARY)"

# Cross-platform gate (scale-readiness D8, user ruling 2026-11-16): the whole
# repo must COMPILE for Windows. The scvrun unix syscalls and the in-process
# engine embed are build-tagged away there (scvrun_windows.go /
# scvembed/engine_windows.go degrade paths), and this gate keeps any new
# unix-only call from creeping in unchecked. Compile-only: no Windows
# binary is produced here.
build-windows: ## 门禁：GOOS=windows 全仓交叉编译（Windows 构建不破）
	CGO_ENABLED=0 GOOS=windows go build ./...

# Release matrix (PRD-multiformat batch T10): one embedded-web single binary per
# platform, version injected via -X main.version. CGO stays off everywhere — the
# sqlite/vec runtime is pure-Go/WASM, so every target below is a drop-in binary:
# data home is --data / SENTIA_DATA (any absolute path), defaulting to
# $HOME/.sentia (Linux/macOS) or %USERPROFILE%\.sentia (Windows).
VERSION  ?= dev
RELEASE  := dist-release
LDFLAGS  := -X main.version=$(VERSION)
PLATFORMS := darwin/amd64 darwin/arm64 linux/amd64 linux/arm64 windows/amd64

release: web ## 发布产物：六平台单二进制（$(VERSION)；含 sha256 清单）
	@mkdir -p $(RELEASE)
	@for p in $(PLATFORMS); do \
		os=$${p%/*}; arch=$${p#*/}; \
		out=$(RELEASE)/sentia-$(VERSION)-$$os-$$arch; \
		[ $$os = windows ] && out=$$out.exe; \
		echo "building $$out"; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -trimpath -ldflags "$(LDFLAGS)" -o $$out ./cmd/sentia || exit 1; \
	done
	@cd $(RELEASE) && shasum -a 256 sentia-$(VERSION)-* > SHA256SUMS && cd ..
	@echo "release artifacts in $(RELEASE)/ (version $(VERSION)): run any with --data <abs dir>"

.PHONY: release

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

# LANG (demo seed language): the makefile default must beat the inherited locale
# environment ($LANG=en_US.UTF-8 etc. leaks into every make invocation and used to
# surface as an invalid --lang). Command-line LANG=zhcn still wins over this default.
LANG := en

demo: build ## 生成 Jiade 演示数据并前台启动（演示账号 pm@jiade.demo / demo123；LANG=zhcn 全中文，默认英文）
	$(BINARY) demo --lang $(LANG) --data $(DATA_DIR)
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

test: ## 编译检查全部包 + 前端 typecheck + 错误码门禁
	go build ./...
	go vet ./...
	cd web && npm run typecheck
	@$(MAKE) --no-print-directory lint-error-codes

cover: ## 语句覆盖率基线：写 coverage.out（已 gitignore），输出各包百分比+总计
	go test -count=1 -coverprofile=coverage.out ./...
	@echo "---- statement coverage by package ----"
	@awk 'NR>1 { split($$1, loc, ":"); n=split(loc[1], seg, "/"); pkg=seg[1]; for (i=2;i<n;i++) pkg=pkg "/" seg[i]; tot[pkg]+=$$2; if ($$3>0) cov[pkg]+=$$2 } END { for (p in tot) printf "%-42s %6.1f%%\n", p, 100*cov[p]/tot[p] }' coverage.out | sort
	@awk 'NR>1 { t+=$$2; if ($$3>0) c+=$$2 } END { printf "%-42s %6.1f%%\n", "TOTAL", 100*c/t }' coverage.out

cover-web: ## 前端单测覆盖率：vitest --coverage（@vitest/coverage-v8）
	cd web && npm run test:unit:coverage

# KB integration coverage gate (S5/kbcli engine): the packages this branch
# directly touches. -count=1 is required so every test binary rewrites the
# shared profile instead of replaying a cached result. The threshold is a
# deliberate floor, not a target: pre-existing low-coverage cmd/sentia (25%)
# and internal/sense (43%) are part of the changed set, so a high global number
# would be unrealistic. 50% leaves headroom above the measured ~56% baseline
# while still catching a large coverage regression.
COVER_KBCLI_PKGS := ./internal/kb ./internal/kbengine ./internal/agenttools ./internal/store ./internal/server ./internal/chatbot ./internal/sense ./cmd/sentia
COVER_KBCLI_MIN := 50

cover-kbcli: ## KB integration coverage gate: changed packages + 50% total floor
	go test -count=1 -coverprofile=coverage-kbcli.out $(COVER_KBCLI_PKGS)
	@echo "---- KB integration statement coverage by package ----"
	@awk 'NR>1 { split($$1, loc, ":"); n=split(loc[1], seg, "/"); pkg=seg[1]; for (i=2;i<n;i++) pkg=pkg "/" seg[i]; tot[pkg]+=$$2; if ($$3>0) cov[pkg]+=$$2 } END { for (p in tot) printf "%-42s %6.1f%%\n", p, 100*cov[p]/tot[p] }' coverage-kbcli.out | sort
	@total=$$(go tool cover -func=coverage-kbcli.out | awk '/^total:/ {gsub("%","",$$3); print $$3}'); \
	echo "TOTAL: $$total%"; \
	awk -v total="$$total" -v min="$(COVER_KBCLI_MIN)" 'BEGIN { if (total+0 < min+0) { printf "FAIL: KB integration coverage %.1f%% < %.1f%%\n", total, min; exit 1 } printf "PASS: KB integration coverage %.1f%% >= %.1f%%\n", total, min }'

# design-auto-perception P0 gate (plan Task 16): aggregate statement coverage of the
# touched backend packages (perception / gitutil / server — server subsumes the
# storagemigrate + modeldownload work landed inside internal/server), measured across
# every internal test package via -coverpkg. Run with -count=1: cached runs do not
# rewrite the cross-package profile (same reason the plain `cover` target uses it).
#
# One -coverprofile over ./internal/... already accumulates every test package's run,
# but as a raw concatenation: each test binary re-emits the FULL coverpkg block set,
# so identical blocks appear once per binary. The profile is deduped in place (per
# block, max hit count wins) before any arithmetic; `go tool cover -func` on the
# merged profile prints the single aggregate figure, the awk loop adds the per-package
# breakdown from the same merged profile (extras — the gate figure is the aggregate).
COVERPKG := ./internal/perception,./internal/gitutil,./internal/server
# Enforced floor for the P0 aggregate. The measured baseline is ~55%; 50 is a
# deliberate floor (not a target) that leaves headroom for timing-dependent
# coverage while still failing on a large regression. It does not change the
# separate COVER_KBCLI_MIN gate.
COVER_P0_MIN := 50

.PHONY: cover-p0
cover-p0: ## P0 门禁：perception/gitutil/server 聚合语句覆盖率（-coverpkg 跨测试包合并；>= $(COVER_P0_MIN)%）
	go test -count=1 ./internal/... -coverpkg=$(COVERPKG) -coverprofile=coverage-p0.out
	@head -1 coverage-p0.out > coverage-p0.tmp && \
	tail -n +2 coverage-p0.out | sort -k1,1 -k3,3nr | awk '!seen[$$1]++' >> coverage-p0.tmp && \
	mv coverage-p0.tmp coverage-p0.out
	@echo "---- P0 aggregate statement coverage ($(COVERPKG)) ----"
	@go tool cover -func=coverage-p0.out | tail -1
	@echo "---- per-package breakdown (same merged profile) ----"
	@awk 'NR>1 { split($$1, loc, ":"); n=split(loc[1], seg, "/"); pkg=seg[1]; for (i=2;i<n;i++) pkg=pkg "/" seg[i]; tot[pkg]+=$$2; if ($$3>0) cov[pkg]+=$$2 } END { for (p in tot) printf "%-42s %6.1f%%\n", p, 100*cov[p]/tot[p] }' coverage-p0.out | sort
	@total=$$(go tool cover -func=coverage-p0.out | awk '/^total:/ {gsub("%","",$$3); print $$3}'); \
	echo "P0 aggregate: $$total% (floor $(COVER_P0_MIN)%)"; \
	awk -v total="$$total" -v min="$(COVER_P0_MIN)" 'BEGIN { if (total+0 < min+0) { printf "FAIL: P0 aggregate coverage %.1f%% < %.1f%%\n", total, min; exit 1 } printf "PASS: P0 aggregate coverage %.1f%% >= %.1f%%\n", total, min }'

# Focused gate for the process-wide logging package. logx is not part of the
# -coverpkg set used by cover-p0, so without this target its coverage is only
# reported (never enforced). The floor is set below the measured baseline so
# small timing-dependent fluctuations do not flap the gate.
COVER_LOGX_MIN := 90

cover-logx: ## logx 门禁：internal/logx 语句覆盖率（>= $(COVER_LOGX_MIN)%）
	go test -count=1 -coverprofile=coverage-logx.out ./internal/logx
	@echo "---- logx statement coverage ----"
	@go tool cover -func=coverage-logx.out | tail -1
	@total=$$(go tool cover -func=coverage-logx.out | awk '/^total:/ {gsub("%","",$$3); print $$3}'); \
	echo "logx: $$total% (floor $(COVER_LOGX_MIN)%)"; \
	awk -v total="$$total" -v min="$(COVER_LOGX_MIN)" 'BEGIN { if (total+0 < min+0) { printf "FAIL: logx coverage %.1f%% < %.1f%%\n", total, min; exit 1 } printf "PASS: logx coverage %.1f%% >= %.1f%%\n", total, min }'

# ---- 错误码门禁（docs/specs/2026-11-12-error-code-system-spec.md §8/§9） ----
# 四项检查全部要求零命中，任一命中即非零退出。余量（有意保留、非零白名单）：
#  [3] *_test.go 中 err.Error() 仅允许：11 处英文子串断言（agent_shard/agent/
#      plugins/executor_test——错误源无逐项域码，先留英文断言，见 spec §6.3/§11）、
#      worktree_test.go:233 token 泄漏安全检查、executor/perception_test 各 1 处注释提及。
#  [4] 注释扫描匹配 [\p{Han}\x{3000}-\x{303F}\x{FF00}-\x{FFEF}]（表意文字+全角
#      标点；曾以表意区间 [\x{4E00}-\x{9FFF}] 放行 ~12 行仅含全角标点的注释，
#      终审顺修收敛后已收紧回本匹配，见 spec §11.4）。字符串字面量先剥离再判
#      注释，故 templates_sdd.go 模板体、chatbot intent 清单、CLI banner 等
#      中文串天然豁免；internal/demo 业务样例数据整体排除。
lint-error-codes: ## 错误码门禁：裸出口/中文错误串/中文断言/中文注释 四查零容忍
	@fail=0; \
	echo "[1/4] exit-raw fiber.Map{\"error\"} sites in internal/ (expect 0; internal/errcode Respond itself exempt)"; \
	hits=$$(grep -rn 'fiber.Map{"error"' internal/ --include='*.go' | grep -v '^internal/errcode/'); \
	if [ -n "$$hits" ]; then printf '%s\n' "$$hits"; echo "FAIL [1/4]"; fail=1; else echo "PASS [1/4]"; fi; \
	echo "[2/4] Chinese error sources in internal/ non-test (expect 0; internal/demo exempt)"; \
	hits=$$(grep -rn 'fmt\.Errorf\|errors\.New' internal/ --include='*.go' | grep -v _test | grep -v internal/demo | perl -CSD -ne 'print if /\p{Han}/'); \
	if [ -n "$$hits" ]; then printf '%s\n' "$$hits"; echo "FAIL [2/4]"; fail=1; else echo "PASS [2/4]"; fi; \
	echo "[3/4] Chinese text in err.Error() test lines (expect 0; 11 EN-substring stays + 1 leak-check + 2 comment mentions)"; \
	hits=$$(grep -rn 'err\.Error()' internal/ --include='*_test.go' | perl -CSD -ne 'print if /[\x{4E00}-\x{9FFF}]/'); \
	if [ -n "$$hits" ]; then printf '%s\n' "$$hits"; echo "FAIL [3/4]"; fail=1; else echo "PASS [3/4]"; fi; \
	echo "[4/4] Han ideographs / full-width punctuation in comments, Go non-test + web/src (expect 0)"; \
	hits=$$(find internal cmd -name '*.go' ! -name '*_test.go' ! -path 'internal/demo/*' -print | perl -CSD -ne 'chomp; open my $$fh, "<", $$_ or next; my $$src = do { local $$/; <$$fh> }; $$src =~ s/`[^`]*`/ /gs; $$src =~ s/"(?:\\.|[^"\\])*"/ /g; $$src =~ s/\x27(?:\\.|[^\x27\\\n])\x27/ /g; print "$$_\n" if $$src =~ /[\p{Han}\x{3000}-\x{303F}\x{FF00}-\x{FFEF}]/;'); \
	if [ -n "$$hits" ]; then printf '%s\n' "$$hits"; echo "FAIL [4a Go]"; fail=1; else echo "PASS [4a Go]"; fi; \
	hits=$$(find web/src \( -name '*.vue' -o -name '*.ts' -o -name '*.css' \) -print | perl -CSD -ne 'chomp; open my $$fh, "<", $$_ or next; my $$c = do { local $$/; <$$fh> }; $$c =~ s/`[^`]*`/ /gs; $$c =~ s/"(?:\\.|[^"\\])*"/ /g; $$c =~ s/\x27(?:\\.|[^\x27\\\n])*\x27/ /g; my $$cm = ""; $$cm .= $$1 while $$c =~ /<!--(.*?)-->/gs; $$cm .= $$1 while $$c =~ m{/\*(.*?)\*/}gs; $$cm .= $$1 while $$c =~ m{((?<!:)//[^\n]*)}gs; print "$$_\n" if $$cm =~ /[\p{Han}\x{3000}-\x{303F}\x{FF00}-\x{FFEF}]/;'); \
	if [ -n "$$hits" ]; then printf '%s\n' "$$hits"; echo "FAIL [4b web]"; fail=1; else echo "PASS [4b web]"; fi; \
	if [ $$fail -ne 0 ]; then echo "lint-error-codes: FAIL"; exit 1; else echo "lint-error-codes: PASS (4/4)"; fi

deps: ## 下载 Go 与前端依赖
	go mod tidy
	cd web && npm install

# Examples (convention: repo-root examples/, one subdir per scenario — see
# docker/awesome-compose & golang-standards/project-layout). A template is a
# seedable demo world; `make example TEMPLATE=banking` materializes it under
# .examples/<template>/ (gitignored). Unknown templates list what exists.
TEMPLATE ?= banking
EXAMPLE_HOME := .examples/$(TEMPLATE)

example: build ## 灌一个演示场景到 .examples/$(TEMPLATE)（TEMPLATE=banking；LANG=zhcn 全中文，默认英文；先清后灌，只灌数据不启动）
	@if [ ! -d examples/$(TEMPLATE) ]; then \
		echo "unknown template '$(TEMPLATE)' - available: $$(ls -d examples/*/ | xargs -n1 basename | tr '\n' ' ')"; exit 1; fi
	rm -rf $(EXAMPLE_HOME)
	$(BINARY) demo --lang $(LANG) --data $(EXAMPLE_HOME)
	@touch $(EXAMPLE_HOME)/.seeded
	@echo "seeded: $(EXAMPLE_HOME) - start it: make example-serve TEMPLATE=$(TEMPLATE)"

example-serve: build ## 启动场景（:8322）。每次清空重灌（2026-11-19 裁决：示例世界不保留，永远从最新 demo seed 重建）
	@if lsof -ti :8322 >/dev/null 2>&1; then \
		echo "port 8322 busy — a serve is still running on this example (wiping under it corrupts its DB). Stop it first:"; \
		echo "  lsof -ti :8322 | xargs kill"; exit 1; fi
	@echo "reseeding '$(TEMPLATE)' from scratch (any stale world is wiped)"
	$(MAKE) --no-print-directory example TEMPLATE=$(TEMPLATE)
	$(BINARY) serve --addr :8322 --data $(EXAMPLE_HOME)

# Integration suite (release pre-flight): fixture world at .it-home (gitignored),
# full-domain ordered run incl. the whole B1..B8 workflow. FRESH=1 wipes first.
integration-test: build ## 集成测试：30 用例全量（FRESH=1 清空 .it-home 重灌）
	cd tests/integration && uv run run_fixture_tests.py $(if $(FRESH),--fresh)

integration-serve: ## 用 .it-home 起验证实例（:8322，测试灌好的世界）
	$(BINARY) serve --addr :8322 --data .it-home/data
