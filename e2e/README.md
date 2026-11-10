# Sentia Web 端到端测试（Playwright）

## 覆盖范围

- `tests/auth.spec.ts` — 登录页加载、错误密码提示、登录跳转、退出
- `tests/permission.spec.ts` — 未登录重定向、未登录 API 401、RBAC 越权拒绝
- `tests/pages.spec.ts` — 全部页面 URL 加载、关键元素、无 console error（含 1 个 `test.fail()` 标记的已知服务端缺陷）
- `tests/navigation.spec.ts` — 侧边栏逐项导航 URL/内容/激活态
- `tests/interactions-pm.spec.ts` — 项目/功能/功能详情/Workflow/周期（产品角色）
- `tests/interactions-admin.spec.ts` — 代码库/API/数据库/缓存/用例/模板（管理员）
- `tests/interactions-misc.spec.ts` — 发布/探测/组织/设置/Chatbot/仪表盘
- `tests/screenshots.spec.ts` — 全页面截图到 `screenshots/`

## 运行前提

1. 构建前端（vite 输出到 `internal/webui/dist`，经 go:embed 嵌入二进制）：

   ```bash
   cd web && npm run build
   ```

2. 构建并灌入演示数据（数据目录建议用临时目录）：

   ```bash
   cd .. && CGO_ENABLED=0 go build -o bin/sentia ./cmd/sentia
   ./bin/sentia demo --data /tmp/sentia-e2e-data
   ```

3. 启动被测服务（测试期间保持运行，跑完务必 kill）：

   ```bash
   ./bin/sentia serve --data /tmp/sentia-e2e-data   # 监听 :8321
   ```

4. 运行测试：

   ```bash
   cd e2e && npx playwright test          # 全量（单 worker）
   ```

## 说明

- `baseURL` 为 `http://localhost:8321`，`workers: 1`。
- 数据库用例依赖 `tmp-e2e/test.db`（SQLite 探针库，已被 .gitignore）。
- LLM 未配置时 Chat/Workflow 走规则降级，相关用例已做降级容忍。
- 已知缺陷（`test.fail()` 标记）：直接以文档请求访问 `/apis` 会被服务端认证中间件按 `/api` 前缀匹配拦截，返回 401 JSON 而非 SPA 页面。
