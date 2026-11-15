# Batch 3 Appendix — Task E: FeatureDetail.vue 12-step split (architect proposal, verbatim)

## 0. 基线事实

- `web/src/views/FeatureDetail.vue`：1936 行（template 1-834 / script 836-1936）。tabs 数组 **9 个 tab**（spec/sysreq/plan/exploration/acceptance/cases/releases/records/exec）；**AppModal 7 个**（prdDlg/reqDlg/repoDlg/relDlg/impactDlg/declareDlg/sysreqDlg），另有 TestCaseDialog 与 ArchiveRecordModal（已拆）；api 调用 **41 处**（去重约 33 端点）。
- 样板：`views/features/ArchiveTab.vue`（props `{ featureId }` + emit `open` + 自取数 + 组件内四态）与 `ArchiveRecordModal.vue`（props `{open, featureId, record}` + emit `close`）。
- vitest coverage include 含 `src/views/features/**` + `src/ui/labels.ts`，thresholds 70——**拆出的每个新文件自动进入覆盖率门槛，必须同 commit 携带单测**（ArchiveTab 先例）。
- e2e 安全网：feature-detail.spec / feature-archive.spec / system-requirements.spec / workflow-pause.spec / confirm-dialog.spec / perception.spec。

## 1. 结构剖面

| 区块 | 行范围 | 内容 | 耦合度 |
|---|---|---|---|
| 页面四态 + 面包屑 | 1-22 | useAsyncPage 契约 | 低 |
| 头卡（link chain/微服务声明/动作条） | 23-100 | feature、sprintPick、microRepos、advance、declare | 中 |
| Workflow 卡 | 102-198 | runs/nodes 轮询、pause/resume/decide/rerun/branch、pins | 高 |
| Requirements 表 | 200-224 | requirements CRUD 前置 | 中 |
| Artifacts 卡 tablist + 各 tab | 226-667 | 9 tab（records 已拆） | 高 |
| 7 个 AppModal + 2 共享 dialog | 670-833 | 各自表单态 | 低-中 |
| script：页面加载（8 并发+nodes 扇出） | 1096-1145 | useAsyncPage + applyPage | 核心 |
| script：spec 分组/compare、acceptance 矩阵、sysreq 分组、exec 轮询、workflow 轮询、深链 `?run=`/`?tab&sr=` | 928-1050, 1159-1935 | | |

**拆分必须保形的隐式契约**：
- `applyPage`（1122-1145）一次写 8 个共享 ref 并调 `consumePendingRun/consumePendingSpec`；
- tab 数组顺序 `[...releases, records, exec]` 被 feature-archive E1 方向键断言锁定；
- `?tab=spec&sr=` 深链可能在数据就绪前到达（pendingTab/pendingSpecSR），tab 是 v-if 卸载的，深链消费必须留在 shell 层；
- workflow 轮询终态触发整页 `load()`。

## 2. 设计决策：useFeatureDetail() composable + provide/inject；自包含 tab 走 props/emit

- 页面级共享状态（feature/runs/nodes/requirements/artifacts/specVersions/sysreqs/allRepos/sprints + 权限 + load() + 深链消费）提为 `useFeatureDetail()`，FeatureDetail.vue 实例化一次，`provide/inject` 注入下游（导出 InjectionKey 保类型安全）。
- 自包含数据的 tab（exec、records 已是）按 ArchiveTab 样板 props/emit + 自取数；所有 modal 走 `open` prop + `close/saved` emit。
- 否决纯 props/emit（props 面宽、机械搬移最易漏传）与 Pinia store（页面态随路由参数生命周期，需手动重置，无先例）。
- 代价：tab 组件单测需 `global.provide` 注入 ctx。

## 3. 目标文件清单

