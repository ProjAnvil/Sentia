# 规模化就绪规格(Scale Readiness Spec:分页/过滤/RepoPicker)

| 项 | 值 |
| --- | --- |
| 日期 | 2026-11-16 |
| 状态 | v1(用户已授权直接执行;PM/UIUX 双审计+modern-web-guidance 已并入) |
| 关联 | 2026-11-15-product-redesign-recommendations.md(P1-4/P1-7/P2-2 被吸收)、DataTable/PaginationBar 基座、audit keyset 判例 |
| 标尺 | 用户:未来 100+ repos 级大型研发流程管理应用 |

## 1. 背景与目标

现状(双审计核实):所有列表端点全量返回;三处 repo 选择(AttachModal 挂靠/GroupModal 组管理/PipelinesNew step2 派遣)是裸 checkbox/radio 全量列表,百仓下不可用;Repos 页挂载对全表行发 adopt 轮询(百仓=200 请求);列表过滤条件不进 URL。

**目标**:百仓下——①主战场列表服务端分页+过滤;②repo 选择 ≤3 次交互定位;③列表状态(URL)可分享可回退;④挂载请求数与表大小解耦。

**非目标**:全局搜索(另线)、虚拟滚动、服务端通用排序、cursor 分页(audit 保留既有 keyset)、收件箱、组挂靠批量写端点(P1)。

## 2. 决策记录(双报告裁决+合并)

- **D1 服务端分页范围**:`GET /repos`、`GET /defects`、`GET /features` 三端点(PM 裁);projects/groups/sprints/members/templates/releases/设计物料保持客户端全量(登记型小表)。**渐进 envelope**(audit 先例):不带分页参数→旧数组形状零破坏;带 `page`/`size` 任一→`{items,total,page,size}`。参数:`page`(1 起)、`size`(默认 50,上限 200,越界截断)。过滤:`repos` 加 `q`(name/URL LIKE)+`structure_status`(fresh/stale/none/unavailable,复用 codeprofile.Status 派生);`defects` 加 `q`(title)复用既有 status/severity/feature_id;`features` 加 `q`(title)+`status`。排序固定 `updated_at DESC`(P0 不做服务端排序)。实现:store 层共享 helper `PageQuery{Page,Size}`+各 List 函数扩展(计数 COUNT 同过滤条件)。
- **D2 DataTable server 模式**:增 props `mode:'client'|'server'`、`total`、`serverLoading`;server 模式下内部不做客户端切片/过滤,emit `request-change {page,pageSize}`;PaginationBar/summary(「第 x–y 条/共 z 条」,外层 `aria-live="polite"`)/空态(匹配 0→清过滤提示;total 0→引导)复用;翻页不清旧行、仅 pager 侧 spinner;`page-rows-change` emit 携带当页行(供 adopt)。表格 wrapper 补 `role="region"`+`tabindex="0"`+`aria-label`(键盘可滚)。
- **D3 Repos 页改造**:toolbar 左置过滤条 `join`(keyword 复用 useDebouncedSearch 300ms+项目 select(选项=项目切换器同源)+结构状态 select),动作右置 `ml-auto`;URL 双向 `?page=&q=&status=`(mount 读取,变化 `router.replace`,与 `?project=` spread 合并互不覆盖;过滤变化→page=1);adopt 扫描/perceive 只扫**可见页**行;工具栏聚合 badge「扫描中 n」(有进行中才显);清除残留 3 处 `data-testid`(repo-scan-*/structure-badge→aria/role)。
- **D4 RepoPicker**(新组件 `web/src/ui/RepoPicker.vue`):props `open; mode:'multi'|'single'; modelValue:number[]|number; projects?`;emits `update:modelValue; confirm; close`。列表源=**服务端** `GET /repos?q=&project_id=&page=&size=50` load-more 追加(「加载更多 (n/total)」);搜索 300ms debounce;项目 facet select(仅多项目时显,「全部项目」=0);multi:chips 已选区(跨页跨过滤不丢,`aria-label="移除 {name}"` × 反选)+头部 tri-state「全选当前过滤结果」(checkbox indeterminate);single:radio 无 chips;checkbox `<label>` 嵌套原生 input。替换:AttachModal、GroupModal、PipelinesNew step2(保持各自保存语义不变:挂靠仍是期望态提交、组仍逐 repo PUT)。
- **D5 Defects/Features 页切换**:Defects 补 keyword(现无)+status/severity 既有过滤进 URL;Features 加 status select+q;两页切 DataTable server 模式。
- **D6 modern-web-guidance 落点**:checkbox 原生 input+label 嵌套、indeterminate 表三态(指南 checkbox 节);table wrapper `role=region tabindex=0`(responsive-table 节);计数摘要 aria-live=polite(accessibility 节 live regions);不做 container-query 堆叠改造(现有 daisyUI 表格形态保留,P2 重估)。
- **D7 测试=红绿**:后端每端点先写失败 table test(分页切片/总数/过滤命中/参数越界/无参数旧行状)再实现;前端 vitest 先断言失败再实现;e2e 新例(见 §5)。

