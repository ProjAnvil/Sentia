# 规格：权限体系源头化——菜单 DB 可配置化 + 项目级作用域 + 设置分层

日期：2026-11-11 ｜ 状态：已裁定待实施 ｜ 输入：用户需求 + PM/UIUX/架构/现状四路调研

## 0. 背景与目标

用户需求：① 项目切换器放页面右侧；② 想清楚设置是全局还是项目级；③ 菜单按角色显隐（系统管理员见全部设置；架构师管本项目人员/数据源、看审计、看不到非本项目内容；开发对 PRD/测试用例只读）；④ 菜单可见性与可操作权限放进数据库可配置；⑤「平台集成」改名「大模型设置」。

现状缺口（调研结论）：RBAC 只有全局「组×action」矩阵；`project_members` 存在但零消费；菜单五处硬编码；`project_id` 过滤纯客户端信任（传 0/他人 id 即越权）；设置写入走 `is_admin` 直判；项目创建误挂 `feature:write`。

## 1. 决策记录（DR）

1. **单一权限源**：菜单可见性纯由 `role_matrix`（+项目叠加）推导；`menu_registry` 只存展示元数据（label/group/scope/required_action/sort/enabled），**不含 allowed 字段**——杜绝双权限源漂移。管理员唯一配置入口仍是「组织与权限→角色×动作矩阵」。
2. **全局角色定「能做什么」，项目成员定「在哪做」**：`role_matrix` 全局保留；新增 `project_role_matrix(project_role, action, allowed)`，对接 `project_members.role`，**只放宽不收紧**（全局拒绝 + 项目允许 → 放行；全局允许恒放行）。
3. **系统管理员** = `users.is_admin` ∨ 全局矩阵含 `org:write` 或 `matrix:write` 的角色。
4. **列表范围强制**：非系统管理员请求列表时，`project_id` 与成员项目集求交；`project_id=0` 收敛为「我的项目合集」（保住前端「0=全部」语义，前端零改动）。
5. **详情/写端点强制**：`requireProject(c, action)`——资源经 body/query `project_id` 或资源 ID 反查归属后判定；拒绝复用 `rbac.denied` 审计并附 project_id。
6. **开发只读 PRD/用例**：拆新 action `prd:write`（PRD 上传、需求条目编辑、spec/plan 文档保存）；`testcase:write` 已独立。seed：开发组 `prd:write=false`、`testcase:write=false`。
7. **设置分层**：全局（大模型设置/插件中心/组织与权限/项目管理/审计日志）+ 项目实体页（代码库/数据库/模板/探测，按当前项目过滤）。**单设置分区动态显隐**，不拆双入口。
8. **隐藏 vs 置灰**：`scope=global` 且 `required_action` 不满足 → **隐藏**（系统管理员专属页对架构/开发/产品不可见）；`scope=project` 实体页 → 置灰+tooltip 可进只读（B2 先例）；Chatbot 维持置灰。
9. **命名**：「平台集成」→「大模型设置」（path `/settings/integrations` 不动，保深链）；「人员与权限」→「组织与权限」。
10. **项目创建/成员写**挂 `org:write`（修 feature:write 语义错位）；项目成员管理（本项目内加人）可经项目叠加 `org:write` 放宽给架构师（maintainer）。

## 2. 数据模型与 seed

```
menu_registry(key PK, label, icon, path, group[main|settings], scope[global|project],
              required_action, sort, enabled bool)          -- 展示元数据；权限只问矩阵
project_role_matrix(project_role, action, allowed, PK(project_role,action))
project_members.role 枚举收敛：owner|maintainer|member（存量自由文本按前缀归一，未匹配→member）
```

菜单 seed（关键项）：仪表盘/功能/API 接口/缓存设计/测试用例/迭代/发布记录→`feature:read`(main, project)；执行流水线→`feature:read`；问答→`chat:use`；设置子项：大模型设置/插件中心→`entity:write`(global)，服务与代码库/数据库/模板/探测→`entity:write`(project)，组织与权限→`org:write`(global)，项目管理→`org:write`(global)，审计日志→`audit:read`(global，新 action)。

矩阵 seed 增量：`prd:write`（产品/开发=false、运维/架构=true? 否——PRD 属产品域：产品=true，其余=false）；`audit:read`（admin=true，架构=true，产品/开发/测试/运维=false）；开发组 `testcase:write` 改 false。

项目叠加 seed（demo）：`maintainer → {entity:write, org:write}`、`owner → {entity:write, org:write, matrix:write?否}`；`member → {} `。

demo project_members：产品经理→owner；开发组长→maintainer；架构师→maintainer；测试/运维→member。

## 3. 后端改动

1. `store.AllowedWithProject(u, action, projectID)`：admin→真；全局允许→真；projectID∈成员项目 且 overlay 允许→真。
2. `requireProject(c, action)`：解析 project 上下文（query/body project_id → 资源反查 feature/repo/sprint/pipeline/testcase）；强制点：features 写、PRD/spec/plan、requirements 写、testcase 写、repos/databases/snapshot 写、sprint 写、release 写、pipeline 创建、项目成员写（限本项目）。
3. 列表收敛：handleFeatures/Repos/Sprints/TestCases/Releases/Pipelines——非系统管理员 project_id=0→成员项目集；>0→须 ∈ 成员集否则空列表（不 403，避免探测）。
4. `GET /menus`：随登录态返回 enabled 且 `Allowed(action)` 的项（`action IN` 单查询）；前端缓存于 auth store。
5. 审计列表按项目过滤（缓期，见 §6）。

## 4. 前端改动

1. **Layout**：菜单数组→`GET /menus`（静态数组 fallback）；侧栏仅渲染可见项（scope=global 隐藏语义）；设置子菜单同源。
2. **项目切换器移顶栏右侧**：daisyUI dropdown（当前项目名+chevron，首项「全部项目」，尾项「管理项目 →」），置于 LLM badge/用户区左侧；`?project=` 同步与 store 联动逻辑原样保留。
3. **Settings.vue**：子菜单按 /menus 过滤；全部不可见时重定向到第一个可见分区；「平台集成」label→「大模型设置」（h3 同步，加 LLM 状态 badge）。
4. labels.ts：增 `prd:write`/`audit:read`/`project:write`? 中文名（「编辑 PRD 与规格」「查看审计日志」）；rbacDeniedText 自动覆盖。
5. 路由守卫：进入隐藏菜单路由 → 重定向第一个可见分区 + toast。

## 5. 验收标准

- dev@jiade.demo 登录：侧栏无「大模型设置/插件中心/组织与权限/项目管理/审计日志」；`POST /features/:id/prd` 403；`PUT /test-cases/:id` 403；传 `project_id=0` 只见 Jiade 项目数据。
- pm@jiade.demo：见业务区+问答；设置仅置灰只读入口；PRD 读写正常。
- 架构师（arch@jiade.demo）：见本项目代码库/数据库/模板（可写，经 maintainer 叠加）；见审计日志；不见大模型设置/插件中心；他人项目 id 传参列表为空。
- admin：全菜单可见。
- 全部新增行为有 store/server 单测；e2e 增 3 例（dev 只读 403、菜单显隐、切换器在右侧可切换）。
- 存量 e2e 18 例全绿（PM POST /repos 403 语义不变）。

## 6. 缓期

审计日志按项目过滤内容；菜单 enabled 的管理 UI（字段已备）；`_skipProject` 例外口全面收敛；项目级模板隔离；角色新增/删除 UI。
