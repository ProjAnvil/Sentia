# API 管理页重写 · 知识库管理化 · 设置「通用」分区 设计文档

| 项 | 值 |
| --- | --- |
| 日期 | 2026-11-13 |
| 状态 | Proposed（待 builder plan 化） |
| 关联 | `docs/specs/2026-11-12-daisyui-component-adoption-spec.md`（组件红线）、i18n spec（2026-11-11）、sidebar IA spec（2026-11-12）、RBAC v2（GET /menus / GET /matrix） |
| 现状实读 | `web/src/views/APIs.vue`（814 行全文）、`web/src/views/KnowledgeBase.vue`（196 行全文）、`web/e2e/{apis,knowledge-base,navigation,sidebar,i18n,org-menuvis}.spec.ts` + `helpers.ts` 逐行 |
| 技术约束 | Vue 3.5 `<script setup lang="ts">`；daisyUI 5.7 + Tailwind 4（join 组件自托管，tailwind#20668）；vue-i18n 全文案走词典禁裸文案；e2e 无 data-testid（role+文本+CSS 类三轨定位）；侧栏主导航结构冻结不动 |

**设计依据说明**：本文涉及的两个外部惯例（settings「General」分区置首、批量导入三步向导 Upload→Preview→Confirm）本轮联网检索被限流（2026-11-18 恢复），未取得实时来源链接；按既有产品知识标注为【已验证惯例】或【我的推断】，不附来源。

---

## 0. 全局红线继承（来自 daisyUI 采用规格 §8，改结构前必读）

1. **e2e 三轨定位锚点不得无声明地破坏**：`.toast`、`[role=alert|status]`、`header span.font-semibold`、`dialog.modal[open]`、`.modal-box`、`input[type="search"]`、`getByRole('navigation',{name:'主导航'})`。
2. **join 自托管**：APIs 页搜索框是 join 消费点，任何 join 结构改动需回归 `web/e2e`（本设计不改 join 结构，仅位移）。
3. **菜单结构冻结**：三块任务均不动 `GET /menus` 驱动的主导航 navItems；C 任务触碰的是 Layout footer（非菜单结构）与 Settings 分区子导航（独立体系），允许改但需同步 e2e（见 §G）。
4. **i18n 单源**：新增文案全部进 `web/src/i18n/{zh-CN,en-US}.ts` 词典（新增键清单见 §H）；语言名「中文 / English」保持 endonym 写法不变。
5. **权限**：沿用 `useAuth().can(action)` + `rbacDeniedText()`；`btn-disabled` 守卫语义保留在 A 页，B 页按产品要求改为**完全不渲染**（v-if）。

---

# A. API 管理页重写（/apis）

## A.1 用户流程

```
首次进入 ──┬─ 无任何分组 ──────► 全页空态（双入口）
           │                     ├─[新建分组]──► GroupModal ──保存──► 进入列表态
           │                     └─[导入文件]──► ImportModal（后端自动建组）──► 进入列表态
           │
           └─ 有分组 ───────────► 列表态（aside 选组 + 表格）
                                     ├─ 跨组搜索（防抖 300ms，GET /knot/apis?keyword=）──清空──► 回当前组视图
                                     ├─ 新建接口 ──► ApiFormModal（组为显式必选下拉，不依赖当前选中组）
                                     ├─ 行内 改/复制/删（confirmDialog 删除确认）
                                     ├─ 导入 ──► ImportModal 两步向导（见 A.6 状态机）
                                     └─ 导出 ──► ExportModal（范围 radio + 格式 select，逻辑不变）
```

核心变化（对比现状 814 行）：
- **删除「无分组强制引导」单按钮态**（`apis.emptyGroupsTitle/Desc` + 仅一个建组按钮）：替换为双入口空态，导入与建组平级【产品要求】。
- **导入升为一等公民**：工具栏位次提前（新建接口 → **导入** → 新建分组 → 导出）；导入 modal 从「上传 + 一段预览文字」升级为两步向导（选择文件 → dryRun 预览确认），dryRun 契约不变（FormData: `file` + `dryRun=true` → `POST /knot/import`，响应 `{format, groupsCreated, groupsMerged, apisImported, parametersImported, warnings[]}`——字段名实读自现 `importPreview` 用法）。
- **单文件拆子组件**，行为契约不变（全部端点、`?group=` 深链、`_skipProject` 例外、orphan 汇总条、attach 对称差写回）。

## A.2 信息架构与线框

### 线框 A-1：空态（0 分组，替换现有强制引导）

```
┌──────────────────────────────────────────────────────────────────┐
│  (整个内容区一张卡；工具栏与 aside 不渲染，避免死 UI)                        │
│                                                                  │
│                    [icon: package-open  36px  opacity-40]        │
│                    还没有 API 分组                                 │
│                    手动创建分组，或直接导入文件——导入会按文件内容                │
│                    自动创建分组并挂入接口                              │
│                                                                  │
│              [ + 新建分组 ](btn-primary)   [ ↑ 导入文件 ](btn-outline)│
│                                                                  │
└──────────────────────────────────────────────────────────────────┘
```

- 双入口平级；「导入文件」为 outline 而非 primary：空态下两个行动点权重通过主次按钮区分，导入文件文案比「导入」更明确（空态与工具栏不同时存在，不与 e2e 的 `name:'导入'` 唯一性冲突，见 §G）。
- 「导入会自动创建分组」是打消「必须先懂分组概念」的关键说明句【我的推断】。