## 3. API 契约

```
GET /api/repos?page=1&size=50&q=pay&project_id=3&structure_status=fresh
→ 200 { "items": [ ...RepoView ], "total": 137, "page": 1, "size": 50 }   // 任一分页参数出现即 envelope
GET /api/repos                                                            // 旧形状:裸数组,零破坏
```

defects/features 同法(`q`/`status`/既有维度)。project_id 语义沿 ListRepos 现状(0/缺省=全部,LEFT JOIN 未挂仓可见)。

## 4. 分期

| 期 | 内容 |
| --- | --- |
| P0(本批) | D1-D7 全部 |
| P1 | 组挂靠批量写;audit 时间过滤+默认近 7 天;轮询启动条件收敛;KB/工作流长列表评估;11-15 独立 P1(审批线/CTA/权限矩阵/长等待) |
| P2 | 小表迁移 DataTable;仪表盘打磨;container-query 表格堆叠;`/scan/progress?ids=` 批量端点 |

## 5. 测试与验收

- Go(红绿):`repos_page_test.go`(envelope 形状/q 命中/structure_status 过滤/project 圈定/size 上限与默认/page 越界空页/无参数=旧数组)、defects/features 同构;`store` helper 单测。
- vitest(红绿):DataTable server 模式(request-change/page-rows-change/不清行/summary aria-live);RepoPicker(搜索/load-more/chips 跨页/tri-state/单选/aria);Repos 页过滤条+URL 同步;AttachModal/GroupModal/PipelinesNew 替换后行为等价。
- e2e:Repos 分页翻页+URL 断言(`waitForURL **?q=x&page=2`);挂靠流程用 RepoPicker 搜索定位(≤3 交互);aria/role 红线,禁 data-testid。
- 验收标尺:100 repo 种子下挂靠目标 ≤3 次交互;Repos 挂载请求数与总仓数解耦(仅可见页)。

## 6. 风险

1. envelope 双形状:消费方误判——所有现有调用点在本批内全数切换或保持无参数;e2e 全量回归兜底。
2. structure_status 过滤是磁盘派生(非 SQL 列):过滤在 handler 内存过滤当页**前**进行会破坏分页正确性——裁决:过滤下推为「先取全量 id→内存过滤→再切片」仅当 total≤2000,P0 记录上限;超限返回原样(过滤不生效)并在响应带 `structure_status_filtered:false`?**否**——简化:structure_status 过滤 P0 只在 q/project_id 之后对**当页前 5×size 候选窗**内过滤,total 按窗计。实现期若发现复杂,降级为「structure_status 过滤移 P1」,q/project_id 先行(裁决权给实施者,记录选择)。
3. Repos 页既有 `?keyword&focus` 一次性消费语义与新 `?q` 共存:保留 focus 消费即焚,q 持久。
