# 交付档案 Tab + Embedding 设置 · UI/UX 规格

日期：2026-11-14 ｜ 状态：待批准 ｜ 配套：`2026-11-14-knowledge-archive-and-rembed-design.md`（主设计）+ `2026-11-14-delivery-archive-and-embedding-product-spec.md`（产品）

依据标注：【已验证惯例】= 仓库现有代码已核对；【行业趋势】= 主流设计系统现行做法；【我的推断】= 无公开资料时的经验裁定。

**命名冲突裁定（主设计文档集成时定）**：tab 挂 FeatureDetail 现有 `fd.*` 命名空间——tab key `records`、i18n `fd.tabRecords`「档案/Archive」（从产品 spec）；本规格组件内部键沿用 `features.archive.*`。§4 键表中 `tabTitle` 行以 `fd.tabRecords` 为准。

## 0. 仓库对齐事实（设计依据）

- FeatureDetail tab 机制：`TABS` 数组 `{ key, name, i18nKey }` + `tab` ref，按钮 `class="tab"` + `tab-active`【已验证惯例，`web/src/views/FeatureDetail.vue:882-887`】
- 模态统一走 `web/src/ui/AppModal.vue`（原生 `<dialog class="modal">`，Esc/焦点捕获/焦点还原已内建）；e2e 以 `dialog.modal[open]` 断言【已验证惯例】
- markdown 渲染复用 `web/src/ui/markdown.ts` 的 `renderMarkdown()`（零依赖、XSS-safe，已有测试）【已验证惯例】
- 状态徽标全站收敛于 `web/src/ui/labels.ts`（zh 主表/en 镜像，`badge badge-soft badge-*`）【已验证惯例】
- General 页卡片：`max-w-3xl` > `card bg-base-100 shadow-sm` > `card-body p-5` > `fieldset/fieldset-legend` + hint；语言 radio 即时生效、无保存按钮【已验证惯例，`web/src/views/settings/General.vue`】
- e2e 惯例：静态控件用可访问名（`getByRole`/`getByLabel`）；动态列表项用 kebab-case 语义前缀 data-testid（`preset-card-${key}` 先例）；服务端错误按 `data-code` 断言（登录 e2e 先例）；**禁止** daisyUI 类名做选择器【已验证惯例，`web/e2e/*.spec.ts`】

## 1. FeatureDetail 档案 Tab

### 1.1 用户流程

```
FeatureDetail → 点「档案」tab(role=tab) → [加载骨架屏 3 行]
  → 有记录：倒序卡片流 + 类型过滤 chips → 点卡片 → AppModal 懒加载详情(markdown) → Esc/Backdrop/关闭按钮退出，焦点还原到卡片
  → 无记录：dashed 空态框(说明 + 引导冻结 spec)
  → 加载失败：空态位内联错误条 + 「重试」
```

### 1.2 信息架构裁定：单一时间轴，按 created_at 倒序，不按 source_type 分组

**裁定**：所有记录混排在一条倒序时间轴上（最新在上；同刻按 id 降序兜底），source_type 用徽标区分；顶部给 3 个过滤 chips（全部 / spec 冻结 / 发布包）承接「只找某一类」的检索任务。

理由：档案的核心问题是「这个 feature 最近发生了什么」——冻结 v3 与其后的 release_pkg 存在因果时序，分组会割裂上下文；且单 feature 记录量中等，当某类仅 1 条时分组头的视觉开销大于信息量。daisyUI `timeline` 组件在异构卡片的中密度列表上可读性劣于普通卡片流，故不用【我的推断，结构参考 Material Design data display 的 reverse-chronological lists】。chips 用 `join + btn btn-xs`，激活项 `btn-active`【已验证惯例：仓库 tab/chip 均此风格】。

### 1.3 记录卡片信息层级（daisyUI badge）

```
┌──────────────────────────────────────────────┐
│ [spec 冻结]  对公账户余额查询 spec 冻结 v3      ✓已入索引 │  ← 行1：类型徽标 + title(font-medium,truncate) + 索引徽标(右)
│ 2026-11-12 14:30                              │  ← 行2：created_at(font-mono text-xs text-base-content/50)
└──────────────────────────────────────────────┘
```

