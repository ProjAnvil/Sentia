# Sentia UI/UX P1/P2 与 PM 缺口设计规格（2026-11-11）

> 覆盖：UIUX 审查报告 P1-2~P1-7、P2-1~P2-8；PM 缺口分析 §2 P1 三项（B7 验收矩阵 / 用例编辑 / gate 待办）；FeatureDetail 暂停/恢复；P1-1 勘误后重定义的 agent 视图一致性改造；后端本轮新端点（`POST /runs/:id/pause`、`GET /gates/pending`、`PUT|GET /templates/:id` 版本化、`GET /audit?before_id=`、probe 新增 claude/codex）的前端接入。
> 基线：**复用 2026-11-11 已落地的共享基座，不重复设计** —— `web/src/ui/` 下 `useAsyncPage`（四态契约）、`PageSkeleton/ErrorState/NotFoundState`、`usePolling`（可见性感知轮询 + degraded 降级条）、`DataTable + PaginationBar`（客户端分页 + 内置搜索 + `#empty` 插槽）、`useDebouncedSearch`、`feedback.ts`（队列化 confirm/prompt，支持 `tone/confirmText`）、`labels.ts`；`web/src/api/sse.ts`（SSE 预留）。
> 约束：**不引入任何新依赖**。置信度标注：【已验证惯例】= 仓库内已有实现或主流设计系统现行做法；【行业趋势】；【我的推断】。

---

## 0. 全局决策

### 0.1 信息架构变更总表

| 位置 | 现状 | 变更后 | 依据 |
|---|---|---|---|
| Layout 菜单「周期」 | 与弹窗「新建迭代」、列头「迭代」不一致 | 统一「迭代」 | P1-5 |
| Settings 分区「组织与权限」/「组织结构」 | 两个「组织×」不可区分 | 「人员与权限」/「项目」 | P1-5 |
| repo↔分组 挂靠编辑 | Repos.vue modal（主）+ APIs.vue 建组 modal（轻）双入口 | 主入口收敛到 APIs 页；Repos 只读徽标 + 跳转 | P1-2 |
| 跨页跳转 | 旧路径 redirect 兜底、丢弃目标 id | 新路径 + `focus`/`keyword`/`group` query 定位 | P1-7 |
| Dashboard | 无按角色待办 | 新增「待我确认的审批」卡（`GET /gates/pending`） | C3 |

### 0.2 新增共享件（全部轻量纯前端）

| 文件 | 职责 | 行为契约 | 服务于 |
|---|---|---|---|
| `web/src/ui/AppModal.vue` | daisyUI `<dialog>` 封装 | props：`open`、`title`、`maxW?`；emits：`close`。内部 `showModal()`（原生 Esc 关闭 + top-layer + 焦点困住）+ 打开时聚焦首个可交互元素（无则标题）+ 关闭后焦点还原触发元素（复用 FeedbackHost.vue 92-105 行已验证的 watch 模式）+ `@cancel` 阻止原生关闭改为 emit close | P2-1、P1-4、C2 |
| `web/src/ui/useForm.ts` | 表单校验 | 见 §A3 | P1-4 |
| `web/src/ui/useLongTask.ts` | 长任务耗时反馈 | 见 §A5 | P1-6 |
| `web/src/ui/diff.ts` | 行级 LCS diff（纯函数，≤80 行） | `lineDiff(aText, bText): {type:'ctx'\|'add'\|'del', text, oldNo?, newNo?}[]`；行数 >3000 时整段退化为「头部/尾部各 200 行上下文 + 变更区」聚合 | P1-3 |
| `web/src/ui/DiffView.vue` | diff 渲染 | props：`lines`（diff.ts 输出）、`emptyText`。行着色见 §0.4 | P1-3 |
| `web/src/ui/useGroupAttach.ts` | 分组挂靠对称差回写（吸收 APIs.vue 398-427 与 Repos.vue 两份实现） | `saveGroupAttach(gid, selectedIds, {onProgress})` / `attachNewGroup(gid, repoIds)`，语义不变：GET /repo-groups → 对称差 → 逐 repo PUT 全量回写，失败即停不回滚 | P1-2 |
| `web/src/ui/jump.ts` | 实体 → 路由目标 | `jumpEntity(router, type, id, name?)`，映射表见 §A6 | P1-7、C3 |
| `web/src/ui/TestCaseDialog.vue` | 用例新建/编辑弹窗 | 见 §C2 | C2 |
| `labels.ts` 扩展 | 全站唯一术语/状态源 | 见 §0.3 | P1-5、全线 |

### 0.3 labels.ts 扩展（唯一源，全文给出）

```text
featureStateNames（已有，不变）
  draft 草稿 / specified 已出 spec / planned 已排期 / in_test 测试中
  accepted 已验收 / released 已发布 / archived 已归档
featureStateClass：draft badge-ghost / specified badge-info / planned,in_test badge-warning
  / accepted,released badge-success / archived badge-ghost   ← 吸收 Features.vue 与 FeatureDetail.vue 各一份的 stateClass
runStatusNames：running 运行中 / waiting_gate 等待审批 / paused 已暂停 / failed 失败 / done 已完成 / rejected 已驳回
nodeStatusNames：pending 待执行 / running 执行中 / waiting_gate 等待审批 / done 已完成 / failed 失败 / rejected 已驳回
pipelineStatusNames：queued 排队中 / dispatching,coding,testing,reporting 运行中（四阶段合并显示）
  / waiting_review 等审核 / paused 已暂停 / success 成功 / failed 失败 / cancelled 已取消 / rejected 已驳回
pipelineStatusClass（吸收 Pipelines.vue 与 PipelineDetail.vue 两份重复维护的 STATUS 常量）
testResultNames：pass 通过 / fail 失败 / ""(空) 未执行
tplKindNames：spec spec 模板 / plan plan 模板 / testcase 用例模板 / release 发布模板
actionNames（RBAC tooltip 用）：feature:read 查看功能 / feature:write 编辑功能与流程 / entity:write 管理物料配置
  / gate:confirm 审批 gate / testcase:write 管理用例 / org:write 管理人员 / matrix:write 调整权限矩阵 / chat:use 使用问答
术语表（禁用别名随改随删）：
  迭代 Sprint（禁：周期、迭代周期）｜代码库 Repo（禁：服务〔单用时〕）｜功能 Feature｜API 分组 Group
  审批点 Gate（UI 一律「等待审批」）｜需求条目 Requirement｜执行流水线 Pipeline｜执行器 Executor｜发布单 Release｜模板 Template
```

### 0.4 视觉规格（tokens，框架无关）