### 线框 A-2：列表态（结构保形：e2e 锚点逐一保留）

```
┌──────────────┬───────────────────────────────────────────────────┐
│ aside (card) │ 工具栏: ┌─────────────────────────────┐             │
│ w-56 shrink-0│        │ [搜索名称/路径（全部分组）  ]│(+spinner)   │
│              │        └─────────────────────────────┘ join        │
│ 分组   [+新建]│ [＋新建接口](primary) [↑导入](outline)              │
│ ┌──────────┐ │ [▤新建分组](outline)            [导出](ghost)       │
│ │core-bank▉│ │───────────────────────────────────────────────────│
│ │ ▣payment │ │  (搜索态) 搜索「kw」共 N 条 [仅显示前 100 条] {清空} │
│ │  [改][挂][删]│ ┌─────────────────────────────────────────────┐   │
│ │order-svc │ │ │ ☑│名称│类型│方法/路径│(组)│备注│   操作        │   │
│ │  ⚠未挂靠  │ │ │─┼──┼──┼───────┼───┼──┼───────────│   │
│ └──────────┘ │ │ ☑│… │HTTP│GET /…│…  │… │ 编辑 复制 删除│   │
│ (hover 行:    │ │  │ 该分组还没有接口，点击右上角「新建接口」添加    │   │
│  挂靠/改名/删) │ └─────────────────────────────────────────────┘   │
│ ┌──────────┐ │   table table-zebra（checkbox 首列 → tbody 第 2 列  │
│ │⚠ n 个分组  │ │   为实体列，是 helpers.tableRows 的定位依据）        │
│ │未挂靠代码库 │ │                                                   │
│ └──────────┘ │                                                   │
└──────────────┴───────────────────────────────────────────────────┘
  选中项保留 bg-primary/10；repo badge ≤2 + "+n"；orphan badge warning/error 闪红
```

**保形契约**（`apis.spec.ts` / `navigation.spec.ts` 实锚，结构层不得变）：
`aside ul li` 层级、选中 class `bg-primary/10`、搜索 placeholder「搜索名称 / 路径（全部分组）」、搜索通知「搜索「kw」共 N 条」、`table tbody tr` 且 checkbox 在第 1 列、四按钮可访问名「新建接口/新建分组/导入/导出」+ PM 态 `btn-disabled`、空组行文案「该分组还没有接口，点击右上角「新建接口」添加」。

### 线框 A-3：导入向导 · Step 1 选择文件（`dialog.modal[open]`，max-w-3xl）

```
┌ dialog.modal[open] ──────────────────────────────────────────────┐
│ 导入接口                                              [X](Esc 关)  │
│ ● 选择文件 ───────── ○ 预览确认          (steps steps-sm)        │
│                                                                  │
│  [OpenAPI 3.x] [Postman v2.x] [Knot JSON]   ← badge-ghost ×3      │
│  上传 JSON 文件，格式自动识别                                       │
│                                                                  │
│  ┌────────────────────────────────────────────┐                  │
│  │ [选择文件…] knot-openapi.json        (file-input)│             │
│  └────────────────────────────────────────────┘                  │
│  选中文件后：文件名 + 大小（只读回显行，替代感来自 file-input 本身）       │
│                                              [取消] [预览] [导入]   │
└──────────────────────────────────────────────────────────────────┘
```

- 「预览」= dryRun；「导入」= 跳过预览直接提交（现状行为，e2e 断言两按钮在初态同时可见）。
- Step1→Step2 仅经「预览」进入；直接「导入」不经过 Step2（保留快捷路径，等价现状）。

### 线框 A-4：dryRun 预览确认（Step 2）

```
┌ dialog.modal[open] ──────────────────────────────────────────────┐
│ 导入接口                                              [X](Esc 关)  │
│ ✓ 选择文件 ───────── ● 预览确认          (steps steps-sm)        │
│                                                                  │
│  knot-openapi.json · 识别格式 [OpenAPI 3.x](badge-primary)        │
│                                                                  │
│  ┌ stats (stats-vertical lg:stats-horizontal) ─────────────────┐  │
│  │ ┌stat──────┐┌stat──────┐┌stat──────┐┌stat──────┐             │  │
│  │ │新建分组 2  ││合并分组 1  ││导入接口 18 ││导入参数 64 │             │  │
│  │ │stat-title ││stat-title ││stat-title ││stat-title │             │  │
│  │ │stat-value ││stat-value ││stat-value ││stat-value │             │  │
│  │ └──────────┘└──────────┘└──────────┘└──────────┘             │  │
│  └──────────────────────────────────────────────────────────────┘  │
│  ▸ 将合并的分组（与现有同名分组归并）          (collapse collapse-arrow)│
│      └ 展开后：同名分组名单列表（后端扩展字段，缺省时隐藏本块）            │
│  ▸ 新建的分组                                                         │
│      └ 展开后：新建分组名单（同上，渐进增强）                             │
│                                                                  │
│  ┌ alert alert-warning ────────────────────────────────────────┐  │
│  │ ⚠ 3 条警告（不影响导入，落库后无法在预览中逐条撤销）:                 │  │
│  │   · POST /orders/{id} 缺少响应 schema，将按空对象导入             │  │
│  │   · …（warnings[] 原文，服务端产出，不翻译）                        │  │
│  └──────────────────────────────────────────────────────────────┘  │
│  (warnings 为空则整块不渲染——不制造「无警告」噪声)                      │
│                                                                  │
│                              [返回重选] (btn)  [确认导入] (btn-primary)│
└──────────────────────────────────────────────────────────────────┘
```

