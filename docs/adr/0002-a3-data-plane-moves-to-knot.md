# ADR 0002：A3 数据面全部切换到 Knot，删除自研 A3 后端

- 状态：已接受
- 日期：2026-11-10
- 关联：ADR 0001、A3（API 接口管理）、dashboard / 图谱（G1）/ workflow（B3）/ demo seed

## 背景

ADR 0001 以并存方式引入 Knot 后，A3 存在两套数据面：自研 `/api/apis*`（表 `apis`）与
Knot `/api/knot/*`（`knot_` 前缀表）。双轨导致：接口物料分裂在两张表、OpenAPI 导入导出
两份实现（`internal/server/openapi.go`）、dashboard/图谱/workflow 仍读旧表。Knot 引擎已
覆盖登记之外的全部诉求（分组编排、Postman/OpenAPI/Knot JSON 导入、HTML/OpenAPI/Postman
导出、MCP 工具），自研面没有继续存在的理由。

## 决策

1. **删除自研 A3 后端**：路由 `/api/apis*` 与 `/api/repos/:id/openapi`、六个 handler、
   `internal/server/openapi.go`（ParseOpenAPI/BuildOpenAPI）、`model.APIEndpoint`、
   store 的 CreateAPI/UpdateAPI/DeleteAPI/ListAPIs/SearchAPIs、AutoMigrate 中的
   `&model.APIEndpoint{}`。导入导出统一走 Knot：`POST /api/knot/import`（自动识别
   Knot JSON/Postman v2.x/OpenAPI 3.x）与 `POST /api/knot/export`。
2. **旧数据一次性迁移**（`knotapi.MigrateLegacyAPIs`，`server.New` 启动时执行，幂等）：
   - 跳过条件：旧表 `apis` 不存在或为空；`knot_apis` 已有数据（避免与 Knot 侧混写）。
     失败整体回滚、仅告警不阻断启动，下次启动重试。
   - 映射：repo → 同名 Group（get-or-create，repo 名缺失用 `repo-<id>` 占位）；
     `http/rpc → HTTP/RPC`；`path → endpoint`；旧层级 `group_path` 并入 Note 首行
     `分组: 支付/回调`；`doc_markdown` 为 Note 正文；`example` 并入尾部「示例:」段；
     Request/Response JSON Schema 递归转参数树（root 名 `body`，integer/number→number，
     object→properties，array→items.properties；解析失败整段原文存根节点 description，
     不丢数据），ParamType 分别 request/response。
   - **旧表 `apis` 不 drop**：保留为惰性遗留表（AutoMigrate 已移除，新库不再创建），
     确认迁移无误后由人工清理（后续事项）。
3. **调用方适配**：dashboard `api_count` 与 repo 列表 `api_count` 改统计 `knot_apis`；
   图谱 PROVIDES/REFERENCES 边按「分组名 = repo 名」关联；workflow B3 探索按 repo 名取
   同名分组接口；demo seed 复用统一映射直接写 Knot 表（向量索引用 knot id）。
4. **兜底行为**：表前缀在 `internal/knotapi` 包初始化即设为 `knot_`（进程级全局，早于
   任何查询）；SPA 的 `GET /*` 兜底对 `/api/*` 返回 404，已删路由不再误回 HTML。

## 备选方案

- **保留旧路由做兼容代理**：前端平滑，但两套语义长期共存、每处都要双向翻译，且旧表
  已停止演进，代理层会永久固化。否决——前端与 e2e 同步改造一次性收敛。
- **迁移后 drop 旧表**：省一张惰性表，但迁移刚上线即毁掉唯一回滚手段。否决——保留
  原样，确认稳定后人工清理。

## 后果

- 正面：A3 单一数据面；OpenAPI 导入/导出/分组编排一份实现；dashboard/图谱/workflow/
  chatbot RAG 索引全部指向 knot 表。
- 负面/风险：
  - `GET /api/apis` 等旧路径 404：前端 `/apis` 页与 e2e（`interactions-admin.spec.ts`
    等引用 `/api/apis`）需另行切到 `/api/knot/*`（前端任务，不在本 ADR 范围）；
  - repo 与 Knot 分组仅靠「同名」弱关联：repo 改名后 api_count/图谱关联会脱钩，
    需同步改分组名（后续可加联动）；
  - 旧表 `apis` 遗留：迁移确认后人工 drop。
- 后续：旧表清理、Knot 写侧 RBAC（ADR 0001 遗留）、repo 改名联动分组名。