- **色彩**：沿用 daisyUI 5 语义 token。新增约定：diff 新增行 `bg-success/10 text-success`、删除行 `bg-error/10 text-error`、上下文行默认；矩阵未覆盖行 `bg-warning/10`、含失败用例行 `bg-error/5`；目标定位高亮 `ring-1 ring-primary` + 1.5s `bg-primary/10` 闪一次。
- **字号/间距**：表格内文案沿用 `table-sm`；表单字段间距沿用现有 `space-y-3`（12px，4px 基数 ×3）。
- **动效**：状态条过渡 200ms ease-out（与 FeatureDetail degraded 条一致）；toast 进出 150ms；高亮闪烁 1.5s ease-out 单次；`style.css` 增加 `@media (prefers-reduced-motion: reduce)`：关闭 `animate-pulse/animate-bounce` 与过渡（骨架屏改静态灰块）。
- **触控**：`@media (hover: none)` 下行内 `btn-xs` 以伪元素扩展热区至 ≥44×44px（不改变视觉尺寸）。

### 0.5 全局无障碍底线（各节不再重复）

- AppModal 落地后，全部 modal 键盘可达：Esc 关闭、Tab 困住、关闭还原焦点（原生 `<dialog>.showModal()` 提供，【已验证惯例】HTML 标准）。
- 状态不再只靠颜色：badge 文本经 labels.ts 全部中文化（颜色 + 文字双通道）。
- 表格行可点处 `tabindex="0"` + `@keydown.enter` + `aria-label`（§B1 清单）。
- toast：`role="status"` + `aria-live="polite"`；error 用 `role="alert"`。

---

## A. UIUX P1 项

### A1（P1-2）挂靠双入口统一：主入口收敛到 APIs 域

**选型结论**：分组是 API 域一等公民，挂靠是分组的属性。编辑入口唯一化到 APIs 页；Repos 页降级为只读徽标 + 跳转。孤儿警示唯一化到 APIs 侧栏。对称差回写合并为 `useGroupAttach()`。【已验证惯例】（审查报告建议方向 + ADR 0003 已定「Sentia 自维护关联表」）

**用户流程**
1. 编辑挂靠（唯一入口）：APIs 页 → 侧栏分组项 hover 显「挂靠」按钮（与「改名」「删」并列）→ 打开挂靠 modal（标题「挂靠代码库 · {分组名}」，勾选 repos，底部说明「保存后将重建图谱边，并影响 B3 探索的接口范围与接口计数」）→ 保存 → 进度「正在挂靠 2/5…」→ 成功 toast「挂靠已保存，图谱将重建」。
2. 建组/改名时的轻量挂靠：保留现有 groupDlg 的 repo 多选（不破坏「建组即挂」心智），保存走 `useGroupAttach.attachNewGroup`（纯追加）。
3. Repos 页只读：删除「分组挂靠」按钮与 modal；「API 分组」列徽标可点 → `/apis?group={groupId}`（P1-7 定位，见 A6）；孤儿警示区（Repos.vue 113-118）删除。
4. 孤儿警示唯一化：APIs 侧栏底部汇总条「{n} 个分组未挂靠代码库，不进图谱与 B3 探索」（warning 色，点击滚动侧栏顶部逐项标红现有「未挂靠」badge）。

**组件规格**
- `useGroupAttach.saveGroupAttach(gid, selectedIds, { onProgress?: (done, total) => void })`：现 APIs.vue 414-427 逻辑原样迁移；中途失败返回 `{ ok: false, done }`，modal 保持打开可续传（现行为）。
- APIs.vue：侧栏 `<li>` 的 hover 操作组新增「挂靠」；挂靠 modal 复用 AppModal + 现 Repos.vue groupDlg 的 checkbox 列表结构（含「Knot 尚无分组」空态）。
- Repos.vue：保留 `repoLinks`/`knotGroups` 拉取（徽标数据源），删除 `openAttach/saveAttach/orphanNames` 与 groupDlg；徽标 `<button>` 带 `:title="`在 API 接口页管理「${n}」的挂靠`"`。
- API 变更感知：侧栏徽标数据 `groupRepos` 在挂靠保存后由 `refresh()` 统一刷新（已有）。

**文案**：见流程内嵌。失败文案「第 {n} 个代码库挂靠失败，已停止。列表已刷新为最新状态，可直接重试剩余项」。

**边缘场景**：挂靠保存期间他人在 Repos 侧新建分组 → 下次打开 modal 数据已刷新（每次打开重新 GET）；repo 全部解绑（勾选为空）→ 保存按钮可用，确认提示走孤儿汇总条而非阻断。

---

### A2（P1-3）spec 版本 diff + schema diff 结构化展示

**选型结论**：纯前端行级 LCS diff（`diff.ts`，unified 视图），零依赖零后端改动；DB schema diff 优先按 `added/removed/changed` 结构化分组，结构不符时回退 DiffView 行级 diff。【我的推断】（结构化分组按审查报告建议；fallback 保证对任意 diff_json 形态可用）

**用户流程（FeatureDetail · spec tab）**
1. 版本下拉旁新增「对比」toggle（`btn-xs`，spec 版本 ≥2 才显示）。
2. 进入对比模式 → 出现两段选择器「v{base} → v{target}」（默认 base=次新、target=最新）+「⇄ 交换」按钮；正文区渲染 DiffView。
3. 两版本内容相同 → 空态「两个版本内容相同」；版本数 >3000 行 → diff.ts 聚合降级 + 顶部提示「内容较长，仅展示变更区与前后 200 行」。
4. 退出对比 → 回到单版本查看。

**用户流程（Databases · Diff 历史 modal）**
1. `diff_json` 可解析且含 added/removed/changed 键 → 三节渲染：`+ 新增`（success）、`- 删除`（error）、`~ 变更`（warning，行内 `{键路径}: {old} → {new}`，等宽字体）。
2. 否则 → 将 from/to 版本 `schema_json` pretty 后走 DiffView 行级 diff（复用同一组件）。

**组件规格**
- `DiffView`：props `{ lines, emptyText? }`；行结构 `oldNo | newNo | 文本`；`<pre>` 等宽、`max-h-[28rem] overflow-auto`；可滚动、行号列 `select-none text-base-content/30`。
- 对比模式状态：`compareMode/diffBase/diffTarget` 三个 ref；`watchDeps` 无需（specVersions 已随页面四态加载）。
- 冻结徽标沿用：对比模式下 base/target 版本号旁保留「（冻结）」标记。

**微交互**

| 元素 | 触发 | 状态变化 | 反馈 | 时长/曲线 |
|---|---|---|---|---|
| 对比 toggle | click | 正文区 pre ↔ DiffView | 200ms ease-out 淡切 | 200ms ease-out |
| ⇄ 交换 | click | base/target 值互换 | DiffView 重算（<50ms 同步） | 即时 |
| DiffView 行 hover | hover | 行背景 `bg-base-200/50` | 即时 | 150ms |