- 计数四联 `stats`：与 daisyUI 采用规格 §4 P0 已落地的 stats 家族一致，不新手写【已验证惯例】。
- 「diff/明细」受限于后端 payload 目前只有计数 + warnings：明细名单设计为**渐进增强**——后端若扩展 `groupsNew[] / groupsMerged[]` 则渲染 collapse 明细，缺省隐藏，前端不阻塞【我的推断，需后端确认】。
- warnings 是服务端原文（含路径等技术内容），不进 i18n 词典（非 UI 文案）。

### 线框 A-5：导入执行 / 失败态

```
确认导入后（按钮进入 loading，modal 不关）:
   [⟳ 确认导入…]  →  成功: toast「已导入 N 个接口」(role=status) + modal 关闭 + refresh()
                      失败: toast 错误文案 (role=alert)，modal 留在 Step 2
                            footer 变为 [返回重选] [重试导入](btn-primary)
                            （文件与预览结果都保留，重试不要求重新选文件——可恢复性）
格式识别失败（dryRun 即失败）: modal 留在 Step 1 + toast「无法识别文件格式…」
                            文件回显行标红 (text-error)，[预览/导入] 保持可用（换文件即可重试）
```

## A.3 组件拆分树（目录 `web/src/views/apis/`，仿 `views/settings/` 先例）

| 文件 | 职责（唯一） | 行数预算（上限） |
| --- | --- | --- |
| `views/APIs.vue` | 页面编排：useAsyncPage 三联请求、currentId/checkedIds 状态、`?group=` 深链、refresh 编排、向子组件 props/emit 分发 | ≤180 |
| `views/apis/GroupAside.vue` | 分组列表：badge 计数、repo badges ≤2+"+n"、orphan badge/汇总条闪红、hover 行操作；emit `select/create/rename/delete/attach` | ≤160 |
| `views/apis/ApiToolbar.vue` | 搜索 join（v-model:keyword、searching spinner）+ 四按钮（canWrite 守卫透传）；无本地业务 | ≤60 |
| `views/apis/ApiTable.vue` | 表格：checkbox 列、搜索态动态「分组」列 + 跳组、行操作、空组/空搜索行文案 | ≤140 |
| `views/apis/ApiFormModal.vue` | 建/改接口表单：fieldset 体系、校验错误映射、组下拉（建可选/改锁定）、保存编排（POST/PATCH + 两个 PUT parameters） | ≤240 |
| `views/apis/SchemaEditor.vue` | 请求/响应 schema 编辑：P0 平移现有双 textarea；P1 增强为 tabs「结构树 / JSON」双模式（树=嵌套行编辑，JSON=现 textarea，模式切换互转） | P0 ≤90 / P1 ≤200 |
| `views/apis/ImportModal.vue` | 两步导入向导：文件选择、dryRun 调用、预览渲染（stats/collapse/alert）、确认导入、失败重试 | ≤180 |
| `views/apis/ExportModal.vue` | 范围 radio + 格式 select + blob 下载（原逻辑平移） | ≤90 |
| `views/apis/GroupModal.vue` | 建/改名分组：name 校验 + repo 多选 | ≤100 |
| `views/apis/AttachModal.vue` | 挂靠编辑：checkbox 列表 + 对称差进度文案 | ≤80 |
| `ui/knotSchema.ts` | 纯函数迁出：`schemaToNodes / propertyToNode / itemsToNodes / paramsToSchemaText / nodesToSchema / nodeToSchema / isJsonOrEmpty`（配 `ui/__tests__/knotSchema.spec.ts`） | ≤150 |

预算合计约 1300–1400 行 vs 现状 814 行：增量来自拆分必然的组件契约（props/emits/imports 重复）、导入向导两步 UI、P1 树编辑；预算是**上限约束**，等量改写部分（表格/表单/导出）应低于或接近现体积。Schema 转换先迁 `ui/knotSchema.ts`（纯平移 + 单测），是拆分的第一刀、零行为变化。

## A.4 状态矩阵

| 页面状态 | 判定 | 呈现 | 进入/退出 |
| --- | --- | --- | --- |
| loading | useAsyncPage 首载 | `PageSkeleton variant="table"`（现状不变） | 三联 GET resolve → ready/empty/error |
| error | useAsyncPage error | `ErrorState` + 重试（现状不变） | retry → loading |
| empty（0 组） | `!groups.length` | 线框 A-1 双入口卡 | 建组/导入成功 → ready |
| ready（列表态） | 有组 | 线框 A-2；组内 0 接口 → 表格内空组行文案（保留原文案） | 删光分组 → empty |
| search-mode | `keyword !== ''` | 服务端结果 + 动态分组列 + 截断提示 | 清空 → 当前组视图 |
| importing（modal 内） | `importing===true` | 触发按钮 spinner + 禁用其余按钮 | 完成/失败退出 |
| preview（modal 内） | `importPreview!=null` | Step 2 | 返回重选/确认导入退出 |

## A.5 daisyUI 组件选型（类名级）