- 类型徽标（进 `labels.ts`，对齐单一来源）：`frozen_spec` → `badge-soft badge-info`「spec 冻结」；`release_pkg` → `badge-soft badge-success`「发布包」【已验证惯例：labels.ts 徽标色语义】
- 索引状态徽标：`indexed_at` 非空 → `badge-ghost badge-xs`「已入索引」；空 → `badge-warning badge-xs`「待索引」（warning 表未完成，不用 error——索引是异步非故障）【我的推断】
- 整卡可点（`cursor-pointer`，hover `bg-base-200/60`），触发详情 modal；索引徽标不参与点击语义

### 1.4 详情查看裁定：AppModal 模态

**裁定**：复用 `AppModal`（`maxW="max-w-3xl"`），点击卡片时才请求详情端点拉 content，`renderMarkdown()` 渲染进 `prose` 风格容器（`max-h-[70vh] overflow-auto`）。

理由：仓库模态唯一先例就是 AppModal，侧滑/drawer 无先例，内联展开会让倒序时间轴在长 content 下失去扫描性；只读档案无「边看边改」诉求，模态退出即还原焦点，与 TestCaseDialog 一致【已验证惯例】。modal `aria-label` = 记录 title；标题行下加 meta 行（类型徽标 + created_at + indexed_at）。

### 1.5 空态 / 加载态 / 错误态

| 状态 | 视觉 | 文案 |
|---|---|---|
| 加载 | `skeleton` ×3（卡片形状） | — |
| 空 | `border border-dashed border-base-300 rounded` 居中，对齐 PresetProvision 空态 | 见 §4 键表 `features.archive.empty/emptyHint` |
| 失败 | 原位 `alert alert-error py-2` + 重试 `btn btn-xs` | 「档案加载失败：{msg}」+ 重试 |
| 详情加载中 | modal 内 `loading loading-spinner` + 占位 | `features.archive.detailLoading` |
| 详情失败 | modal 内 alert + 重试（modal 不自动关） | 同上，对齐内联错误模式【已验证惯例】 |

### 1.6 组件拆分清单（新建 `web/src/views/features/`，对齐 `views/apis/` 先例）

| 文件 | 职责（行为契约） |
|---|---|
| `views/features/ArchiveTab.vue` | props: `featureId`；状态机 loading/empty/error/ready + 过滤 chips；emit 无（自治拉取） |
| `views/features/ArchiveRecordCard.vue` | props: `record`；emit `open(record)`；纯展示 |
| `views/features/ArchiveRecordModal.vue` | props: `open, featureId, record`；内部懒加载详情；emit `close` |
| `views/features/types.ts` | `FeatureRecord` 类型 + source_type/indexed 常量 |
| `api/featureRecords.ts` | `listFeatureRecords(id)`（无 content）/ `getFeatureRecord(id, recordId)`（含 content），对齐 `api/defects.ts` 域拆分先例 |
| `ui/labels.ts`（增量） | `recordTypeName/recordTypeBadgeClass/indexedBadgeClass` |

FeatureDetail 侧改动：`TABS` 追加 `{ key: 'records', name: 'Archive', i18nKey: 'fd.tabRecords' }`（位置：releases 之后、exec 之前，产品 spec 裁定），面板区 `<ArchiveTab v-else-if="tab === 'records'" :feature-id="featureId" />`。tab 按钮补 `role="tablist"/role="tab"/aria-selected` 方向键导航（对齐 PipelineDetail B1，若 FeatureDetail 尚未迁移则本次一并补齐）【已验证惯例】。

### 1.7 交互规格（状态机 + 微交互）

| 元素 | 触发 | 状态变化 | 反馈 | 时长/曲线 |
|---|---|---|---|---|
| tab 按钮「档案」 | click / Arrow 键 | tab-active + aria-selected | 面板切换 | 100ms 内出骨架 |
| 过滤 chip | click | 激活态 btn-active | 列表 150ms ease-out 过渡（无 FLIP 动画） | 150ms ease-out |
| 记录卡片 | hover | bg-base-200/60 + cursor-pointer | 即时 | 100ms ease-out |
| 记录卡片 | click（active） | scale-[0.995] 按压感 | 即时 | 80ms |
| 卡片 → modal | click | open=true → 懒加载 | modal 200ms 淡入 + 标题聚焦；content <300ms 直接渲染，>300ms 出 spinner | 200ms ease-out |
| modal 关闭 | Esc / backdrop / 关闭按钮 | open=false | 焦点还原到触发卡片 | 即时 |

微交互四段式（卡片打开详情）：触发 = 点击卡片；规则 = 每 record 详情仅在首次打开时拉取并缓存，modal 单开不叠；反馈 = spinner → markdown 渐入；循环 = 单次，重复打开走缓存。