**边缘场景**：单版本（只有 v1）→ 不显示对比入口；plan 无多版本端点 → 本期不做 plan 对比（标注：`PUT /features/:id/plan` 返回 version，后端已有版本数据，后续可按同模式扩展）；中文长行 → `whitespace-pre-wrap break-all`。

---

### A3（P1-4）表单校验统一方案（useForm + AppModal + 提交防护）

**选型结论**：声明式规则 + `useForm` composable，替代逐页手写。必填星标、字段级错误（`input-error` + help 文案）、`aria-invalid/aria-describedby`、提交按钮 `submitting` 防双击。不因「未填」禁用提交按钮——允许点击后校验并聚焦第一个错误字段（让用户一次看到全部缺口）。【行业趋势】（Ant Design / Material Form 的 submit-on-demand 校验模式）

**useForm 行为契约**

```text
useForm<T>(rules: Record<keyof T, Rule[]>, initial: T)
Rule = { type:'required'|'pattern'|'min'|'max'|'custom', msg: string, value?: RegExp|number,
         check?: (v, form) => boolean }
返回 { form, errors, submitting, run, reset }
run(fn: () => Promise): 校验全部字段 → 有错：写 errors + nextTick 聚焦首个错误字段，不调 fn；
                        无错：submitting=true → await fn → finally submitting=false（fn 自行 try/catch toast）
实时性：已出错的字段在 input 时重校验（错消即清）；未触碰字段不显示错误。
reset()：恢复 initial + 清空 errors。
```

**视觉契约**：必填字段 legend 追加 `<span class="text-error" aria-hidden="true">*</span>`（modal 顶部说明「* 为必填」）；错误态 input/select/textarea 加 `input-error|select-error|textarea-error`，其下 `<p class="text-xs text-error mt-1" :id`err-${key}` role="alert">{msg}</p>`；字段元素 `:aria-invalid="!!errors[key}"` `:aria-describedby="errors[key] ? `err-${key}` : undefined"`。服务器端校验错误（4xx message 指向某字段时）映射进 errors，否则 modal 顶部内联 alert（PipelinesNew.vue 152-155 已有范例）。

**落地清单（字段规则）**

| 页面/modal | 必填 | 其他规则 |
|---|---|---|
| Repos 接入/编辑 | 名称、地址 | URL/路径 pattern `^(https?://|/|\w)` 提示「git 地址或本地目录路径」 |
| Templates 新建/编辑（§E4） | 名称、内容 | rollout 0-100（number min/max 已有，补字段级错误） |
| TestCases 新建/编辑（§C2） | Feature、标题 | requirement_id 可空 |
| RedisKeys | key、用途 | — |
| Sprints | 名称 | end_date ≥ start_date（custom）；date 输入见 §B5 |
| Projects | 名称 | end_date ≥ start_date |
| Databases 注册 | 名称、DSN | db_type 下拉必有值 |
| Features 新建 | 项目、标题 | — |
| APIs 接口编辑 | 分组、名称、路径 | req/resp Schema 失焦 `JSON.parse` 校验 → 字段级错误「请求参数不是合法 JSON」（替代现 toast，readSchema 改造） |
| APIs 分组 | 分组名称 | 保留现「名称必填」toast → 迁移为字段级 |

**状态机（提交按钮）**：`idle →(click 校验失败) errors-shown（按钮可用，允许再点）→(校验通过) submitting（disabled + loading-spinner）→(成功) modal 关闭 →(失败) 保持 submitting=false + 错误呈现`。

**边缘场景**：编辑态回填默认值即合法（rules 只约束新输入）；TestCases `feature_id: 1` 硬编码随本项一并消除（改必选下拉）。

---

### A4（P1-5）术语与文案统一（labels.ts 唯一源）

**选型结论**：§0.3 的映射与术语表即全部决策；UI 层禁止再出现裸状态英文与别名。落地为机械替换 + 三处命名变更。【已验证惯例】（审查报告建议；全站唯一映射源是设计系统通例）

**替换清单（关键点）**
- `Features.vue:25` / `FeatureDetail.vue:21` 状态 badge：`{{ row.state }}` → `{{ featureStateName(row.state) }}`（class 走 `featureStateClass`）。
- `FeatureDetail.vue:72` 节点 badge：`{{ n.status }}` → `nodeStatusName(n.status)`；`statusClass` 收敛进 labels。
- `Pipelines.vue` / `PipelineDetail.vue` 各自维护的 `STATUS` 常量删除，统一 `pipelineStatusNames/pipelineStatusClass`。
- `TestCases.vue:23` 结果 badge：`{{ row.result || '未执行' }}` → `testResultName(row.result)`。
- `Templates.vue` kind badge → `tplKindNames`；`Releases.vue:19` status → labels（draft 草稿/archived 已归档）。
- 菜单「周期」→「迭代」；Settings「组织与权限」→「人员与权限」、「组织结构」→「项目」。
- 操作动词统一（联动 §B8）：删除 / 编辑 / 复制 / 重命名（消灭「删」）。

**文案表（新增中文文案，随本项定稿）**：见 §0.3 与各节内嵌文案；原则：状态名 = 名词短语（「已暂停」），动作 = 动词（「暂停」），禁止状态动词化混用。

---

### A5（P1-6）长任务进度反馈（感知索引 / PRD 解析 / 探测）

**选型结论**：`useLongTask` composable：按钮 spinner + 行内 indeterminate 进度条 + 秒级耗时计数 + 行内相关按钮禁用防重入。这些端点（`POST /repos/:id/scan`、`POST /probes/refresh`、PRD 上传）是同步 await、无进度流，因此**不接 usePolling**（无轮询数据源）；`usePolling` 保留给有状态轮询的场景（§C3、FeatureDetail run）。耗时计数给用户「正在推进」的感知（感知性能）。【行业趋势】

**useLongTask 行为契约**

```text
useLongTask(fn: () => Promise<any>, opts: { label: string }) → { run, running, elapsed }
run(...args)：running=true（防重入）→ elapsed 每秒 +1（卸载清理 interval）→ await fn → finally running=false, elapsed=0
```

**反馈阶梯（文案）**

| 耗时 | 呈现 |
|---|---|
| <1s | 仅按钮 spinner |
| 1–10s | spinner +「{label}中… 已 {n} 秒」 |
| >10s | 追加次行「任务较大，可能需要 1–2 分钟，可先处理其他页面」（索引/探测） |