| 场景 | 组件类 | 说明 |
| --- | --- | --- |
| 空态卡 | `card bg-base-100 shadow-sm` + `card-body` | 与 KB 空态同族 |
| 双入口 | `btn btn-primary` / `btn btn-outline` | 主次分明，每屏一个 primary CTA |
| 搜索 | `join` + `input input-bordered input-sm join-item` | 结构不变（join 自托管红线），仅位移 |
| 工具栏按钮 | `btn btn-primary btn-sm` / `btn-outline` / `btn-ghost` | 守卫用 `btn-disabled` class（e2e 断言） |
| 分组列表 | 手写 `li` + `badge badge-ghost badge-{sm,xs}` + `group-hover` | **保持现状**：`menu` 类会改 DOM 结构，威胁 `aside ul li` 锚点，不用 |
| 表格 | `table table-zebra` | 保持 checkbox 首列 |
| 导入向导步进 | `steps steps-sm` + `step step-primary` | daisyUI 采用规格未淘汰；轻量两步 |
| 预览计数 | `stats` + `stat`/`stat-title`/`stat-value` | §4 P0 家族复用 |
| 预览明细 | `collapse collapse-arrow` + `collapse-title` | 采用规格 §4「APIs 随行 tabs、collapse」明确授权 |
| 警告 | `alert alert-warning` | 文本 + 图标双通道，不只靠颜色 |
| 表单 | `fieldset`/`fieldset-legend`/`input input-bordered`/`select select-bordered`/`textarea`/`file-input` | 与全站一致；错误态 `*-error` + `#err-*` role=alert（e2e 断言 `#err-groupId`） |
| Modal | `AppModal`（`dialog.modal` + `.modal-box`） | 不换壳 |
| Schema 编辑（P1） | `tabs tabs-bordered` + 手写树行 | 采用规格 §4「APIs 随行 tabs」授权 |

## A.6 交互规格

### 状态机（ImportModal，独占式两步）

```
idle ──选文件──► file-picked ──[预览]──► previewing ──200──► previewed
                     │                                          │ │
                     │ [导入]直接提交                            │ │[返回重选]
                     ▼                                          │ ▼
                  importing ◄────[确认导入]──────────────────────┘ idle(保留文件)
                     │  ▲
                 200 │  │失败(重试不换文件)
                     ▼  │
                   done │ importing(failed: footer=重试导入)
```

### 微交互与反馈表

| 元素 | 触发 | 状态变化 | 反馈 | 时长/曲线 |
| --- | --- | --- | --- | --- |
| 分组行 | hover | 背景 base-200，行操作组 `opacity-0→1` | 150ms ease-out（现状保留） | 150ms |
| orphan 汇总条点击 | click | `flashOrphans=true`，aside 滚顶 | badge warning→error 闪红 3s（现状保留） | 3000ms 回落 |
| 搜索输入 | 输入停顿 300ms | searching spinner（join 内 ghost btn） | 行表不动，结果到达后整表替换 | 防抖 300ms |
| 选文件 | change | file-input 显示文件名；Step1 按钮 `disabled→可用` | 即时（原生控件） | 0ms |
| [预览] | click | `previewing`：按钮 spinner，[导入/取消] 禁用 | ≥1s 时 modal-body 顶部 `loading loading-dots`（非阻塞转圈在按钮上，body 用 dots 行） | 即时 spinner |
| 预览到达 | 200 | 切 Step 2，steps 第二节点亮 | 内容 200ms ease-out 淡入；计数 `stat-value` 从 0 滚动到值（`aria-live` 播报摘要一次） | 200ms |
| [确认导入] | click | `importing`：按钮 spinner + 文案「导入中…」 | 完成toast role=status；失败 toast role=alert + footer 出现[重试导入] | 即时 |
| 建组成功 | modal 关闭 | 选中新建组 | toast（attached/unattached 双文案，现状保留） | 即时 |
| 删除接口/分组 | click | confirmDialog 确认后才发请求 | 二次确认（破坏性操作） | — |

### 错误处理 UX
- 错误预防：[预览]/[导入]/[确认导入] 在无文件时 `disabled`；表单必填在提交前禁用路径保持（占位组校验 + `#err-*` 行内提示，不发写请求——e2e 有 mutations 空断言）。
- 错误文案：toast 走 `errMsg(e)` 自然语言（http 拦截器产出），无错误码直出。
- 可恢复性：dryRun 失败不丢弃文件；确认失败保留 Step 2 全部预览供重试；用户随时 Esc/取消退出（AppModal 原生）。

## A.7 现状能力保留对照

| 现状（APIs.vue） | 去向 |
| --- | --- |
| 分组 aside（badges/orphan/闪红/汇总条） | GroupAside.vue，逐行平移 |
| repo 关联 badge（≤2+"+n"）+ 挂靠 modal + 对称差进度 | GroupAside + AttachModal + `useGroupAttach`（不动） |
| 跨组搜索（防抖/截断提示/跳组） | ApiToolbar + ApiTable + `useDebouncedSearch`（不动） |
| 建/改/删/复制接口 | ApiFormModal + 编排层，端点与参数树提交契约不变 |
| 参数树编辑（JSON Schema textarea ↔ ParamNode 互转） | SchemaEditor（P0 平移）+ `ui/knotSchema.ts`；P1 树模式为增量，JSON 模式契约不变 |
| 导入（dryRun 预览）/导出（blob 下载） | ImportModal 升级两步；ExportModal 平移 |
| `?group=` 深链、`_skipProject` 例外、PageSkeleton/ErrorState 四态 | 编排层保留 |

---

# B. 知识库管理化（/knowledge-base）

## B.1 用户流程

