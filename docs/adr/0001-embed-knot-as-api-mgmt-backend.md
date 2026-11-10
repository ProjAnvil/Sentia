# ADR 0001：嵌入 Knot backend 作为 API 管理后端

- 状态：已接受
- 日期：2026-11-10
- 关联：A3（API 接口管理）、chatbot/workflow（后续直接调引擎 Import/Export）

## 背景

Sentia 的 A3 模块目前是自研的轻量 API 台账（`/api/apis*` 一组 CRUD + OpenAPI 导入导出），仅覆盖登记与文档生成，缺少分组编排、Postman 集合导入、HTML 文档渲染与 MCP 工具暴露等能力。Knot 是 AI 友好的 API 文档中心（MIT，主仓库 ProjAnvil/Knot），其 `backend` 模块（v0.1.0）以可嵌入引擎形式提供全部能力：宿主提供 Fiber v2 app 与 GORM `*gorm.DB`，`New` 建表、`Mount` 注册路由、`Import/Export` 可脱离 HTTP 直调，与 Sentia 现有技术栈（fiber v2 + gorm + 单库 SQLite）完全匹配，并自带 MCP 集成（`/api/knot/mcp-tools`），为 chatbot/workflow 后续消费 API 物料铺路。

## 决策

嵌入 `github.com/ProjAnvil/knot/backend v0.1.0`（连带 `models v1.1.0`）作为 Sentia 的 API 管理后端：

1. **装配**：`internal/knotapi.New(db)` 以固定配置（`APIPrefix: "/api/knot"`、`TablePrefix: "knot_"`）构建引擎；`server.New` 时创建一次，存入 `Server.Knot` 字段供后续 chatbot/workflow 直接调 `Import/Export`（dry-run 预览）。
2. **挂载与认证**：`Handler()` 中在 `/api` group（`authMiddleware` + GET 读侧 RBAC）注册之后调用 `k.Mount(app)`。Fiber v2 中间件按注册顺序前缀匹配，`/api/knot/*` 命中 `/api` 前缀的认证与读侧 RBAC 中间件，无需额外 `app.Use("/api/knot", ...)`（已实测：未登录 401、登录后 200）。
3. **表隔离**：单库 SQLite 下 Knot 表统一 `knot_` 前缀（knot_apis/knot_groups/knot_parameters），不与自有表冲突；前缀由 backend 的 `New` 内部经 `models.SetTablePrefix` 设置（进程级全局），宿主不再自调。
4. **现有 A3 不动**：`/api/apis*` 路由与 `model.APIEndpoint` 保持原样，Knot 以并存方式引入，建模收敛建模（是否迁移/废弃 A3）留待后续 ADR。

## 备选方案

- **独立部署 Knot 服务**：进程与数据隔离最彻底，但引入第二个部署单元与跨服务认证；Sentia 是单二进制交付，违背产品形态，且跨库无法与自有 SQLite 物料同事务。否决。
- **继续自研 A3 handler**：无新依赖、完全可控，但分组编排/多格式导入导出/HTML 渲染/MCP 均需自建，重复造轮子且进度慢。否决。

## 后果

- 正面：一步获得完整 API 文档中心能力（分组、排序、Postman/OpenAPI/Knot JSON 导入、多格式导出、MCP 工具）；引擎实例直调（`k.Import(data, true)` dry-run）为 workflow/chatbot 提供 API 物料能力。
- 负面/风险：
  - Knot backend 为 v0，宿主 API 未稳定：锁 `backend v0.1.0` + `models v1.1.0`，升级需回归 `internal/knotapi` 封装与挂载行为；
  - `models.SetTablePrefix` 是进程级全局：每进程仅一个引擎实例，重复 `New` 会重复迁移（`server.New` 已保证单次）；
  - 认证全部由宿主负责：目前 Knot 写侧路由（POST/PATCH/DELETE）仅过登录校验，无 Sentia 细粒度 RBAC（GET 侧受 `feature:read` 约束）——粒度对齐待后续按需加中间件；
  - 引擎 `Mount` 对同一实例幂等（第二个 app 上是 no-op）：当前 `Handler()` 每进程仅由 `Run()` 调用一次，无实际影响；
  - 引擎建表 DDL 发生在 `New`（`gormbind.AutoMigrate`），宿主 DB 生命周期其余部分不受影响；
  - go.mod 传递依赖少量上移（fasthttp/brotli/compress 等，由 knot backend 的最低版本要求带动，均已通过构建与冒烟）。
- 后续：A3 与 Knot 的建模收敛、Knot 写侧 RBAC、chatbot/workflow 接入引擎直调，各起独立事项。