**三场景规格**
- Repos 感知索引：行内按钮进入 loading；该行操作列（感知索引/文件/KB/编辑/删除）全部 disabled；按钮下方细进度条 `progress progress-indeterminate`（daisyUI 5 类名）高 4px；完成 toast「已感知 {files} 个文件，HEAD {hash8}」（现文案保留）。
- FeatureDetail PRD 上传：现有 `uploading` 补 elapsed 计数（「解析 PRD 中… 已 12 秒」）；modal 内取消按钮保留（关闭 modal 不中断请求，完成后 toast 告知结果——同步端点不可中断，文案不承诺取消）。
- Probes 重新探测（与 §E3 合并实施）：同模式，label「探测运行环境」；PipelinesNew step3 的执行器探测文案已达标（「CLI 探测最多约 10 秒」），保持。

**微交互**

| 元素 | 触发 | 状态变化 | 反馈 | 时长/曲线 |
|---|---|---|---|---|
| 进度条出现 | run() 进入 >600ms | 0 高度 → 4px | 高度过渡 | 150ms ease-out |
| 耗时计数 | 每秒 | 文本更新 | 无动画（避免注意力噪声） | — |
| 行操作禁用 | running | opacity-50 + disabled | 即时 | — |

**边缘场景**：请求失败 → elapsed 清零、按钮恢复，错误由拦截器 toast（沿用）；页面卸载时任务在途 → interval 清理（composable onUnmounted），完成 toast 仍会弹出（可接受，全局 toast 宿主常驻）。

---

### A6（P1-7）跨页跳转带目标上下文

**选型结论**：`jump.ts` 统一 `jumpEntity()`，目标页一律新路径 + query 定位（`focus` 高亮行 / `keyword` 预填搜索 / `group` 选中分组）；DataTable 增加 `highlightId` 能力。删除 FeatureDetail.vue 729-737 与 Chat.vue 158-180 的两份重复映射。【我的推断】（focus 高亮经由「keyword 预填过滤 + 行高亮」实现，避免跨页页码推算）

**映射表**

| 实体 type | 目标路由 | 定位方式 |
|---|---|---|
| feature / requirement / spec / exploration / acceptance | `/features/{id}` | 直接详情 |
| repo | `/settings/repos?focus={id}&keyword={name}` | keyword 预填 + 行高亮 |
| api | `/apis?keyword={name}`（有 group 时 `&group={gid}`） | 服务端搜索结果行 |
| database | `/settings/databases?focus={id}&keyword={name}` | Databases 本项顺带接 DataTable（§B6）后生效 |
| redis_key | `/redis-keys?focus={id}&keyword={name}` | 同上（RedisKeys 已接 DataTable） |
| testcase | `/test-cases?focus={id}&keyword={title}` | 同上 |
| release | `/releases?focus={id}&keyword={version}` | 同上（Releases 接 DataTable，§B6） |

**DataTable `highlightId` 契约**：prop `highlightId?: number|string`；watch 变化 → 在 `displayRows` 中找到匹配行 → 该行 class `ring-1 ring-primary` + `scrollIntoView({ block: 'center' })` + 1.5s 后移除闪烁背景；目标页 onMounted 消费 query：设 keyword → 等 nextTick → 设 highlightId → `router.replace` 去掉 query（避免刷新重复滚动）。

**文案**：跳转后目标行 title「来自影响面/问答跳转」可省——保持安静。【我的推断】高亮本身即反馈。

**边缘场景**：目标已被删除（keyword 过滤后 0 行）→ DataTable 空态文案提示「没有匹配的{实体名}，可能已被删除」；focus 与 keyword 冲突（重名）→ 高亮第一条匹配行即可。

---

## B. UIUX P2 项

### B1（P2-1）无障碍：AppModal / Esc / focus trap / 键盘路径

**选型结论**：`<dialog>.showModal()` 原生提供 Esc、top-layer、焦点困住——不手写 focus trap。【已验证惯例】（HTML Living Standard；daisyUI modal 本就是 dialog）。可点行补 `tabindex=0 + enter`。全站 aria 补齐以「状态中文化后文本即语义」为主，少量结构性标注。

**改造清单**
1. 全站 20+ 裸 `<dialog class="modal" :open="x">`（Repos/APIs/Features/FeatureDetail×5/Templates/TestCases/Databases/Sprints/Projects/RedisKeys/PipelinesNew/Plugins×3/Releases…）替换为 AppModal（替换时同步接入 §A3 校验样式，分页推进见 §7 批次）。
2. 可点行：`Features.vue:21`、`Pipelines.vue:58-64` → `tabindex="0"` + `@keydown.enter` + `:aria-label="`查看功能 #${row.id}`"`；焦点样式 `focus-visible:outline`（Tailwind 默认可见即可，勿用 outline-none）。
3. Layout.vue 增加 skip link：`<a href="#main" class="sr-only focus:not-sr-only ...">跳到主内容</a>`，`<main id="main">`。
4. tabs（FeatureDetail 产物区、PipelineDetail 页签）：`role="tablist"/tab/tabpanel` + 左右方向键切换（PipelineDetail 82 行已有 role=tablist，补按键）。
5. 状态 badge：文本中文化后不再依赖颜色（§A4）；gate 审批按钮组保持文字按钮（现有做法正确）。

**键盘路径表**

| 区域 | Tab 顺序 | 快捷键 |
|---|---|---|
| 侧栏菜单 | 逐项 | — |
| DataTable | 搜索框 → 行（可点行可 enter）→ 分页 | — |
| modal | 标题 → 表单字段 → 取消 → 确认 | Esc=取消/关闭（destructive 焦点默认在取消，FeedbackHost 已实现） |
| 审批操作 | 通过 → 目标下拉 → 驳回 → 分叉 | Esc 关闭 prompt |

---

### B2（P2-2）菜单 RBAC 过滤（基于现有权限模型）

**现有数据盘点（先查后设计）**：`/auth/me` → `{ user: { is_admin, active_group }, groups: string[], llm_available }`；`GET /matrix` → `RoleMatrixEntry[] { role, action, allowed }`（读侧全员可读，api 组中间件白名单外默认 `feature:read`）。动作全集（server.go require 枚举）：`feature:read / feature:write / entity:write / gate:confirm / testcase:write / org:write / matrix:write / chat:use`。内置组：产品/开发/测试/运维/架构 + admin。

**选型结论**：前端**置灰 + tooltip 优于隐藏**（保持可发现性）；auth store 拉取并缓存 matrix，暴露 `can(action)` getter：`is_admin → true`；否则 `groups ∩ matrix(role=组, action).allowed`。零后端改动。【行业趋势】（权限可见性：disabled-with-reason 是常见折中）

**菜单映射（置灰条件 = 无对应写权限；读侧全员通过不置灰）**