```
进入 /knowledge-base（GET /kb，project_id 由全局拦截器注入）
  ├─ 无文档（空态） ──► 现有空态引导（去代码库跑感知索引）【原样保留，e2e 锚点】
  └─ 有文档
       ├─ 只读角色（无 kb:write）──► 浏览：搜索 / repo 列表 / kind tabs / md 渲染（与现状一致）
       └─ kb:write 角色 ──► 浏览 + 管理：
             ├─ 编辑当前文档 ──► md-body 切 textarea ──[保存]/[取消(dirty 确认)]
             ├─ 删除当前文档 ──► confirmDialog ──DELETE──► tabs 重排
             └─ 重新生成（整库四件套）──► confirmDialog（覆盖警告）──► loading──►刷新
```

权限契约：`const canKbWrite = computed(() => auth.can('kb:write'))`；**无权限时管理入口整组 `v-if` 不渲染**（不是 disabled、不是 tooltip 解释）【产品硬性要求】。`kb:write` 为新增矩阵项，依赖后端在 GET /matrix 注册（开发组长/管理员持有），前端先行消费键名。

## B.2 信息架构与线框

### 线框 B-1：管理态全貌（只读态 = 去掉右侧所有管理元素）

```
┌────────────────────────────────────────────────────────────────────┐
│ ┌─────────────┐ ┌────────────────────────────────┐                  │
│ │项目范围      │ │ [搜索知识库            ](searchbox)│ (命中 M / N 个代码库)│
│ │[全部项目 ▾] │ └────────────────────────────────┘                  │
│ └─────────────┘ (select select-sm select-bordered, 读写 useProject   │
│                  store——与 Layout footer 同一状态源，非第二事实源)     │
├──────────────┬─────────────────────────────────────────────────────┤
│ nav          │ ┌─ 文档卡 (card) ─────────────────────────────────┐ │
│ aria-label=  │ │ core-banking · 4 篇      [✎编辑][🗑删除][⟳重新生成]│ │
│ "代码库列表"  │ │                          (canKbWrite 才渲染这一簇) │ │
│ (menu)       │ │ [README][SUMMARY][ARCHITECTURE][FILE_INDEX]      │ │
│              │ │  tabs tabs-bordered · role=tablist "文档类型"      │ │
│ ▾ Jiade 银行…│ │ ┌────────────────────────────────────────────┐   │ │
│   ● core-bank│ │ │ .md-body（markdown 渲染，class 不变）        │   │ │
│     (menu-   │ │ │                                          │   │ │
│      active) │ │ └────────────────────────────────────────────┘   │ │
│   ● payment  │ └────────────────────────────────────────────────┘ │
│ ▸ 风控平台    │                                                     │
│ (项目分组头 = │                                                     │
│  li.menu-title│                                                     │
│  非 button—— │                                                     │
│  不扰 e2e 的  │                                                     │
│  button 计数) │                                                     │
└──────────────┴─────────────────────────────────────────────────────┘
```

- **项目维度**：repo 列表按项目分组仅当「全部项目」时呈现；分组头是 `li.menu-title`（纯文本），repo 项仍是 `button`（`menu-active` 锚点保留）。项目名映射来自 `GET /repos`（`_skipProject`，响应带 `project_id/project_name`——实读 Repos.vue 用法）与 `/kb` 聚合按 `repo_id` join【我的推断，前端可独立完成，不改 /kb 契约】。
- **页内项目选择器**：读写同一 `useProject` store；切换即全局切换（URL `?project=` 由现有机制写回）。放置理由：知识库「按项目→repo」的心智在页内闭环，用户不必回侧栏【我的推断】。

### 线框 B-2：编辑态（同一张卡就地切换，不开新 modal）

```
┌─ 文档卡 ──────────────────────────────────────────────────────┐
│ core-banking · 4 篇                        [取消编辑] [保存 ⏎]  │
│ [README][SUMMARY]… （tabs 保持可切；切换前若 dirty → confirmDialog）│
│ ┌──────────────────────────────────────────────────────────┐   │
│ │ textarea textarea-bordered font-mono text-xs w-full       │   │
│ │ min-h-[40vh]（Markdown 源文，制表符保留）                    │   │
│ └──────────────────────────────────────────────────────────┘   │
│ 保存中: [⟳ 保存…]（按钮 spinner，卡体不遮罩）                      │
└──────────────────────────────────────────────────────────────┘
```

### 线框 B-3：删除 / 重新生成确认（复用全局 confirmDialog）

```
删除:  「删除 core-banking 的 ARCHITECTURE 文档？删除后需重新生成才能恢复。」
       [取消] [删除](confirm 主按钮)
重新生成: 「对 core-banking 重新执行感知索引？将覆盖该库现有 4 篇文档，
          包括手动编辑过的内容。」                    [取消] [重新生成]
```

## B.3 只读态 vs 管理态差异

| 维度 | 只读（无 kb:write） | 管理（kb:write） |
| --- | --- | --- |
| 文档卡 header | repo 名 + 计数 | + 操作簇 [编辑][删除][重新生成]（icon+文本 `btn btn-ghost btn-xs`，P1 tooltip 规格包裹） |
| md-body | 只读渲染 | 可进入编辑态（textarea 就地替换） |
| kind tabs | 浏览切换 | 同左 + dirty 切换守卫 |
| DOM | 管理元素**不存在**于 DOM（v-if） | 渲染 |
| 搜索/空态/骨架 | 两态完全一致 | 同左 |

## B.4 管理操作契约与后端缺口

