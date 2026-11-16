# Platform Hardening Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 修复默认目录切换导致的「无法启动」(自动收编 ./data);接入 slog 日志生态(~/.sentia/logs);API 路线改名 /design/{cache,db,enum};清偿 scale-readiness P1 遗留。

**Architecture:** 启动收编复用 storagemigrate 搬移;logx 包裹 slog+自轮转双写;改名=后端双挂+前端切换;useServerPage 收敛三页编排。

**Tech Stack:** Go stdlib log/slog(零新依赖);Vue3+daisyUI;vitest+Playwright。

**Spec:** docs/specs/2026-11-16-platform-hardening-spec.md(执行者必读)

## Global Constraints

- 红绿测试:每任务先 RED(verbatim 证据)后 GREEN。
- 注释英文;新文案双语词典 parity;e2e aria/role;lint-error-codes 4/4;`npx vitest` 在 web/ 下跑。
- Go 测试 OpenPlain;`go test ./... && go vet ./... && GOOS=windows go build ./... && make build-windows` 全绿。
- 迁移 log.Printf→slog 时**不改行为语义**(同信息同级别),只换载体。

## Review Focus

1. 启动收编误触发(`--data` 显式/e2e 目录/CWD 有 ./data 但用户本意新起)——条件三重校验+日志明示 — T1 测试。
2. slog 级别错标把 Error 埋成 Info(排障盲区)——迁移表审查 — T2。
3. 双挂期新旧路径行为漂移(一改一漏)——旧路径 e2e 冒烟钉死 — T3。
4. useServerPage 抽取后三页 clamp/reset 回归(上批 T4 修过的末页 clamp)——三页 spec 断言原样保留 — T4。
5. 组批量写与逐仓 PUT 语义等价(audit 行粒度)——ordered-log 测试 — T5。

---

### Task 1: 启动自动收编 ./data → ~/.sentia

**Files:** `cmd/sentia/main.go`(serve 入口判定)、`internal/server/storagemigrate.go`(抽取 `MoveTree(src,dst,progress)` 可复用)、`internal/logx`(占位,见 T2;本任务用现有 log)
**Interfaces:** Produces: `maybeAdoptLegacyDataDir(resolved string) error`(三重条件:resolved==DefaultDataDir() && !exists(resolved/sentia.db) && exists(./data/sentia.db));搬移=D7 语义(rename 快路径/跨卷 copy+校验+删);失败=返回错误→main Fatal(不落空实例);成功日志一行。

- [ ] RED:`TestMaybeAdoptLegacyDataDir`(三条件各自反例不搬;正例搬完旧目录只剩空壳;失败注入=错误返回)。
- [ ] GREEN 实现+接线 serve/demo 入口。
- [ ] `go test ./internal/server/ ./cmd/...`。
- [ ] Commit `feat(server): auto-adopt legacy ./data into default data dir on first boot`。

### Task 2: logx = slog 生态接入

**Files:** Create `internal/logx/logx.go`(+`rotate.go`+`logx_test.go`);Modify `cmd/sentia/main.go`(Setup 调用)、internal/ 全部 `log.Printf` 调用点(迁移表进报告)、`internal/server/storagemigrate.go`(logs/ 入迁移子树清单)
**Interfaces:** `logx.Setup(root string, opts...)`(root=storageRoot 解析结果,入口一次);`logx.L()` 返回 *slog.Logger;轮转:按天+20MB,保留 14 文件;双写 stderr(TEXT);SENTIA_LOG_LEVEL=debug 开 Debug;零新依赖。

- [ ] RED:logx 单测(轮转触发/保留数/级别/env 开关/双写内容)。
- [ ] GREEN:实现+全仓迁移(grep `log.Printf|log.Println` internal/ cmd/ 非测试清零;迁移表 file:line→级别)。
- [ ] logs/ 随 storageRoot 迁移(并入 D7 清单)。
- [ ] Gates 全套+`make lint-error-codes`。
- [ ] Commit `feat(logx): slog-based logging with rotation under <dataDir>/logs; migrate call sites`。

### Task 3: API 改名 /design/{cache,db,enum}(双挂)

**Files:** `internal/server/server.go`(路由注册双挂:新旧→同 handler)、`web/src/`(apiBase 全切)、e2e、词典(labels 不变,仅 URL)
**Interfaces:** 新 `/api/design/cache|db|enum*` 与旧 `/api/redis-keys|database-designs|enum-designs*` 等价双挂(一个版本窗口,TODO 常量记移除);错误码/审计/图谱/RBAC 不动;MCP 工具名不动。

- [ ] RED:Go 路由表测试(新旧同参同响应)+ 前端 vitest(新 apiBase 断言)。
- [ ] GREEN:双挂+前端切换+e2e 旧路径冒烟 1 例(任一旧端点 200)。
- [ ] Gates。
- [ ] Commit `feat(api): design-surface routes /design/{cache,db,enum} with legacy dual-mount`。

### Task 4: useServerPage composable 抽取

**Files:** Create `web/src/ui/useServerPage.ts`;Modify Repos/Defects/Features 三页
**Interfaces:** `useServerPage(opts {fetch(page,size,q,filters):Promise<{items,total}>, queryParams:['q','status',...]})` 封装 fetchSeq/末页 clamp/过滤→page=1/URL 双向/setParam 去重;三页消费,行为断言原样(三页既有 spec 只改 mock 装配不改断言意图)。

- [ ] RED:composable 单测(clamp/reset/URL/竞态)。
- [ ] GREEN 抽取+三页接线(净删 ~180 行)。
- [ ] vitest 全绿+build。
- [ ] Commit `refactor(web): useServerPage composable unifies three list pages`。

### Task 5: audit 时间过滤 + 组挂靠批量写 + 窗口 COUNT 修复

**Files:** `internal/server`(audit since/until;PUT /repos/groups-batch)、`internal/store`(audit WHERE;批量组)、`web/src`(Audit 快捷、useGroupAttach 批量)、`internal/server/server.go`(structure_status 窗口遍历去 COUNT)
**Interfaces:** `GET /audit?since=&until=`(RFC3339,先于 keyset);`PUT /api/repos/groups-batch {changes:[{repo_id,group_ids}]}`(单事务,行为=逐仓 PUT 等价,audit 行粒度不变);ListReposPage 增 count=false 遍历变体。

- [ ] RED:三件各 table test(audit 窗口;groups-batch ordered-log 等价;窗口请求 COUNT 次数=1)。
- [ ] GREEN 实现+前端接线(Audit 快捷 chip;i18n)。
- [ ] Gates。
- [ ] Commit `feat(server,web): audit time filter, group attach batch, structure-window count fix`。

### Task 6: 全量回归 + dist

- [ ] `go test ./... && GOOS=windows go build ./... && make build-windows && make lint-error-codes && cd web && npx vitest run && npm run test:e2e && npm run build`。
- [ ] dist 提交 `build(web): refresh dist for platform hardening`。
- [ ] 启动冒烟:删 ~/.sentia 后 `./sentia serve`(自动收编 ./data)日志确认(手工记录进报告)。
