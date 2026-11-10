# 设置页 IA 重构 + API 分组挂靠管理 实施计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 按对齐报告(`docs/prd-frontend-alignment.md`)落地两件事:① 设置页分区制 IA(主页只留物料 CRUD,配置类迁入 /settings);② P0 API 分组 ↔ repo 挂靠管理(双入口 + 徽标 + 孤儿警示),外加 P1 项目成员管理 UI。

**Architecture:** `/api/knot/*` 是 Knot 库 Mount 的外部路由,不改它;挂靠数据走 Sentia 自己的端点——已存在 `GET/PUT /api/repos/:id/groups`(server.go L234-235),本计划新增一个全量映射端点供前端反向查询。前端是 Vue3 + vue-router + tailwind/daisyui,设置页做成嵌套布局(Settings.vue 改 hub + 子路由),旧路径全部 redirect。

**Tech Stack:** Go 1.27 / Fiber / GORM(后端);Vue 3.5 / vue-router 4 / pinia / tailwind 4 / daisyUI 5 / vite(前端,无单测基建,验证 = `npm run build`)。

**Spec:** `docs/prd-frontend-alignment.md`(§2 优先级、§3 IA 建议、§5 挂靠专项含 Gherkin)。

## Global Constraints

- 不修改 Knot 库(`github.com/ProjAnvil/knot`)任何代码;`/api/knot/*` 响应形状不动。
- 不动 `e2e/` 目录(遗留,另案处理)。
- UI 风格沿用现有 daisyUI 组件(card/input/btn/badge/modal/toast),中文文案,与现有页面一致。
- API JSON 字段命名:与既有 DTO 一致用 snake_case(如 `api_count`、`user_id`);本计划新端点用 `repo_id`/`group_id`。
- 每个任务完成即 git commit;提交信息用 conventional commits(feat:/refactor:/test:)。
- 前端无测试框架:前端任务以 `cd web && npm run build` 通过为门槛;后端任务 TDD(`go test ./...`)。
- 权限:挂靠读写走已有 `entity:write`(PUT 端点已带);成员管理写操作 `org:write`(端点已带)。前端不做权限判断,403 由 `web/src/api/http.ts` 统一 toast。

## Review Focus

1. **空数组清空**:PUT `/repos/:id/groups` body `{"groupIds":[]}` 语义是清空全部挂靠;UI 必须允许全部取消勾选并保存,不能静默跳过。(Task 4 手测)
2. **孤儿分组可见**:新建分组未挂任何 repo 时,APIs 页侧栏必须出现警示标记,不能静默断链。(Task 5,依赖 Task 2 端点)
3. **分组侧挂靠不误伤其他 repo**:从 APIs 页给分组 G 增删 repo 时,是对每个受影响 repo 做「GET 现状 → 增/删 G → PUT 全量」,绝不能把 repo 的其他分组丢掉。(Task 5 核心逻辑)
4. **旧深链不 404**:/repos、/projects、/templates、/probes、/org、/audit、/databases 及 /settings 全部 redirect 到新路径。(Task 3)
5. **改名不断链**:重命名分组只 PATCH name,已有挂靠关系不受影响;挂靠编辑弹窗回显当前值而非空。(Task 4/5)

---

### Task 1: git 基线

**Files:** 无新建(生成 .git/)。

**Interfaces:** Produces: 可回滚的 git 仓库,后续任务逐个 commit。

- [ ] **Step 1:** 在仓库根执行 `git init`,写 `.gitignore`(内容:`data/*.db*`、`web/node_modules/`、`web/dist/`、`bin/`),`git add -A && git commit -m "chore: baseline before settings IA + repo-group attachment"`。

---

### Task 2: 后端全量挂靠映射端点(TDD)

**Files:**
- Modify: `internal/store/repo_groups.go`(加 `ListRepoGroupLinks`)
- Modify: `internal/server/server.go`(注册路由 + handler,放在 L234-235 现有两条旁)
- Test: `internal/store/repo_groups_test.go`(追加)