| 操作 | 前端行为 | API 契约 | 缺口标注 |
| --- | --- | --- | --- |
| 编辑 | textarea + [保存]；成功 toast + 回渲染态；失败 toast + 留编辑态（内容不丢） | `PUT /kb/:docId {content}` | **后端新增**（含 kb:write 鉴权） |
| 删除 | confirmDialog（B-3 文案）→ 成功 toast → 本地 docs 剔除；若当前 kind 被删光，tabs 回退剩余首个 kind（无文档则回空态） | `DELETE /kb/:docId` | **后端新增** |
| 重新生成 | confirmDialog（覆盖警告）→ 按钮进入 loading「生成中…」→ 完成刷新 | `POST /repos/:id/kb`（已存在，e2e 造数同路径） | 无缺口；注意同步耗时，>1s 时按钮 spinner + 禁用整簇操作 |
| 权限 | `auth.can('kb:write')` | `GET /matrix` | **矩阵需注册 kb:write**（建议授予 admin/开发组长；普通开发=只读） |

## B.5 daisyUI 选型

| 场景 | 组件类 |
| --- | --- |
| 项目选择器 | `select select-bordered select-sm w-40`（原生，a11y 免费提供） |
| repo 列表 | `menu` + `menu-active` + `li.menu-title`（项目分组头）；**保持** `nav[aria-label=代码库列表]` 与 `button` 项 |
| kind tabs | `tabs tabs-bordered` + `tab` + `tab-active`（不动） |
| 管理操作簇 | `btn btn-ghost btn-xs` ×3 + `tooltip`（P1 规格包裹 icon-only 场景；本设计用 icon+文本，tooltip 可选） |
| 编辑器 | `textarea textarea-bordered font-mono text-xs` |
| 确认/删除色 | confirmDialog 全局件（`modal` 家族，复用 `confirm-dialog.spec.ts` 覆盖） |
| 空态/骨架/错误 | 现状 `card-body` 空态、PageSkeleton、ErrorState 原样 |

## B.6 状态矩阵（增量）

| 状态 | 判定 | 呈现 | 备注 |
| --- | --- | --- | --- |
| loading / error / empty / 空搜索 | 现状四态 | 原样保留 | e2e 全锚点不动 |
| ready-readonly | `!canKbWrite` | 线框 B-1 去管理簇 | |
| ready-manage | `canKbWrite` | 线框 B-1 | |
| editing | 编辑态激活 | 线框 B-2；[保存]disabled 当内容未变 | dirty=与进入编辑态时的快照比较 |
| saving / deleting / regenerating | 请求在途 | 触发按钮 spinner + 操作簇互斥禁用 | 100ms 内反馈 |
| doc-deleted | 删除完成 | tabs 重排 / 回退 | 无剩余文档 → 空态 |

---

# C. 设置「通用」分区（/settings/general）

## C.1 线框与表单布局

```
Settings.vue（左分区子导航 + 右 router-view，结构不动）
┌──────────────┬──────────────────────────────────────────┐
│ 设置分区      │  通用                                      │
│ ● 通用        │  ─────────────────────────────            │
│   模板        │  ┌ max-w-md space-y-6 ──────────────┐     │
│   大模型集成   │  │ 界面语言                           │     │
│   环境探测    │  │ 切换后立即生效并自动保存，刷新后保持。    │     │
│   …(RBAC 项)  │  │ (○) 中文      ( ) English           │     │
│              │  │  ↑ label + radio radio-primary，      │     │
│              │  │    竖排两行，触控区整行可点               │     │
│              │  └───────────────────────────────────┘     │
└──────────────┴──────────────────────────────────────────┘
```

- 「通用」为 Settings 分区子导航**第一项**（General-first 是 GitHub/GitLab 设置的通行布局【已验证惯例·本轮检索限流未附链接】）；对所有角色可见（语言偏好无权限门槛），实现为 Settings.vue 内静态前置项，排在其余 RBAC 菜单项之前，不依赖 `GET /menus` 注册【我的推断：menus 注册表是 RBAC 可见性事实源，通用分区无权限语义，静态前置可避免后端改动；若团队希望单源，也可注册 key `general` 并在 SECTION_PATHS 映射，二选一在 plan 期定】。
- 语言名保持 endonym「中文 / English」（与现侧栏 option 一致，词典不需要为 option 文案新增键）。

## C.2 保存交互：**即时生效（推荐，无保存按钮）**

理由：
1. 单一设置项 + 完全可逆 + 效果所见即所得（整站文案立刻切换），保存按钮只会制造「未保存离开」的伪状态【已验证惯例——单选项偏好即时生效广泛见于语言/主题切换】。
2. 与迁移前行为零差异：现状侧栏 `select change → setLocale()` 即时生效并持久化；本设计只迁移位置与控件形态，`setLocale`（写 `localStorage('sentia_lang')` + `<html lang>`）逻辑逐字保留。
3. 需要保存按钮的判据（多字段、有服务端持久化、有校验依赖）一条都不满足。

变化反馈：选中即切换，`radio` 选中态 + 整站文案变化即反馈，无需额外 toast（toast 会打断语言切换的自解释性）。

## C.3 迁移与联动

| 项 | 动作 |
| --- | --- |
| `web/src/router.ts` | 新增 `{ path: 'general', component: views/settings/General.vue }`；`/settings` redirect 改指 `/settings/general`（现指 `/settings/integrations`） |
| `Settings.vue` | `SECTION_PATHS` 增 `general:'/settings/general'`；菜单 computed 静态前置 general 项（denied 恒空） |
| `Layout.vue` footer | 删除语言 `select.w-20`；组切换 select 占满行宽；rail footer 不涉及（语言选择器本就仅展开态渲染） |
| i18n | `menuLabel('general')` + `settings.general.*` 键（§H） |
| e2e | `i18n.spec.ts` 三处定位改到 /settings/general（§G）；`navigation.spec.ts` / `org-menuvis.spec.ts` 首分区 URL 断言更新 |