```
src/api/features.ts                          新增  域 api（对齐 api/pipelines.ts）
src/views/features/useFeatureDetail.ts       新增  页面态 composable + FeatureDetailCtx + InjectionKey
src/views/features/useWorkflowRuns.ts        新增  轮询/动作层 composable（依赖 ctx）
src/views/features/tabs/{SpecTab,SysreqTab,PlanTab,ExplorationTab,AcceptanceTab,CasesTab,ReleasesTab,ExecTab}.vue
src/views/features/modals/{PrdModal,ReqModal,ReposModal,ReleaseModal,ImpactModal,DeclareModal}.vue
src/views/features/FeatureHeaderCard.vue     新增（头卡）
src/views/features/WorkflowCard.vue          新增（runs 菜单+节点 stepper）
src/views/features/tabs/__tests__/*.spec.ts  新增  每个 tab/modal 同 commit 落单测
src/views/FeatureDetail.vue                  收敛至 ~400 行 shell
```

## 4. 接口签名（要点）

**api/features.ts**（41 处调用收敛；snake_case 直通）：
`getFeature/updateFeature/advanceFeature/uploadPrd/listFeatureRepos/replaceFeatureRepos/listFeatureRuns/createFeatureRun/getRunNodes/pauseRun/resumeRun/approveNode/rejectNode/rerunNode/branchNode/listRequirements/updateRequirement/deleteRequirement/replaceRequirementRepos/getArtifacts/listSpecVersions/saveSpec/savePlan/listFeatureSysreqs/createSysreq/updateSysreq/deleteSysreq/generateDefaultSysreqs/updateRelease/archiveRelease/updateTestCaseResult/graphImpact/listSprints/listReposForLink`
（exec tab 的 GET /pipelines 改用 api/pipelines.ts 的 listPipelines——需扩为 `listPipelines(opts?)`，对齐 getPipeline(id, silent) 先例；`.catch(() => ({ data: null }))` 降级语义留 composable 调用侧。）

**useFeatureDetail.ts**：
```ts
export interface FeatureDetailCtx {
  fid: ComputedRef<string>
  feature: Ref<any>; runs: Ref<any[]>; nodes: Ref<Record<number, any[]>>
  requirements: Ref<any[]>; artifacts: Ref<any>; specVersions: Ref<any[]>
  sysreqs: Ref<any[]>; allRepos: Ref<any[]>; sprints: Ref<any[]>
  canWrite: ComputedRef<boolean>; canConfirm: ComputedRef<boolean>; canTestCase: ComputedRef<boolean>
  deniedText: string; confirmDeniedText: string; caseDeniedText: string
  loading: Ref<boolean>; error: Ref<any>; notFound: Ref<boolean>
  load: () => Promise<void>
  tab: Ref<string>; tabs: typeof TABS
  specGroupSR: Ref<number>; specViewVer: Ref<number | null>; specView: Ref<string>  // deep-link state
  syncSpecView(): void
}
export const FeatureDetailKey: InjectionKey<FeatureDetailCtx>
export function useFeatureDetail(): FeatureDetailCtx  // owns useAsyncPage + applyPage + deep-link consumption
```

**useWorkflowRuns.ts**：`useWorkflowRuns(ctx)` → `{ activeRun, activeRunRow, acting, degraded, autoRefresh, pauseRun, resumeRun, startRun, decide, rerun, branch, refreshAfterOp, stepClass, nodesBefore, tplPinsTitle, activeSpecPin }`；轮询 diff→toast、notifyGate、document.title 前缀 watch 一并入此层。

**Tab 组件**：注入式 `AcceptanceTab/SysreqTab/SpecTab/PlanTab`（inject(FeatureDetailKey)，变更后 ctx.load()）；props 式 `ExecTab`（`defineProps<{ featureId: number|string }>()` 自取数+自有 5s 轮询，usePolling 的 onUnmounted stop 随 tab 卸载，`:key="fid"` 挂载覆盖 fid-watch 重置）、`ReleasesTab`（props { releases, archiving } emit reload）。