| 菜单/入口 | 所需 action | 置灰文案 |
|---|---|---|
| 设置→人员与权限 | org:write 或 matrix:write | 「需要「管理人员 / 调整权限矩阵」权限，可联系管理员」 |
| 设置→插件中心 / 生成配置 / 服务与代码库 / 数据源 | entity:write | 「需要「管理物料配置」权限…」 |
| 设置→运行环境 | entity:write | 同上 |
| 设置→项目 | org:write | 「需要「管理人员」权限…」 |
| Chatbot | chat:use | 「需要「使用问答」权限…」 |
| 各页「新建/编辑/删除」按钮 | 同页面写 action | 按钮置灰 + 同款 tooltip（点击不发起请求） |

**实现契约**：`auth store` state 增 `matrix: RoleMatrixEntry[]`；`fetchMe()` 并行 `GET /matrix`（`_silent`）；getter `can(action)`。Layout/Settings 菜单项与页面级写按钮统一消费。注意：置灰项仍可路由进入（只读浏览允许），仅写操作被拦——与后端 403 行为一致，前端提前 affordance。【我的推断】（后端对无权限读未禁，保持一致）

---

### B3（P2-3）toast 增强

**选型结论**：按类型分寿命 + 动作插槽 + 去重合并 + 上限丢弃；`feedback.ts` 向后兼容（现有调用不破坏）。【已验证惯例】（Ant Design Message / Material SnackBar 行为集）

**规格**（`toast(msg, type, opts?: { duration?, action?: { label, onClick } })`）

| 类型 | 寿命 | 默认动作 | aria |
|---|---|---|---|
| success | 2500ms | — | role=status |
| info | 3500ms | — | role=status |
| warning | 5000ms | — | role=alert |
| error | 8000ms | 「重试」（仅当传入 action） | role=alert |

- 去重：3s 内同文本同类型合并，计数「×2」；上限同屏 5 条，超出丢弃最旧的非 error。
- FeedbackHost：容器 `aria-live="polite"`；error 项 `role="alert"`；动作按钮 `btn btn-xs btn-ghost`。
- 典型接入：kickoff 失败 toast 附加「去补传」action（复用 goFeaturePage）。

---

### B4（P2-4）顶栏 LLM badge 降噪

**选型结论**：badge 收敛为「小圆点 + title」且仅对可配置者（`can('entity:write')` 或 admin）可见可点（点击 → `/settings/integrations`）；普通用户不渲染。普通用户的 LLM 降级感知交给上下文内提示（Chat 输入区下方已有「LLM 未配置时返回检索片段列表」说明，保留）。【我的推断】（配置状态是管理员信息，非终端用户信息）

**规格**：可配置者视图 = `<button class="btn btn-xs btn-ghost" :title="llmAvailable ? 'LLM 已接入' : 'LLM 未配置（规则降级）'">` + 状态圆点（success/warning）+ 文本「LLM」；不可配置者视图无。降级时刻（如 kickoff 返回规则降级警告、Chat degraded）→ 场景内 warning 提示（现有），顶栏不闪变。

---

### B5（P2-5）日期输入（原生，不引依赖）

**选型结论**：`type="date"`（Sprints、Projects 的 start/end；后端字段是 `string size:32`，与 `YYYY-MM-DD` 原生值直接兼容）。无时间字段场景不引入 datetime-local。【已验证惯例】（原生日期控件的键盘与本地化免费获得）

**规格**
- 输入：`<input type="date" class="input input-bordered" v-model="form.start_date">`；空值占位由浏览器本地化呈现（无需 placeholder）。
- 校验：useForm custom 规则 `end >= start`，错误文案「结束日期不能早于开始日期」（挂 end_date 字段）。
- 展示：列表/表格统一 `fmtDate(v)`（`YYYY-MM-DD`，空 → `—`），放 labels.ts 同级 `web/src/ui/format.ts`（与 fmtDays 等聚合）。

---

### B6（P2-6）空态统一（DataTable #empty）

**选型结论**：全部列表页空态走 DataTable `#empty` 插槽（Audit.vue 61-67 已是范式：`sourceTotal` 区分「真的没有」与「过滤无结果」）。文案统一「一句原因 + 一个动作」。【已验证惯例】

**文案表（`#empty` 内容）**

| 页面 | sourceTotal=0 | 过滤后=0 |
|---|---|---|
| TestCases | 「还没有测试用例——workflow B6 会自动生成，也可 [新建用例]」 | 「没有匹配的用例 [清除搜索]」 |
| Templates | 「还没有模板——B 链生成依赖默认模板，[新建模板]」 | 同式 |
| Features | 「还没有功能——[上传 PRD 开工] 或 [新建功能]」 | 同式 |
| Releases | 「还没有发布单——feature 走完 B8 后自动生成」 | 同式 |
| RedisKeys / Databases（本项接 DataTable） | 「还没有缓存设计 / 数据源——[注册]」 | 同式 |
| Pipelines | 已达标（引导卡），迁移入 DataTable 时保留文案 | 同式 |
| Probes | 「还没有探测记录——[重新探测]」（§E3 接入后生效） | — |

未接 DataTable 的 Databases/Releases/Probes 本项顺带接入（四态 + 分页 + 搜索一次到位）。

---

### B7（P2-7）Chat 细节

**选型结论**：新会话 = 本地乐观占位项（后端无 `POST /chat/sessions` 空会话端点，首条消息的 `session` 事件才落库——不造后端需求）；openSession 补 loading/错误；历史 citations 若后端返回则透传展示；流中断补行内恢复提示。【我的推断】（空会话端点缺失以乐观 UI 规避）

**规格**
- 会话列表顶部追加占位项「新会话（未发送）」`italic text-base-content/50`，选中态；发送成功收到 `session` 事件后由真实标题替换并移除占位（现有 `currentSession` 逻辑兼容）；占位期间刷新页面即弃（不落库，无孤儿）。
- openSession：消息区 3 条气泡骨架（PageSkeleton 不适用，页面内联骨架 `chat-bubble` 形状灰块）；失败 → 消息区 ErrorState（复用组件，compact）。
- `openSession` 的 map 增 `citations: m.citations`（后端 messages 若返回则历史也显示引用 chips，行为同现网新消息）。
- 发送失败/流中断：助手气泡位置渲染行内「回答中断 [重发]」（重发=以原问题再调 send）；fetch 抛错保持现有 toast。
- 无障碍：消息区 `role="log" aria-live="polite"`；输入区 placeholder 补「Enter 发送，Shift+Enter 换行」。

---

### B8（P2-8）表格交互密度

**选型结论**：行内操作收敛为「常驻 2 + 更多下拉」（daisyUI `dropdown`，原生可键盘 Tab 进入）；危险项入下拉且红字 + 分隔线；动词统一（§A4）。【行业趋势】