**Interfaces:**
- Consumes: 已有 `model.RepoGroup{RepoID int64; GroupID uint}`、`internal/store/repo_groups.go` 的既有测试模式。
- Produces: `GET /api/repo-groups` → `200 [{"repo_id":1,"group_id":2}, ...]`(空表返回 `[]` 不是 `null`);store 方法 `func (s *Store) ListRepoGroupLinks() []model.RepoGroup`。Task 5 前端依赖此端点反查 groupId→repos。

- [ ] **Step 1: 写失败测试**(追加到 `internal/store/repo_groups_test.go`,沿用文件里已有的建库 helper):造 2 repo × 2 分组共 3 条关联,断言 `ListRepoGroupLinks()` 返回 3 条且字段正确;空库断言返回长度 0。
- [ ] **Step 2:** `go test ./internal/store/ -run RepoGroupLinks -v` 确认 FAIL(方法未定义)。
- [ ] **Step 3:** 实现 `ListRepoGroupLinks()`:`s.DB.Find(&links)` 按 `repo_id, group_id` 排序;空结果返回非 nil 空切片。
- [ ] **Step 4:** 同文件测试 PASS(`go test ./internal/store/ -v`)。
- [ ] **Step 5:** server.go 注册 `api.Get("/repo-groups", s.handleRepoGroupLinks)`,handler 读侧(与 `handleRepoGroups` 同为读接口,不加 require),把 `ListRepoGroupLinks()` 映射为 `[]fiber.Map{{"repo_id": l.RepoID, "group_id": l.GroupID}}` 返回。
- [ ] **Step 6:** `go build ./... && go test ./...` 全绿。
- [ ] **Step 7:** `git commit -m "feat: GET /api/repo-groups 全量挂靠映射端点"`。

---

### Task 3: Settings IA 重构(分区制)

**Files:**
- Modify: `web/src/router.ts`
- Modify: `web/src/views/Layout.vue`(menu 数组)
- Modify: `web/src/views/Settings.vue`(整体重写为设置页 hub)
- Create: `web/src/views/settings/Integrations.vue`(从旧 Settings.vue 拆出 LLM + CI Webhook 两卡片及其逻辑)
- Modify: `web/src/views/Probes.vue`(并入「环境探测开关」卡片,逻辑从旧 Settings.vue 迁入)

**Interfaces:**
- Produces: 路由结构(下方表格);`Settings.vue` 成为带左侧分区子导航的嵌套布局(`<router-view/>`)。Task 4/6 在其子路由页面内做增强。

| 新路径 | 组件 | 分区名 |
| --- | --- | --- |
| /settings → redirect /settings/integrations | — | — |
| /settings/integrations | settings/Integrations.vue | 平台集成 |
| /settings/repos | Repos.vue | 服务与代码库 |
| /settings/databases | Databases.vue | 数据源 |
| /settings/probes | Probes.vue | 运行环境 |
| /settings/templates | Templates.vue | 生成配置 |
| /settings/org | Org.vue | 组织与权限 |
| /settings/projects | Projects.vue | 组织结构 |
| /settings/audit | Audit.vue | 审计日志 |

旧路径 redirect:`/repos`→`/settings/repos`、`/databases`、`/templates`、`/probes`、`/org`、`/audit`、`/projects` 同理;`/settings`→`/settings/integrations`。redirect 用 `redirect: '/settings/xxx'` 静态写法。