## 2. Settings General · Embedding 分组

### 2.1 表单结构与保存裁定

结构：General 页 `max-w-3xl space-y-4` 容器内第二张卡（语言卡之下），卡片骨架/hint 层级与语言卡逐像素一致【已验证惯例】。

```
┌ card: fieldset「Embedding」 ────────────────────────┐
│ hint(text-xs text-base-content/50): 向量检索模型配置   │
│ [badge-warning badge-xs 重启后生效]（保存成功后显示）    │
│ fieldset: 提供方 → select select-bordered w-full      │
│   ├ 本地（local）  └ rembed                          │
│   └ 选中 rembed → alert alert-info py-2: 首跑下载提醒  │
│ fieldset: 模型 → input input-bordered w-full          │
│   （placeholder: intfloat/multilingual-e5-small）     │
│ [alert alert-error: EMBED_PROVIDER_INVALID 时内联]     │
│ [btn btn-primary btn-sm 保存]                          │
└──────────────────────────────────────────────────────┘
```

**保存交互裁定：显式「保存」按钮，不即时生效。** 理由：General 语言 radio 即时生效的前提是「点了立即生效」；provider 变更需重启，「即时提交」会造成已生效错觉——控件语义必须与生效语义一致。Embedding 是多字段表单（select + input 需联合提交），与 Integrations 卡片的显式保存 + 成功 toast 模式一致【已验证惯例：`views/settings/Integrations.vue` saveLLM】。保存成功后：toast + 卡片内出现持久「已保存，重启服务后生效」warning badge（badge-warning），页面刷新后仍在（读回已存值时按需显示）。

### 2.2 提示信息层级（自上而下）

1. 分组 hint（常驻，text-xs）：一句话说明用途
2. 重启 badge（保存后 / 值与运行态不一致时）：`badge badge-warning badge-xs`，置于 legend 右侧
3. rembed 下载提醒（条件渲染，provider === 'rembed' 时）：`alert alert-info py-2 text-sm`，位于 select 之下
4. 校验错误（提交失败 400）：`alert alert-error text-sm py-2`，位于保存按钮之上，`data-code="EMBED_PROVIDER_INVALID"` 作为 e2e 锚点（文案自然语言不含错误码，对齐登录 toast data-code 先例）【已验证惯例】
5. 前端轻校验：model trim 后非空才启用保存（错误预防 > 错误提示）；provider 为封闭 select，非法值本地不可达，400 仅作后端兜底

### 2.3 交互规格

| 元素 | 触发 | 状态变化 | 反馈 | 时长/曲线 |
|---|---|---|---|---|
| provider select | change → rembed | alert-info 下载提醒滑入 | max-height 150ms ease-out | 150ms |
| 保存按钮 | click | loading：`loading loading-spinner loading-sm` + disabled | 成功 toast；失败 alert-error 内联、表单值保留 | 即时禁用，<1s |
| model input | blur 空 | 边框 error + fieldset-label error 文案 | 失焦时 100ms | 100ms |
| 重启 badge | 保存成功后 | v-if 显隐 | 无动画（信息件非动效件） | — |

## 3. e2e 可测性约定（≥8 条）

| # | 目标 | 选择器约定 |
|---|---|---|
| 1 | 档案 tab | `getByRole('tab', { name: '档案' })`（en: `'Archive'`） |
| 2 | 记录卡片（动态列表） | `data-testid="archive-record-${id}"`（对齐 `preset-card-${key}` 先例） |
| 3 | 空态 | `data-testid="archive-empty"` |
| 4 | 详情 modal | `page.locator('dialog.modal[open]')` + `getByRole('heading')` 含记录 title |
| 5 | modal 正文 | `data-testid="archive-record-content"` |
| 6 | 索引徽标 | 卡片内 `getByText('待索引')`（badge 文案唯一，不需 testid） |
| 7 | Embedding provider | `getByLabel('Embedding 提供方')`（label[for] 绑定 select） |
| 8 | Embedding model | `getByLabel('Embedding 模型')` |
| 9 | 保存按钮 | 卡片容器内 `getByRole('button', { name: '保存' })`（`.card` 定语消歧，不依赖样式类断言内容） |
| 10 | 400 校验错误 | `.alert[data-code="EMBED_PROVIDER_INVALID"]` |
| 11 | 重启 badge | `data-testid="embedding-restart-badge"` |
| 12 | rembed 下载提醒 | `getByText(/首次使用/)`（文案键 `settings.embedding.downloadNote` 唯一前缀） |