**规格（以 Repos 行 6 按钮为例）**
- 常驻：「感知索引」（该行最高频主操作）；「更多 ▾」dropdown 内：分组信息（只读徽标迁移后不占操作位）、文件、KB、编辑 | 分隔线 | 删除（`text-error`）。
- dropdown：`dropdown-end`，触发按钮 `btn-xs btn-ghost`，菜单项高度 ≥36px、`@media (hover:none)` 热区 ≥44px（§0.4）；打开用 focus（非 hover）触发，键盘可达。
- 其余页面 >3 个行内按钮的（APIs 3 个、TestCases 3 个）维持平铺但统一动词与宽度（删除为图标+文字，不单字「删」）。

---

## C. PM 报告 §2 P1 三项

### C1（PM-P1-1）B7 验收报告结构化矩阵

**数据源（全部现有，无后端改动）**：`GET /features/:id/requirements`（行：id/title/ambiguity/case_count/repos）× `GET /features/:id/artifacts.test_cases`（每条含 requirement_id/requirement_title/title/result/env_runtime）；`artifacts.acceptance`（LLM 总结文本，可空）。驳回端点：`POST /runs/:id/nodes/B7/reject { comment, reject_target:"B6" }`；通过端点：`POST /runs/:id/nodes/B7/approve { comment }`（需存在 `waiting_gate` 的 B7 节点的 run）。

**选型结论**：FeatureDetail「验收报告」tab 重构为**结构化矩阵（默认）+ AI 结论（可折叠）**双区；矩阵前端实时由 requirements × test_cases 计算（B7 引擎同口径：requirement_id 关联，result 空=未执行），行内驳回复用 Workflow 面板的 reject 端点。【我的推断】（矩阵前端计算的口径与 engine.go b7Acceptance 一致，二者不会漂移——都读同一对表）

**布局**

```
验收报告（B7）
┌ 需求 12 · 已覆盖 10 · 未覆盖 2 · 用例结果 通过 18 / 失败 3 / 未执行 2 ┐   ← 统计条（badge 组）
| 需求条目                    | 用例与结果                                | 覆盖状态 |
| 用户登录（歧义⚠）          | [登录成功·通过] [密码错误提示·失败]        | 覆盖     |
| 余额查询                    | （无关联用例）                            | 未覆盖 ⚠ |
| 对账单导出                  | [导出 CSV·通过] [大文件导出·未执行]        | 覆盖     |
…
[驳回至 B6（重新生成用例）]                              [通过验收（B7 审批）→]
▸ AI 结论与风险（LLM 摘要，artifacts.acceptance）          ← collapse 折叠，无则隐藏
```

**交互规格**
- 行高亮：未覆盖行 `bg-warning/10`；有失败用例的行 `bg-error/5` + 失败 chip 红底。用例 chip = `badge badge-sm`（通过 success/失败 error/未执行 ghost），chip 文本「{用例标题}·{结果}」，title 显示 env_runtime。
- 「通过验收」：仅当存在 B7 节点 `waiting_gate` 的 run 时可用；点击直接 POST approve（gate「通过」不加确认——与 FeatureDetail decide() 现有约定一致）；成功 toast「B7 验收已通过，进入 B8 发布文档」+ `refreshAfterOp()`。
- 「驳回至 B6」：`promptDialog('驳回意见（必填）', '驳回验收至 B6', '', true)`（复用基座，danger 语义由文案承担）→ POST reject `reject_target:'B6'` → toast「已驳回至 B6：workflow 将重新生成测试用例」+ `refreshAfterOp()`。按钮不可用条件：无 waiting_gate 的 B7 run → disabled + `title="B7 未处于等待审批状态"`。
- 矩阵与 Workflow 面板联动：任一动作后整页 `load()`（现有函数）刷新 requirements/cases/nodes。
- 空态：无需求条目 →「B1 尚未产出需求条目」；有用例无结果 → 全部 chip 灰（未执行）。

**边缘场景**：requirements 与 test_cases 竞态（正在跑 B6）→ 矩阵显示当前快照即可（轮询刷新由 Workflow 面板的 pollOnce 触发 load 时机统一）；acceptance 文本为 LLM 前 markdown 原文 → 折叠区按 `whitespace-pre-wrap` 展示，不渲染 markdown（零依赖）。

---

### C2（PM-P1-2）用例编辑弹窗 + 手动新建挂需求条目

**选型结论**：抽共享组件 `web/src/ui/TestCaseDialog.vue`（新建/编辑双态），TestCases 列表与 FeatureDetail cases tab 共用；feature 必选下拉 + requirement 可选下拉（数据 `/features` 与 `/features/:id/requirements`，均已存在）；消灭 `feature_id: 1` 硬编码（随 §A3）。【已验证惯例】

**组件契约**：props `{ open, caseId?: number|null, presetFeatureId?: number }`；emits `{ close, saved }`。内部 AppModal + useForm（§A3）。

**表单**
- Feature：select 必选（编辑态锁定并显示为只读文本「所属功能：#12 标题」）；变更 feature 时清空 requirement 选择。
- 需求条目：select 可空（首项「（不挂需求条目）」）；option 文本 `{标题}`，有歧义追加「⚠」+ title 显示歧义内容；仅列所选 feature 的条目。
- 标题*、前置条件、步骤、预期结果：textarea；执行环境 env_runtime：编辑态只读展示（B6 生成时标注），新建态隐藏（后端落空）。
- 提交：新建 `POST /test-cases`（body 含 requirement_id）；编辑 `PUT /test-cases/:id`（与现 saveCaseResult 同端点）。

**流程**：TestCases 列表行操作改「编辑 | 通过 | 失败 | 更多▾（删除）」；FeatureDetail cases tab 行加「编辑」，tab 头加「新建用例」（presetFeatureId=当前 feature，保存后 load()）。

**文案**：成功「用例已保存」/「用例已创建」；requirement 为空的 help「不挂需求条目的用例不计入 B7 覆盖矩阵」。

---

### C3（PM-P1-3）Dashboard「待我确认的审批」

**端点形状（已实测）**：`GET /api/gates/pending` → `[{ run_id, node_id, step, title, gate_role, feature_id, feature_title, repos: string[], waiting_seconds }]`；服务端已按 `gateRoleAllowed`（用户组 ∩ gate_role，admin 全见）过滤；主动暂停的 run 不进待办（store 侧过滤）。

**选型结论**：Dashboard onboarding 卡之下插入「待我确认的审批」卡；`usePolling(fetchPending, { interval: 30000 })` 低频轮询（页面常驻，可见性感知与退避由基座承担）；零待办时整卡不渲染（零噪音）。【我的推断】（30s 对「等待审批」粒度足够，且 usePolling 降级条模板已有）