- [ ] **Step 1:** 改 `router.ts`:/settings 挂 `Settings.vue` 为嵌套父路由 + `children` 上表;旧路径改 `redirect`。
- [ ] **Step 2:** `Settings.vue` 重写:左侧 `menu` 式分区导航(样式对齐 Layout.vue 侧栏)+ 右侧 `<router-view/>`;`isActive` 用 `route.path.startsWith`。
- [ ] **Step 3:** 建 `settings/Integrations.vue`:整体搬旧 Settings.vue 的 LLM 卡、Webhook 卡及 `saveLLM/clearKey/saveWebhook/testLLM` 逻辑(含 `api.get('/settings')` load);探测开关卡**不**搬。
- [ ] **Step 4:** `Probes.vue` 顶部并入探测开关卡(`probe.disabled` 读写逻辑从旧 Settings.vue 迁入,卡片文案「环境探测开关」保留)。
- [ ] **Step 5:** `Layout.vue` menu 改 9 项:仪表盘 / 功能(Feature) / API 接口 / 缓存设计 / 测试用例 / 周期 / 发布记录 / Chatbot / 设置。
- [ ] **Step 6:** `cd web && npm run build` 通过。
- [ ] **Step 7:** 起服务冒烟:后端 `go run ./cmd/sentia`(8321),前端 `cd web && npm run dev`(vite 已配 proxy `/api → localhost:8321`)。浏览器冒烟:主导航 9 项;旧链接 /repos、/audit 跳新址;8 个分区页可打开;LLM 卡与探测开关功能不变。
- [ ] **Step 8:** `git commit -m "refactor: 设置页分区制 IA,配置类页面迁入 /settings"`。

---

### Task 4: Repos 挂靠管理 UI(主入口)

**Files:**
- Modify: `web/src/views/Repos.vue`

**Interfaces:**
- Consumes: `GET /knot/groups`(Knot Mount,返回 `{data:[{id,name,apis:[...]}]}` 信封,参考 `APIs.vue` 现有解析);`GET /repos/:id/groups` → `{groupIds:number[]}`;`PUT /repos/:id/groups` body `{groupIds:number[]}` 全量替换。
- Produces: Repos 页挂靠管理交互;Task 5 复用同样的 API 调用方式。

- [ ] **Step 1:** 表头「接口」列前加「API 分组」列:每行显示该 repo 挂靠分组名 chips(`badge badge-ghost badge-sm`)。数据源:一次 `GET /repo-groups`(Task 2)建 repo→groupIds 映射 + 一次 `GET /knot/groups` 取分组名。
- [ ] **Step 2:** 行操作加「分组挂靠」按钮,打开 modal:列出全部 Knot 分组复选框(回显 `GET /repos/:id/groups`),底部说明文字固定为「保存后将重建图谱边,并影响 B3 探索的接口范围与接口计数」。
- [ ] **Step 3:** 保存:`PUT /repos/:id/groups` body 勾选的 groupIds(允许空数组=全部解绑),成功 toast「挂靠已保存,图谱将重建」并刷新列表与 chips。
- [ ] **Step 4:** modal 内加「孤儿分组」提示区:未挂任何 repo 的分组名列表(来自 `/repo-groups` 反查),文案「以下分组未挂靠任何代码库,不进图谱与 B3 探索」。
- [ ] **Step 5:** `npm run build` 通过;起服务手测报告 §5.3 两条 Gherkin 场景(新建挂靠 / 换绑全量替换)。
- [ ] **Step 6:** `git commit -m "feat: Repos 页 API 分组挂靠管理(勾选/换绑/孤儿提示)"`。

---

### Task 5: APIs 页轻入口 + 徽标 + 孤儿警示

**Files:**
- Modify: `web/src/views/APIs.vue`

**Interfaces:**
- Consumes: `GET /api/repo-groups`(Task 2);`GET /repos`(repo 列表,含 `{id,name}`);`POST /knot/groups` → `{data:{id}}`;`PUT /repos/:id/groups`。
- Produces: 无(叶子功能)。

核心逻辑(分组侧增删 repo,不误伤,见 Review Focus 3):
```
保存分组 G 的挂靠勾选(选集 S):
  全量映射 M = GET /repo-groups
  受影响 repo = { r : G ∈ M[r] } Δ S   // 对称差:原挂但不选、新选但原不挂
  对每个受影响 r:
    ids = (G ∈ M[r] ? M[r] \ {G} : M[r] ∪ {G})
    PUT /repos/r/groups {groupIds: ids}
```