红线重申：以上均不含 daisyUI 类名/纯样式类选择器（`dialog.modal[open]` 为元素+属性+开放状态断言，属结构性定位，与仓库现有 e2e 一致）。

## 4. i18n 全键清单（zh-CN 主表 / en-US 镜像，双侧零差异门禁）

### features.archive.*（tab 按钮标签用 `fd.tabRecords`，见文首裁定）

| 键 | zh-CN | en-US |
|---|---|---|
| `subtitle` | 按 feature 聚合的 spec 冻结与发布包只读记录 | Read-only history of spec freezes and release packages for this feature |
| `filterAll` | 全部 | All |
| `filterSpec` | spec 冻结 | Spec Freezes |
| `filterRelease` | 发布包 | Release Packages |
| `typeSpec` | spec 冻结 | Spec Freeze |
| `typeRelease` | 发布包 | Release Package |
| `indexed` | 已入索引 | Indexed |
| `pending` | 待索引 | Pending index |
| `empty` | 暂无档案记录 | No archive records yet |
| `emptyHint` | 冻结 spec 或发布产物后，记录会自动归档到这里 | Freeze a spec or publish a release and records will appear here automatically |
| `loadError` | 档案加载失败：{msg} | Failed to load archive: {msg} |
| `retry` | 重试 | Retry |
| `detailLoading` | 加载记录内容中… | Loading record content… |
| `detailError` | 内容加载失败：{msg} | Failed to load content: {msg} |
| `createdAt` | 产生时间 | Created |
| `indexedAt` | 入索引时间 | Indexed at |

（`fd.tabRecords`：档案 / Archive）

### settings.embedding.*

| 键 | zh-CN | en-US |
|---|---|---|
| `legend` | Embedding | Embedding |
| `hint` | 语义检索的向量模型配置 | Vector model settings for semantic search |
| `providerLegend` | Embedding 提供方 | Embedding provider |
| `providerLocal` | 本地（local） | Local |
| `providerRembed` | rembed | rembed |
| `modelLegend` | Embedding 模型 | Embedding model |
| `modelPlaceholder` | intfloat/multilingual-e5-small | intfloat/multilingual-e5-small |
| `modelHint` | 留空使用默认模型 | Leave blank to use the default model |
| `downloadNote` | 首次使用 rembed 需下载模型文件，耗时视网络而定，期间检索不可用 | First use of rembed downloads the model files, which can take a while; search is unavailable during download |
| `restartBadge` | 已保存，重启服务后生效 | Saved. Restart the service to take effect |
| `save` | 保存 | Save |
| `savedToast` | Embedding 配置已保存 | Embedding settings saved |
| `errProviderInvalid` | 提供方无效，请从下拉列表中选择 | Invalid provider. Please choose from the list |
| `errModelRequired` | 请填写模型名称 | Model name is required |

## 5. 无障碍检查

- tab：`role=tablist/tab` + `aria-selected` + ArrowLeft/Right 导航（对齐 PipelineDetail B1）【已验证惯例】
- modal：AppModal 自带 Esc/焦点陷阱/焦点还原；`aria-label` = 记录 title；正文容器可键盘滚动
- 徽标不单靠颜色：文字「spec 冻结/发布包」「已入索引/待索引」自带语义
- select/input 均有 `label[for]`；保存按钮 loading 时 `aria-busy`
- 索引状态变化若轮询刷新，用 `aria-live="polite"` 包列表统计行（可选增强）

## 6. 边缘场景

- **超长 content**：modal 正文 `max-h-[70vh] overflow-auto`，markdown 不截断
- **同秒多条记录**：created_at 相同按 id 降序稳定排序
- **created_at/indexed_at 缺失**：显示 `—`；indexed_at 空 = 待索引徽标
- **详情 404**（记录被清理）：modal 内错误 + 重试；关闭 modal 不影响列表
- **列表与详情缓存**：记录列表随 featureId 变化重置；详情按 recordId 缓存且 feature 切换即失效
- **Embedding 保存并发**：按钮 loading 期间禁用，双击不重复提交
- **model 输入空白串**：trim 后校验，空串按「未修改默认」处理不阻塞
- **provider 后端 400**：alert 内联 + 表单保留用户输入（数据不丢）