daisyUI 选型：`fieldset`/`fieldset-legend` + `label cursor-pointer` + `radio radio-primary radio-sm`；无新组件。

---

# D. 视觉规格（tokens，daisyUI 5.7 语义层之上仅补约定）

| 类别 | 约定 |
| --- | --- |
| 色彩 | 全部走 daisy 语义 token（primary/warning/error/info/base-*），不引入新色值；主题固定暗色（采用规格 §6） |
| 间距 | 4/8 基数；工具栏 `gap-2`、modal 内 `space-y-3`、stats 网格 `gap-2`（与现页面一致） |
| 字体阶 | 页题 `text-lg font-bold`、区段 `text-sm font-semibold`、辅助 `text-xs text-base-content/50`、代码 `font-mono text-xs`（现页面既有阶梯，不新增阶） |
| 圆角/阴影 | 卡片 `rounded`/`shadow-sm`（daisy 默认），不新增自定义阴影 |
| 动效 | hover/选中 150ms ease-out；modal 内容切换 200ms ease-out；闪红提示 3000ms；骨架沿用 PageSkeleton；全部尊重 `prefers-reduced-motion`（daisy/现有全局已覆盖，新增动画需显式包 reduced-motion 分支） |
| 尺寸 | 行操作/管理簇 `btn-xs`（桌面 ≥24px 命中）；移动端 aside 折叠为整行列表（`lg:flex-row` 现状保留），触控目标由 daisy btn 保障 ≥44px 的场景为空态双入口与 modal 主按钮（btn 默认高度达标） |

# E. 无障碍检查

| 点 | 规格 |
| --- | --- |
| 键盘 | AppModal 原生 focus trap + Esc；导入向导 Step 切换后焦点移至 Step 2 标题（复用 AppModal firstFocusable 模式）；KB tabs 支持方向键（Plugins.vue B1 `onTablistKeydown` 同款模式） |
| 播报 | 预览计数摘要一次 `aria-live=polite`；导入完成/失败 toast 走 FeedbackHost role=status/alert（现状） |
| 非颜色通道 | 警告 = `alert-warning` 块 + 图标 + 文本；orphan = badge 文本「未挂靠」不只靠黄/红 |
| 命名 | 管理簇按钮 icon+文本（不裸 icon）；项目选择器 `aria-label=项目范围`（入词典） |
| 对比 | 全走 daisy 主题 token（AA 由主题保障）；新增 `stat-desc` 类小字避免低于 /60 透明度 |
| 焦点可见 | 所有 hover 态元素均有 focus-visible 对应（daisy btn 默认；手写 hover 组需补 `focus-within`，GroupAside 现状已有） |

# F. 边缘场景

| # | 场景 | 策略 |
| --- | --- | --- |
| A-1 | 导入文件格式无法识别 | dryRun 4xx → modal 留 Step1 + toast + 文件名行标红；换文件即重试 |
| A-2 | 同名分组（导入合并 vs 新建） | 预览 stats 区分「新建/合并」；明细 collapse 依赖后端扩展字段，缺省只显示计数 |
| A-3 | 预览 warnings 非空 | 允许继续导入（警告≠阻断），alert-warning 明示「不影响导入」 |
| A-4 | 导入中途失败（部分落库） | 后端事务性未知——UI 侧失败 toast + refresh（表格反映已落库部分），不假装原子性【需后端确认导入是否事务】 |
| A-5 | 超大文件 | 前端不预检大小（后端限制未知），走 errMsg toast；>1s 等待用按钮 spinner + body loading-dots |
| A-6 | 搜索结果截断（pageSize 100） | 保留现有「仅显示前 N 条」提示 |
| A-7 | PM 只读 | 全部写入口 `btn-disabled` + deniedText tooltip（现状契约，e2e 断言） |
| B-1 | 删除当前 kind 后 tabs | 回退剩余首个 kind；删光 → 空态 |
| B-2 | 编辑与他人并发覆盖 | 后端无版本控制：保存即 last-write-wins；确认文案不承诺合并【建议后端后续加 updated_at 乐观锁，本期不做】 |
| B-3 | 重新生成覆盖人工编辑 | 确认弹窗明示「包括手动编辑过的内容」 |
| B-4 | 「全部项目」且某项目无任何文档 | 该项目分组头不渲染（空组头是噪声） |
| B-5 | /kb 与 /repos 映射对不上（repo 已删但文档残留） | 分组头「未归属」兜底桶 |
| C-1 | localStorage 中非法 lang 值 | 现有 i18n fallback（en-US）兜底，不新增处理 |
| C-2 | 多标签页不同语言 | 不做跨 tab 同步（现状亦无），刷新后以本 tab 写入值为准 |

# G. e2e locator 影响清单（改前已 grep `web/e2e` 全量 23 个 spec）

## 将破坏（必须同步改写）