- [ ] **Step 1:** load 时并行拉 `/repo-groups` 与 `/repos`,建 `groupRepos: Map<number, string[]>`(groupId → repo 名数组)。
- [ ] **Step 2:** 侧栏分组项:名字后渲染 repo 徽标(`badge badge-ghost badge-xs`,最多显示 2 个 + `+n`);`groupRepos.get(g.id)` 为空或 undefined 时显示 `badge badge-warning badge-xs`「未挂靠」。
- [ ] **Step 3:** 新建分组:把 `promptDialog` 换成内嵌 modal(名称 input + repo 多选 checkbox 列,复用 `GET /repos`),提交 = `POST /knot/groups` 后对每个勾选 repo `GET /repos/:id/groups` → 追加新组 id → `PUT` 回写;toast「分组已创建并挂靠 N 个代码库」(0 个时提示「未挂靠任何代码库,可在 设置→服务与代码库 补挂」)。
- [ ] **Step 4:** 重命名弹窗同 modal 内加 repo 多选回显/编辑,保存 = `PATCH /knot/groups/:id` + 上述对称差 PUT;仅改名不动勾选时跳过 PUT。
- [ ] **Step 5:** `npm run build` 通过;手测:建组挂 2 repo → 侧栏徽标;全不勾 → 「未挂靠」警示;在设置页换绑后回 APIs 页徽标随刷新变化。
- [ ] **Step 6:** `git commit -m "feat: APIs 页建组挂靠 repo + 侧栏徽标 + 孤儿警示"`。

---

### Task 6: Projects 成员管理 UI(P1)

**Files:**
- Modify: `web/src/views/Projects.vue`

**Interfaces:**
- Consumes: `GET /projects/:id/members`(返回 `ListProjectMembers` 结果,实现前先读 `internal/store` 该函数确认字段,预期含 user 与 role);`POST /projects/:id/members` body `{user_id:number, role:string}`(org:write);`DELETE /projects/:id/members/:uid`;`GET /users`(Org.vue 已用,取人名下拉)。
- Produces: 无。

- [ ] **Step 1:** 读 `internal/store` 的 `ListProjectMembers` 确认响应字段,再定界面绑定(实现者自行核对,勿猜)。
- [ ] **Step 2:** 项目行操作加「成员」按钮 → modal:成员表(姓名/角色/移除),底部添加行 = 用户下拉(GET /users)+ 角色输入(free text,占位如 `owner/member`,以后端约束为准)。
- [ ] **Step 3:** `npm run build` 通过;手测增/删成员后 `GET /projects/:id/members` 回显正确;403 时 toast 正常。
- [ ] **Step 4:** `git commit -m "feat: 项目成员管理 UI(A1-2/C3)"`。

---

### Task 7: 整体验证

**Files:** 无(只验证)。

- [ ] **Step 1:** `go test ./...` 全绿;`cd web && npm run build` 通过。
- [ ] **Step 2:** 起完整服务,冒烟清单:主导航 9 项、8 个设置分区、旧路径 redirect、挂靠两条 Gherkin 场景、孤儿警示、成员增删。
- [ ] **Step 3:** 更新 `docs/prd-frontend-alignment.md`:把 A2-3、A1-2/C3 判定改为已完成,IA 迁移标注落地日期。
- [ ] **Step 4:** `git commit -m "docs: 对齐报告回写 A2-3/A1-2 已完成"`。

---

## 范围外(明确不做)

- A6 模板版本化 / workflow 指定版本:需后端新接口设计,另案。
- P2 项(接口示例字段、B7 高亮、A2 自动感知):另案。
- 「Knot 地址」设置:内嵌架构无此概念(ADR 0001/0002),等 PRD 修订。
- e2e 修补:遗留另案。