**卡片规格**
- 标题行：「待我确认的审批（{n}）」+ 右侧小字「每 30 秒自动刷新」；`degraded` 时追加「待办刷新暂不可用，显示上次结果」（复用基座降级条样式，compact）。
- 行结构：`[{gate_role} badge] {feature_title}（link → /features/{feature_id}?run={run_id}）· {node_id} {title} · repo chips（≤2 +n）· 已等待 {等待时长}`；行右侧主 CTA「去处理」（同 link）。
- 等待时长格式化（format.ts）：`<60s`「刚刚 / {n} 秒」；`<60m`「{n} 分钟」；`<24h`「{n} 小时」；`≥24h`「{n} 天」+ 文本转 `text-error`（超时警示不靠背景色，文本+颜色双通道）。
- 排序沿用服务端（等待最久在前）；`?run=` 参数由 FeatureDetail onMounted 消费：设 `activeRun` 并滚动到 Workflow 卡（P1-7 联动）。
- 空态：不渲染（无卡）；首载中：与页面其余骨架一起（PageSkeleton 不必单列，卡片数据在 30s 内到达即可，首次随 useAsyncPage 之外的独立 useAsyncPage 拉取）。

**实现契约**：`useAsyncPage(fetchPending)`（四态：pending 卡自身只消费 data/loading；error 静默——Dashboard 主区已有 ErrorState，待办卡失败只隐藏，不重复报错）+ `usePolling(() => reload(), { interval: 30000 })`（请求 `_silent`）。

**边缘场景**：用户在详情页处理完 gate → 30s 内 Dashboard 轮询自动收敛；多组用户（如 admin 属全部组）→ 服务端已聚合，卡内可按 gate_role 分组小标题（n>5 时）。

---

## D. FeatureDetail 暂停/恢复操作组 + paused 文案

**端点**：`POST /runs/:id/pause`（仅 running/waiting_gate 可暂停，状态不符 400；节点状态不动，resume 从原 gate/断点继续）｜`POST /runs/:id/resume`（Engine.Resume）。权限均为 `feature:write`。

**选型结论**：操作按钮放 Workflow 卡 activeRun 面板标题行右侧（与「自动刷新」toggle 同排，`ml-auto` 组内）；**暂停不加确认**（可逆操作，控制感来自立即可恢复的「恢复」按钮）【已验证惯例】；paused 以状态条 + badge 双呈现；轮询联动复用现有 `syncPolling`（paused 不在 `['running','waiting_gate']`，轮询自然停止，resume 后 `polling.tick()`）。【已验证惯例】（仓库内既有状态机）

**状态与文案**

| run.status | 可见按钮 | 点击行为 | toast |
|---|---|---|---|
| running / waiting_gate | 「暂停」（btn-warning btn-sm） | POST pause → `refreshAfterOp()` | 「Run #{id} 已暂停，可随时恢复」 |
| paused | 「恢复」（btn-sm btn-primary） | POST resume → `refreshAfterOp()` + polling.start() | 「Run #{id} 已恢复，从断点继续」 |
| done/failed/rejected | 无（终态） | — | — |

- paused 呈现：① run 菜单列表项尾 badge「已暂停」（labels.runStatusNames）；② 节点面板顶部 `alert alert-warning`：「Run #{id} 已手动暂停：节点进度保留，恢复后从断点继续。暂停期间不进入任何人的待审批列表。」；③ 步骤条当前节点 `step-warning`（PipelineDetail.stageClass paused 分支的既成模式）。
- 防重入：`pausing/resuming` 合一 `acting` ref（Pipelines.vue 同名模式），动作期间两按钮 disabled。
- 失败：400（状态不符，如他端已暂停）→ 拦截器 toast errMsg + `refreshAfterOp()` 纠正本地状态。
- 「启动 Workflow」按钮 disabled 条件维持 `running/waiting_gate`（paused run 存在时允许另起新 run——多 run 并存是现有语义，历史 run 留存）。【我的推断】

**微交互**：暂停点击 → 按钮 150ms 内 spinner（即时反馈）→ 成功后按钮组切换为「恢复」（200ms ease-out 交叉）。

---

## E. 勘误落地 + agent 视图一致性 + 新端点接入

### E1 报告勘误（已完成）

`docs/reports/uiux-review.md` P1-1 节已加勘误注：结论失效（E 层路由与四视图已落地），P1-1 重定义为「agent 视图接入新基座的一致性改造」，指向本规格 §E2。

### E2（P1-1 重定义）agent 四视图接入新基座

| 视图 | 现状 | 改造 |
|---|---|---|
| Pipelines.vue | 裸 onMounted + 手写 loading/空卡/表格过滤 | `useAsyncPage`（`_silent`）+ DataTable（searchable + `#empty` 引导卡文案迁移 + 分页）+ 状态映射换 labels.pipelineStatusNames；汇总四卡保持 |
| PipelinesNew.vue | 分步表单已有步骤条/门禁/409 内联（质量高） | 确认 modal → AppModal；字段级校验接 useForm（nextHint 逻辑保留为流程闸）；`features` 拉取失败 → 步骤 1 内联 ErrorState（retry 只重拉 features） |
| PipelineDetail.vue | 自写 initialLoad（转圈）+ 自写轮询（5s/30s hidden + 增量日志游标） | 首载接 `useAsyncPage`（detail 骨架 / ErrorState / 404 NotFoundState）；轮询替换为 `usePolling`（fn 内保留 fetchPipe + fetchLogs 双任务与 seq 游标；`interrupted` → `degraded`，复用基座语义）；STATUS 常量 → labels；「实时」指示 = `polling.active`。**日志渲染（跟随/折叠/RENDER_CAP）保留在页面内不抽组件**——当前唯一消费方，抽取是过度抽象【我的推断】 |
| settings/Plugins.vue | 裸加载 + 3 处 daisyUI 4 loading 写法 | 四态接入（table 骨架）+ loading 写法修复（§E3）+ 空态走新空态文案式 |

SSE 迁移不在本期（sse.ts 预留注释已声明前提：状态反应收敛到 onNodeChanged 类回调——FeatureDetail 已满足，PipelineDetail 待状态机收敛后再迁）。

### E3 daisyUI 4 `:class="{loading}"` 残留清理（v5 写法）+ Probes 新探测项

**全仓残留清单（实测 8 处，任务点名的 Login/Probes 之外一并清理）**：v5 中 `.loading` 不再是按钮修饰类，改为「`disabled` + 内嵌 `<span class="loading loading-spinner loading-sm"></span>`」（站内 FeatureDetail.vue:36 已是正确范式）。