| spec | locator / 断言 | 破因 | 改法 |
| --- | --- | --- | --- |
| `i18n.spec.ts` | `page.locator('aside select.w-20')` ×3、`aside select[aria-label="Language"]` ×2 | C：语言选择器迁出侧栏 footer | 改为 `/settings/general` 内 `getByRole('radio')`（或先 `page.goto('/settings/general')` 再定位）；断言语义（切换/持久化/菜单变英文）全部保留 |
| `navigation.spec.ts` :57-59 | `设置` 链接后 `toHaveURL(/\/settings\/templates$/)`（PM 首个可见分区=模板） | C：general 置首成为默认落点 | 断言改 `/settings/general`；「PM 首个可见分区」语义改为 general（模板仍可见可点，可顺带补断言） |
| `org-menuvis.spec.ts` :70-72 | dev 深链 `/settings/templates` → `toHaveURL(/\/settings\/probes$/)` | C：不可见分区重定向目标=首个可见=general | 断言改 `/settings/general`；注释同步（dev 仅剩 probes 的原断言意图改为「dev 不落 integrations/llm」） |

## 明确不破坏（设计已保形，回归即可）

| spec | 锚点 | 保形手段 |
| --- | --- | --- |
| `apis.spec.ts` | `aside ul li` + `bg-primary/10`；placeholder「搜索名称 / 路径（全部分组）」；「搜索「网关」共 N 条」；`tableRows`（`tbody tr:has(td:nth-child(2))`）；按钮名 新建接口/新建分组/导入/导出 + `btn-disabled`；`dialog[open] .modal-box`；`select` first + option「选择分组…」disabled + `core-banking`；`#err-groupId`「请选择分组」+ `select-error` + `aria-invalid`；「保存」「创建 exact」「如：订单服务」；空组文案「该分组还没有接口…」；导入 modal 文本 OpenAPI 3.x / Postman v2.x / Knot JSON（exact）+「上传 JSON 文件，格式自动识别」+ 按钮「预览」「导入 exact」 | GroupAside/ApiTable/ApiFormModal/ImportModal 全部按本表保形；工具栏仅换序（e2e 不查顺序）；导入 Step2 用 v-if 独占渲染避免「预览」重名 |
| `knowledge-base.spec.ts` | 主导航「知识库」次序（侧栏冻结）；`header span.font-semibold`=知识库；空态「还没有知识库文档/感知索引/去代码库」；`nav 代码库列表` + `button.menu-active` + button 计数；tablist「文档类型」四 tab 顺序；`.md-body` h1/h2/li；searchbox「搜索知识库」；「命中 1 / 2 个代码库」「没有匹配的知识库内容」「清除搜索」 | KB 改造为纯增量：项目分组头用非 button 元素；管理簇是新增按钮不与既有名冲突；搜索/空态/tabs/md-body 逐字保留 |
| `sidebar.spec.ts` / `navigation.spec.ts` 侧栏部分 | `主导航`、`summary 设计管理`、`aside w-56/w-16`、`收起侧栏`、`a[data-tip]`、`span.sr-only`、`label[for=nav-drawer]` | 菜单结构冻结；C 只删 footer 语言 select（sidebar.spec 不断言它） |
| `rbac.spec.ts` / `confirm-dialog.spec.ts` / `form-validation.spec.ts` | `.toast`、`[role=alert|status]`、confirmDialog、fieldset 校验模式 | 全部沿用全局组件与模式 |

注意：工具栏导入按钮可访问名必须保持**「导入」**（Playwright `name` 默认子串匹配，若改成「导入文件」将同时命中空态按钮——空态与工具栏虽互斥渲染，仍以不引入歧义命名为准）。

# H. i18n 词典新增键（zh-CN / en-US 同步）

| 命名空间 | 键（示意） |
| --- | --- |
| `apis` | `emptyNoGroupsTitle`、`emptyNoGroupsDesc`、`emptyImportEntry`（导入文件）、`importStep1`、`importStep2`、`previewFileLine`（文件/大小回显）、`statGroupsNew`、`statGroupsMerged`、`statApis`、`statParams`、`collapseMerged`、`collapseNew`、`warningsTitle`、`confirmImport`、`backToSelect`、`retryImport`、`importingLabel`、`importFailFormat` |
| `kb` | `projectScope`（项目范围 aria-label）、`ungroupedProject`、`actionEdit`、`actionDelete`、`actionRegenerate`、`editDocTitle`、`cancelEdit`、`saveEdit`、`editingDirtyConfirm`、`delDocConfirm`、`delDocTitle`、`regenConfirm`、`regenTitle`、`regenRunning`、`editedToast`、`deletedToast`、`regenToast` |
| `settings.general` | `title`、`desc`、`languageLegend`、`languageHint`（及 menuLabel `general`=通用/General） |
| 沿用不动 | `common.language`（aria 用）、语言 endonym option、既有 `apis.*`/`kb.*` 全部键（空态旧键 `emptyGroupsTitle/Desc` 删除需同步删双语两份） |

# I. 实施切分建议（builder plan 参考）

1. `ui/knotSchema.ts` 纯函数迁出 + 单测（零 UI 变化）。
2. A 拆组件逐个平移（Table→Toolbar→GroupAside→GroupModal/AttachModal→ApiFormModal→ExportModal），每步 e2e 全绿。
3. A 空态双入口 + ImportModal 两步向导（e2e 新增导入向导用例：dryRun 预览计数出现 → 确认导入）。
4. B 只读层重构（项目分组 + 项目选择器）→ kb:write 就绪后加管理簇（后端 PUT/DELETE /kb/:id + 矩阵项是前置依赖）。
5. C General 分区 + Layout footer 迁移 + 三个 spec 改写（同一 commit 内完成，避免中间态红）。