**Modal 组件**：props `{ open, featureId, row?, allRepos? }`，emit `close/saved`；PrdModal 内保留 useLongTask；SysreqModal 内保留 useForm。

## 5. 拆分顺序（每步独立提交 + 回归点；门禁 = typecheck + unit + 目标 e2e，里程碑跑全量）

| 步 | 内容 | 回归点 |
|---|---|---|
| 0 | 基线：全量 e2e + coverage 存档 | 118+1skip 确认 |
| 1 | api/features.ts，41 处改引（纯机械） | FeatureDetail.spec（mock api/http 不变仍命中）+ e2e feature-detail + confirm-dialog |
| 2 | 提取 useFeatureDetail（加载/applyPage/共享 ref/权限/深链消费），模板零改动 | 同上 + feature-archive E1（tab 顺序）+ system-requirements ?tab=sysreq 预选 |
| 3 | ExecTab（自包含 props 式） | e2e system-requirements 执行 tab（空态+新建入口）；单测覆盖 error/retry（coverage gate） |
| 4 | ExplorationTab + CasesTab（saveCaseResult 移入，TestCaseDialog 随迁） | 单测：result select disabled（canTestCase）、saved→ctx.load() |
| 5 | ReleasesTab + ReleaseModal | e2e feature-archive E1（ArrowLeft 落"发布单"原位）；单测 archive 危险确认流 |
| 6 | AcceptanceTab（matrixSharded/shardRows/reqSummary/legacyMatrix/resultCount/b7GateRun/approveB7/rejectB7 整体迁移） | 单测分片矩阵 fixture、legacy 回退、B7 禁用态；**全量 e2e** |
| 7 | SysreqTab + SysreqModal | e2e system-requests 行点击 ?tab=sysreq + aria-selected；单测 useForm 必填、空态 |
| 8 | PlanTab（editingPlan/planDraft/dirty guard/planShardSR/planShards——依赖 ctx 的 runs/nodes） | 单测分片选择写 system_requirement_id、dirty discard |
| 9 | SpecTab（分组/版本/compare/diff/editing——最后拆：深链+sysreq 芯片跳转） | 单测组切换 dirty 拦截、compare 默认 base/target、legacyReadonly；补 spec tab e2e（现无覆盖）；**全量 e2e** |
| 10 | Requirements 卡 + PrdModal/ReqModal/ReposModal/ImpactModal + FeatureHeaderCard | e2e confirm-dialog（advance 全流程）+ feature-detail（面包屑/NotFound）；单测 rbac disabled |
| 11 | WorkflowCard + useWorkflowRuns（轮询 diff/toast/Notification/pause/resume/decide/rerun/branch/pins） | e2e workflow-pause（三重呈现）；单测 onNodeChanged/onRunChanged diff 纯逻辑 |
| 12 | 清理：FeatureDetail.vue 收敛 shell；删死代码 | **全量 e2e + coverage 70 达标** |

## 6. 风险与回退

1. **模板搬移选择器漂移**：搬移=字节级复制，禁"顺手改样式"；每步跑对应 e2e；单 commit revert。
2. **coverage include 自动纳入新文件**：组件与 spec 同 commit。
3. **深链/tab 顺序/轮询生命周期**：tab 数组与 `?run=`/`?tab&sr=` 消费永久留 shell（步骤 2 固化）；exec 轮询靠 mount/unmount 替代 tab-watch。
4. **FeatureDetail.spec.ts 全页 mount 变重**：保持 records-tab 冒烟定位不动，交互断言下沉各 tab 独立 spec。

## 7. 工作量

约 **9-11 人日**（1:0.5 / 2:1 / 3:0.5 / 4:0.5 / 5:0.75 / 6:1 / 7:1 / 8:0.75 / 9:1.5 / 10:1.25 / 11:1.25 / 12:0.5）。步骤 3-5 与 7-8 可并行（本批串行执行——e2e 端口独占）。