| 文件:行 | 按钮 | 改法 |
|---|---|---|
| Login.vue:10 | 登录 | `:disabled="loading"` + spinner span |
| Probes.vue:19 | 重新探测 | 同上；并接 useLongTask（「探测运行环境」label，§A5） |
| PipelinesNew.vue:158 | 确认下发 | 同上（disabled 已有 creating 条件，补 spinner） |
| Chat.vue:58 | 发送 | 同上 |
| Integrations.vue:32 | 测试连接 | 同上 |
| Plugins.vue:80 / 164 / 184 | 刷新目录 / 添加 / 确认安装 | 同上 |

**Probes.vue 顺带改造（新探测项 + 基座）**
- 探测开关 `probeOptions` 增：`{ key:'claude', name:'Claude CLI（agent 执行器）' }`、`{ key:'codex', name:'Codex CLI（agent 执行器）' }`（后端 probe.go init 已注册 `claude`/`codex`，`--version` 在位探测，缺席不算错误）。
- 页面接入四态：`useAsyncPage`（/probes + /settings 并拉，`_silent`）+ PageSkeleton(table) + ErrorState(retry)；探测项列表空态「还没有探测记录——[重新探测]」。
- kind/名称展示：名称列直接展示 `row.name`（探测结果自带可读名）；说明文案更新：「只读探测宿主机工具链（uv / python3 / JAVA_HOME / agent CLI：claude、codex），结果进 feature 上下文」。
- 结果表无变化（version/path/discovered_at 列保留）。

### E4 Templates 版本化 UI（PUT/GET /templates/:id + run pin 展示）

**后端语义（已实测）**：`PUT /templates/:id`——内容变更产生**新版本**（历史不可变）；内容不变仅更新元数据（name/is_default/rollout，未携带保持现值），响应回显生效行（含新版本号）。`GET /templates/:id` 单行详情。run 的 `template_versions` JSON `{kind:{name,version}}`（CreateRun 冻结默认 pin，`POST /features/:id/runs` 可覆盖指定）。

**选型结论**：Templates 列表行增「编辑」入口（GET 回填 → PUT 保存）；保存 toast 区分「新版本 / 仅元数据」；run pin 本期只做**展示**（FeatureDetail run 菜单 title + 步骤面板），不做启动时的 pin 覆盖选择 UI（后端能力在，出口留待下一轮）。【我的推断】（控制范围；编辑与展示已闭环「版本可回溯」价值）

**规格**
- 编辑 modal（AppModal + useForm）：名称*、类型（编辑态锁定）、内容*（textarea 等宽）、设为默认、灰度 0-100。警示区（内容 textarea 上方）：「修改内容保存后将生成新版本 v{n+1}，历史版本不可修改；仅调整默认 / 灰度不会升版本。」
- 保存结果：内容变更 →「模板 {name} 已保存为新版本 v{n}」；仅元数据 →「模板设置已更新（版本不变 v{n}）」；列表 reload。
- 列表呈现：同名多版本天然多行（Template 每版本一行）——加列内「默认」badge 不变；预览保留。
- run pin 展示：FeatureDetail Workflow 区 run 菜单项 `:title` = 解析 `run.template_versions` 后的「模板 pin：spec@v2 · plan@v1 · …」（JSON 解析失败静默省略）；activeRun 面板标题行旁加 `badge-ghost badge-xs`「spec@v2」（仅展示当前 run 的 spec pin，plan 等在 title 全量）。

### E5 Audit keyset 向前翻页（GET /audit?before_id=）

**后端语义（已实测）**：`before_id>0` → 仅取 `id < before_id` 批次；Limit 上限 500，handler 固定 300。与无参调用完全兼容。

**选型结论**：渐进增强——现有客户端筛选/分页不动，cap 提示条（Audit.vue:4-6「即将上线」）替换为「加载更早的记录」按钮，keyset 追加批次 unshift。【我的推断】（保持 DataTable 客户端分页心智，append 模式不破坏筛选）

**规格**
- 状态：`data` 保持首拉 300 条数组；`older: AuditLog[]`、`loadingOlder`、`reachedEnd`。「加载更早」→ `GET /audit?before_id={已加载最小 id}`（`_silent`）→ 结果 unshift 进列表 → 空批次 `reachedEnd=true`。
- 按钮态：默认「加载更早的记录」；loading → spinner + 「加载中…」；reachedEnd → disabled「已加载全部记录」；失败 → toast + 按钮恢复。
- 筛选作用域提示：筛选栏尾部小字「筛选作用于已加载的 {n} 条」。
- 边缘：加载更早后「清除筛选」不重置已加载数据；before_id 始终取「当前列表最小 id」（含 older）。

---

## 7. 实施批次建议与验收清单

| 批次 | 内容 | 依赖 |
|---|---|---|
| 1（纯地基） | AppModal/useForm/useLongTask/diff.ts/DiffView/jump.ts/labels 扩展/format.ts；B3 toast 增强；E3 loading 写法清理 | 无 |
| 2（术语与表单） | A4 术语替换全站；A3 表单逐页接入（Repos→Templates→TestCases→Sprints/Projects→Databases→APIs）；B5 日期；B1（随各页 modal 替换同步做） | 批次 1 |
| 3（结构项） | A1 挂靠收敛（useGroupAttach + 两页改造）；A2 diff 视图；A6 跳转 + DataTable highlightId；C2 TestCaseDialog | 批次 1 |
| 4（后端新端点接入） | D 暂停/恢复；C3 Dashboard 待办卡；E4 Templates 版本化；E5 Audit keyset | 后端已就绪 |
| 5（agent 一致性 + 收尾） | E2 四视图接基座；B2 RBAC 菜单；B4 badge 降噪；B6 空态补齐（Databases/Releases/Probes 接 DataTable）；B7 Chat；B8 密度 | 批次 1-2 |

**验收清单（抽样）**
- [ ] 全站 grep `:class="{ loading` = 0；grep 裸状态英文 badge（`{{ row.state }}` / `{{ n.status }}`）= 0。
- [ ] 任一 modal：Tab 困住、Esc 关闭、关闭后焦点回触发按钮。
- [ ] `/apis?group=12` 直达选中；`/features/3?run=9` 直达 activeRun。
- [ ] 暂停 → 轮询停、待办卡该 gate 消失；恢复 → 断点继续 toast。
- [ ] B7 矩阵：删掉某 requirement 的全部用例后行变未覆盖高亮；驳回走 B6 后 Workflow 面板 B6 节点重跑。
- [ ] prefers-reduced-motion 下无脉冲动画；`(hover:none)` 下行内按钮热区 ≥44px。
- [ ] Audit 连点「加载更早」3 次无重复行（id 去重断言）。
