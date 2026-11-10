# 设计调查与提案:Agent 执行流水线 UI + 插件中心

> 日期:2026-11-10 | 作者:UI/UX 设计调查 | 状态:提案(未评审)
> 范围:只做设计决策与规格,不含实现代码。基于 web/ 现状(Tailwind v4 + daisyUI 5)与 MindForge 插件形态调查。

---

## 0. 核心结论速览

1. **Agent 执行流水线放主导航**(工作台层,紧跟「功能(Feature)」之后):它是运行时高频观察面,不是配置。列表页 `/pipelines` + 详情页 `/pipelines/:id`,双入口(FeatureDetail 的「下发执行」按钮 + 主导航)。
2. **插件中心放设置页新分区** `/settings/plugins`(低频管理员动作,含凭证与权限,与「平台集成」相邻)。
3. **spec 下发是破坏性操作**:进入 repo 写入前必须二次确认(modal 呈现 repo/分支/agent 运行器清单),延续现有 confirmDialog 惯例但升级为内嵌 modal(对齐 APIs 建组 modal 的先例)。
4. **agent 运行过程 = 步骤条 + 日志流双栏**:左栏延续 FeatureDetail 的 `steps steps-vertical` 阶段条,右栏终端风格日志流(自动跟随 + 上滚暂停)。
5. **agent 请求装插件 = 日志流内嵌审批卡片**(Interrupt 挂起,非弹窗):卡片展示插件名/来源/权限 diff,「批准 / 拒绝」就地操作;拒绝不中断流水线(agent 收到拒绝后继续),批准写入审计。
6. 现有前端**无轮询/SSE**(`onMounted(load)` 一次性加载),流水线页需引入轮询契约(建议 5s,留 SSE 升级路径),这是本次唯一的「新增基础设施级」交互约定。

---

## 1. 现状调查:必须延续的设计语言

### 1.1 技术底座与 tokens

| 层 | 现状 | 必须延续 |
| --- | --- | --- |
| 框架 | Vue 3 + vue-router(嵌套路由)+ Pinia(auth store) | 新页面走 `views/` 目录 + 嵌套路由 |
| 样式 | Tailwind CSS v4 + daisyUI 5(`light --default, dark --prefersdark`) | **不引入新 UI 库**;语义色用 daisyUI 主题变量(base-100/200/300、primary、success/warning/error/info),亮暗主题自动跟随 |
| 布局骨架 | 左侧 `w-56` sidebar(`bg-base-100 border-r border-base-300`)+ `h-14` header + `main p-6 bg-base-200` | 新页面都在 `<main>` 容器内,不自建全屏布局 |
| 卡片 | `card bg-base-100 shadow-sm`,`card-body p-4/p-5` | 页面分块一律卡片化 |
| 圆角/间距 | `rounded-lg`(侧栏卡)/ `rounded`(pre 块);页面级 gap-4、卡片内 space-y-2/3 | 延续,不新增自定 token |

### 1.2 组件惯例(从 APIs.vue / FeatureDetail.vue / Projects.vue 提炼)

| 惯例 | 现有实现 | 新设计对应 |
| --- | --- | --- |
| 表格 | `table table-zebra`(可 `table-sm`),类型列 `badge badge-xs badge-ghost`,行操作 `btn btn-xs btn-ghost`(删除 `text-error`) | 流水线列表、插件列表、测试结果表 |
| 状态徽标 | `badge-success/warning/error/info/ghost` + 文本(不单靠颜色) | 流水线阶段状态、插件来源标记 |
| 步骤可视化 | `steps steps-vertical` + `step-success/error/warning`;节点行内 `waiting_gate` 时直接展开操作按钮(通过/驳回至…/分叉/重跑) | 流水线阶段条直接复用此模式 |
| 徽标堆叠 | 最多 2 个 + `+n`,空值 `badge-warning`「未挂靠」 | 流水线列表行的 repo 徽标 |
| hover 操作 | `opacity-0 group-hover:opacity-100 transition-opacity` | 列表行悬浮操作 |
| 空态 | `card` 居中:标题 + 灰字说明 + `btn-primary` 单行动点 | 流水线空态、插件市场空态 |
| Modal | 原生 `<dialog class="modal" :open>` + `modal-box` + `modal-action`(取消=btn,确认=btn-primary)+ `modal-backdrop` 点击关闭;简单输入用 promptDialog,**复杂表单已明确迁移到内嵌 modal**(settings IA 计划 Task 5 先例) | 下发确认、安装确认均用内嵌 modal |
| 加载 | `loading loading-spinner loading-xs` 嵌在按钮/disabled 区 | 下发中、安装中按钮态 |
| 统计卡 | `text-2xl font-bold text-primary` 数字 + `text-xs text-base-content/60` 标签,`grid grid-cols-N` | 流水线列表顶部汇总条 |

### 1.3 反馈体系(`web/src/ui/feedback.ts` + `FeedbackHost.vue`)

- `toast(msg, type='info'|'success'|'error'|'warning')`:右下角 `toast toast-bottom toast-end`,**3500ms 自动消失**。新页面所有即时反馈走它,不自造通知。
- `confirmDialog(text, title) → Promise<boolean>`:仅用于一句话可说清的破坏性确认。
- `promptDialog(label, value, required) → Promise<string|null>`:单字段输入。
- HTTP 错误由 `api/http.ts` 拦截器**自动 toast**(`err.response.data.error` 优先),页面代码不重复弹错,只处理表单级错误。

### 1.4 数据刷新现状(重要约束)

所有页面均为 `onMounted(load)` 一次性拉取,无 setInterval/SSE/WebSocket。FeatureDetail 的 workflow 运行状态需要手动刷新页面才能更新。**流水线页是第一个「实时性是核心」的页面**,需定义刷新契约(见 §3.4)。

### 1.5 后端工作流上下文(定位新流水线)

- 现有 workflow:LangGraph B1 需求 → B2 挂靠微服务 → B3 探索 → B4 spec → B5 plan → B6 用例 → B7 验收 → B8 发布,4 道 human gate(`waiting_gate` 状态 + Interrupt)。
- 已知缺口(对齐报告):B-7 验收报告无结构化矩阵;B-12 无「暂停」按钮、resume 端点前端未接。
- **新「Agent 执行流水线」定位为 B 链之后的执行段**(spec 冻结 → 下发 repo → agent 编码 → 测试 → 回传),与 B 层共用 gate/Interrupt 心智模型,但生命周期独立、可独立重跑。

### 1.6 MindForge 插件形态调查(设计输入)

- 插件 = 目录 + manifest(`.claude-plugin/plugin.json`:`name/description/version/author`),内容物为 agents / skills / hooks / MCP server。
- 市场 = git 仓库根的 `marketplace.json`(`name/owner/plugins[{name, source, description, version}]`),同一 manifest 服务 Claude Code / zcode / Codex 多 harness(zcode 用 `.zcode-plugin/` 变体避免加载不支持的 hook)。
- **manifest 无显式 permissions 字段** → Sentia 的权限声明需「manifest 声明 + 内容物推导」双轨(见 §4.3)。【已验证:仓库内 manifest 样本;权限推导部分为我的推断】

---

## 2. 信息架构建议(文字版)

### 2.1 导航层级决策

```
主导航(工作台,10 项)                          设置页(/settings,9 分区,二级侧栏)
┌────────────────────────────┐                ┌────────────────────────────┐
│ 仪表盘                      │                │ ① 平台集成                  │
│ 功能(Feature)              │                │ ② 服务与代码库              │
│ 执行流水线 ★新增            │                │ ③ 数据源                    │
│ API 接口                    │                │ ④ 运行环境                  │
│ 缓存设计                    │                │ ⑤ 生成配置                  │
│ 测试用例                    │                │ ⑥ 插件中心 ★新增            │
│ 周期(Sprints)              │                │ ⑦ 组织与权限                │
│ 发布记录                    │                │ ⑧ 组织结构                  │
│ Chatbot                    │                │ ⑨ 审计日志                  │
│ 设置                        │                └────────────────────────────┘
└────────────────────────────┘
```

### 2.2 决策理由(含置信度)

| 决策 | 理由 | 置信度 |
| --- | --- | --- |
| 流水线放主导航、紧跟「功能」 | 流水线由 feature 的 spec 派生,消费关系相邻;它是运行时观察面(全员工种),符合对齐报告「主页=工作台/物料」原则——流水线是交付过程物料,不是配置 | 【我的推断】(对齐报告原则为已验证依据) |
| 流水线详情独立路由 `/pipelines/:id` 而非 FeatureDetail 内 tab | FeatureDetail 已 514 行、8 个 tab,再塞日志流会过载;流水线需要浏览器级可分享 URL(贴到群里让人来看审批) | 【我的推断】 |
| 插件中心放设置页,排在「生成配置」后 | 插件影响 agent 生成行为,与模板同类;安装含来源凭证(git token),管理员低频动作,完全符合「配置类进设置页」的既定 IA 主张 | 【已验证惯例】(settings IA 计划的判定标准) |
| 插件审批不放插件中心、放流水线日志流 | 审批是运行时决策,上下文在日志里(agent 为什么需要它);插件中心只做事后管理(已装列表/权限回显/禁用) | 【行业趋势】(对照 CI 系统的 runtime approval 模式,如 GitHub Environments 的部署审批内嵌于 run 视图) |

### 2.3 路由增量(行为契约,不涉实现)

```
/pipelines                列表页:全部流水线 + 状态过滤 + 顶部汇总
/pipelines/:id            详情页:向导(草稿)→ 运行中 → 结果,同一路由按状态渲染
/pipelines/:id/runs/:rid  (预留)同流水线多次执行的历史切换;v1 用列表内下拉即可
/settings/plugins         设置页新分区:已安装 + 来源 + 市场浏览(tab 切换)
```

旧路径兼容:无(全新能力,无 redirect 负担)。

---

## 3. Agent 执行流水线页面设计

### 3.1 用户流程

```
[FeatureDetail: spec 已冻结]
   └─ 点「下发执行」(btn-primary,spec 未冻结时 disabled+tooltip)
        ↓ 跳转 /pipelines/new?feature=ID&spec=vN(向导态)
[Step 1 选 spec 版本] ──默认带入冻结版,可换未冻结版(带 warning 徽标)
        ↓
[Step 2 选 repo 与分支] ──来自 B2 挂靠结果预选,可增删;冲突(分支脏)标 error
        ↓
[Step 3 选 agent 运行器] ──Codex / Claude Code / 本地 runner;显示可用性(探测)
        ↓
[下发确认 modal] ──破坏性二次确认:汇总 repo×分支×运行器×spec 版本,「确认下发」
        ↓
/pipelines/:id 运行中(阶段条 + 日志流)
   ├─ (可选 Interrupt)agent 请求装插件 → 日志流内审批卡片 → 批准/拒绝 → 继续
   ├─ 用户可「暂停/终止」(终止需 confirmDialog)
   └─ 失败 → 阶段级「重试此阶段」(对齐 workflow 重跑惯例)
        ↓
[测试结果页签] 用例×结果矩阵 + 失败详情展开
        ↓
[结果回传汇总] diff/PR 链接、测试通过率、产物清单 → 「回填到 feature」按钮
```

### 3.2 页面清单与线框

#### 3.2.1 列表页 `/pipelines`(空态 → 列表态)

```
┌─ main (p-6) ──────────────────────────────────────────────────────┐
│ 空态(无任何流水线时):                                            │
│ ┌─ card bg-base-100 shadow-sm py-16 text-center ────────────────┐ │
│ │            还没有执行流水线                                     │ │
│ │  流水线把冻结的 spec 下发到代码库,交给 agent 编码并跑测试。      │ │
│ │            [ 新建流水线 ](btn-primary btn-sm)                 │ │
│ └───────────────────────────────────────────────────────────────┘ │
│                                                                    │
│ 列表态:                                                            │
│ ┌ 汇总条: grid grid-cols-2 md:grid-cols-4 ─────────────────────┐  │
│ │ [运行中 2] [等待审批 1] [今日完成 5] [失败 1]                  │  │
│ │  (text-2xl font-bold,运行中=primary,等审批=warning)          │  │
│ └──────────────────────────────────────────────────────────────┘  │
│ ┌─ card ──────────────────────────────────────────────────────┐   │
│ │ [新建流水线 btn-primary btn-sm]   过滤: [全部▾][运行中][等待]  │   │
│ │ ┌─ table table-zebra ────────────────────────────────────┐  │   │
│ │ │ 流水线        Feature   阶段进度        repos     状态   │  │   │
│ │ │ #12 支付重构  F-88      ●●●○○ 编码中   [order]   运行中  │  │   │
│ │ │                          (mini steps,横向)             │  │   │
│ │ │ #11 限流开关  F-85      ●●●●●          [gw][user] 完成  │  │   │
│ │ │ #10 导出报表  F-90      ●●○○○          [report]  等审批  │  │   │
│ │ │               行 hover 显示: [查看][终止(运行中)]         │  │   │
│ │ └────────────────────────────────────────────────────────┘  │   │
│ └──────────────────────────────────────────────────────────────┘   │
└────────────────────────────────────────────────────────────────────┘
```

- 「阶段进度」列:横向 mini steps(5 段圆点),完成后 success 色;悬停 tooltip 显示阶段名。
- 「等审批」行:`badge-warning` + 行首呼吸点(见微交互表)。
- repo 徽标延续 APIs 页惯例:最多 2 个 + `+n`。

#### 3.2.2 向导态(新建流水线,`/pipelines` 页内三步向导)

```
┌─ card ────────────────────────────────────────────────────────────┐
│  新建流水线 — F-88 支付重构                [取消 btn-ghost 返回]    │
│  ┌─ steps(横向) ────────────────────────────────────────────┐     │
│  │   ① 选择 spec ──── ② 选择代码库 ──── ③ 运行器 ──── ④ 确认  │     │
│  └────────────────────────────────────────────────────────────┘     │
│                                                                      │
│  Step 2 示意:                                                       │
│  ┌──────────────────────────────────────┐  ┌────────────────────┐  │
│  │ ▣ order-service      分支: main ▾     │  │ 侧栏: spec 预览    │  │
│  │ ▣ payment-gw         分支: feat/x ▾   │  │ ┌────────────────┐ │  │
│  │ ▢ user-center        (未挂靠本feature)│  │ │ spec v3(冻结)  │ │  │
│  │                                      │  │ │ <pre 摘要…>    │ │  │
│  │ ⚠ payment-gw: 分支 feat/x 有未合并    │  │ │                │ │  │
│  │   变更,下发将基于远端最新主干          │  │ └────────────────┘ │  │
│  └──────────────────────────────────────┘  └────────────────────┘  │
│                                    [上一步] [下一步(禁用直到选≥1)]   │
└──────────────────────────────────────────────────────────────────────┘
```

- Step 1 选 spec 版本:默认冻结版;选未冻结版时行内 `badge-warning`「未冻结,下发后以该版本快照为准」。
- Step 3 运行器:卡片单选(radio 语义),不可用运行器置灰 + 原因(「探测未就绪」)。
- Step 4 = 下发确认 modal(见 3.3.1)。

#### 3.2.3 详情页-运行中 `/pipelines/:id`

```
┌─ 卡片头(对齐 FeatureDetail 头部惯例)─────────────────────────────┐
│ #12 执行流水线 — F-88 支付重构   [运行中 badge-success]             │
│ spec v3(冻结)· runner: Codex · 触发人: yuhao · 12:03 启动          │
│                        [暂停 btn-sm] [终止 btn-error btn-ghost]     │
└──────────────────────────────────────────────────────────────────────┘
┌──────────────┬─────────────────────────────────────────────────────┐
│ 阶段条(左栏) │ 日志流(右栏,终端风格)                                │
│ w-56 shrink-0│ ┌ bg-neutral text-neutral-content rounded ────────┐ │
│              │ │ 12:03:01 [dispatch] 下发 order-service ✓        │ │
│ ● 下发       │ │ 12:03:02 [dispatch] 下发 payment-gw ✓           │ │
│ ● 编码(运行中)│ │ 12:04:15 [agent] 读取 spec v3,规划任务…         │ │
│ ○ 测试       │ │ 12:06:40 [agent] 修改 6 文件 +214/-38            │ │
│ ○ 回传       │ │ 12:06:41 [plugin] ⚠ agent 请求安装插件           │ │
│              │ │ ┌─ 审批卡片(bg-base-100 内嵌)─────────────────┐ │ │
│ (steps       │ │ │ 插件: db-ro@mindforge  v0.9.10              │ │ │
│  steps-      │ │ │ 来源: market:mindforge(未安装)              │ │ │
│  vertical,   │ │ │ 将获得: 读取数据库(只读) · 注册 3 个 MCP 工具│ │ │
│  复用        │ │ │           注入 SessionStart hook             │ │ │
│  stepClass)  │ │ │ [查看完整权限] [拒绝] [批准安装并继续]        │ │ │
│              │ │ └─────────────────────────────────────────────┘ │ │
│ 每阶段行内:  │ │ 12:09:00 [agent] 继续编码…                      │ │
│ 失败→重试钮  │ │ ▼ 已滚动到底,自动跟随中(上滚即暂停跟随)        │ │
│              │ └─────────────────────────────────────────────────┘ │
├──────────────┴─────────────────────────────────────────────────────┤
│ 页签(阶段完成后亮起): [日志] [测试结果] [变更与回传] [设置]         │
└──────────────────────────────────────────────────────────────────────┘
```

#### 3.2.4 详情页-测试结果 tab

```
┌─ 汇总行 ──────────────────────────────────────────────────────────┐
│ 24/26 通过 (badge-success) · 2 失败 (badge-error) · 用时 3m12s      │
└──────────────────────────────────────────────────────────────────────┐
│ ┌─ table table-zebra table-sm ────────────────────────────────┐    │
│ │ 用例                     环境        结果      耗时   ▾详情   │    │
│ │ 下单正常流程             go1.24      ✓ 通过   1.2s          │    │
│ │ 余额不足返回 402         go1.24      ✗ 失败   0.8s   [展开]  │    │
│ │ ┌─ 展开行(colspan)──────────────────────────────────────┐ │    │
│ │ │ 断言: want status 402, got 500                        │ │    │
│ │ │ <pre mono>panic: insufficient balance at order.go:88  │ │    │
│ │ │ [重跑此用例] [交给 agent 修复(带回日志上下文)]          │ │    │
│ │ └───────────────────────────────────────────────────────┘ │    │
│ └────────────────────────────────────────────────────────────┘    │
└──────────────────────────────────────────────────────────────────────┘
```

注:此矩阵补齐对齐报告 B-7 缺口(「需求×用例矩阵」),测试 tab 同时是 workflow B6 结果的结构化升级。

#### 3.2.5 详情页-变更与回传 tab(终态)

```
┌─ 结果汇总卡 ──────────────────────────────────────────────────────┐
│ ✓ 流水线完成  badge-success · 总耗时 18m · 测试 24/26              │
│ 产物: PR order-service#231(链接外跳) · payment-gw#98 · 测试报告   │
│ diff 摘要: +412/-96 · 涉及 14 文件                                 │
│                              [回填到 Feature B6/B7 btn-primary]    │
└──────────────────────────────────────────────────────────────────────┘
```

「回填」为唯一 primary CTA(每屏一个主行动点);回填成功 toast「结果已回填 Feature F-88」。

### 3.3 关键交互规格

#### 3.3.1 下发确认 modal(破坏性操作预防)

| 元素 | 触发 | 状态变化 | 反馈 | 时长/曲线 |
| --- | --- | --- | --- | --- |
| 确认按钮 | 向导 Step 4「下一步」 | 打开 modal:汇总表(spec 版本/repo×分支/runner/触发人),固定说明文案「下发将在上述代码库创建执行分支并写入 agent 配置」 | modal 打开动画(daisyUI 默认) | 150ms |
| 确认下发 | 点击「确认下发」 | 按钮 loading + disabled;成功后关 modal、跳 `/pipelines/:id`、列表乐观插入新行 | toast success「已下发到 N 个代码库」;失败 errMsg toast(拦截器) | loading 直到响应;>1s 显示阶段文字「正在写入 order-service…」 |
| 取消 | 点击取消/backdrop/Esc | modal 关闭,向导停留在 Step 4 | 无 | 即时 |

#### 3.3.2 阶段条 + 日志流状态机

流水线整体状态机:

```
draft(向导) → dispatching → coding → testing → reporting → success
                    │            │          │
                    │            ├─ approval_wait(插件审批 Interrupt)
                    │            │          │ 批准→coding 继续 / 拒绝→coding 继续
                    ├─ failed(任一阶段) ──→ 阶段级重试 → 回到该阶段 running
                    └─ paused(用户暂停/心跳超时) → resume → 回到暂停前阶段
                    └─ cancelled(用户终止,不可恢复)
```

阶段条每项状态:pending / running(spinner)/ done(✓)/ failed(✗ + 重试按钮)/ skipped。映射 daisyUI:`step` / `step-primary`(进行中)/ `step-success` / `step-error`。

| 元素 | 触发 | 状态变化 | 反馈 | 时长/曲线 |
| --- | --- | --- | --- | --- |
| 日志新行 | 轮询增量返回 | 追加行;若用户在底部(距底 <40px)自动滚动跟随 | 新行淡入(透明度 0→1);阶段切换行(`[dispatch]`→`[agent]`)加左侧色条 | 120ms ease-out |
| 跟随暂停 | 用户上滚(距底 ≥40px) | 底部吸附条出现:「已暂停跟随 [回到最新]」 | 吸附条从底部滑入 | 150ms ease-out;单击/滚回底部自动恢复 |
| 日志洪流 | 单次增量 >200 行 | 仅渲染可视窗口(虚拟滚动),顶部提示「已折叠 N 行,点击展开」 | 折叠提示条 | 即时;【我的推断】阈值可调 |
| 阶段完成 | 阶段状态 done | 左栏对应 step 变绿;测试阶段完成时「测试结果」页签徽标亮起数字 | step 填色过渡 | 200ms |
| 终止按钮 | 运行中点击 | confirmDialog「终止后 agent 进程将被停止,已产生变更保留在执行分支,确认?」 | 确认后按钮 loading;成功 toast warning「流水线已终止」 | 即时 |
| 暂停/恢复 | 点击「暂停」 | 状态变 paused(badge-warning),按钮换「恢复」;恢复调用既有 resume 端点 | toast info | 即时(补 B-12 缺口) |
| 心跳超时 | 后端 90s 无心跳 | 阶段条该阶段转 warning「连接中断」;日志流顶部 alert「与 agent 失去连接,正在重试…」 | 呼吸动画 badge;恢复后 toast「连接已恢复」并补拉日志 | 500ms 呼吸 2s 循环 |

#### 3.3.3 刷新契约(新增基础设施约定)

- v1:**5s 间隔轮询** `GET /pipelines/:id`(全量状态)+ `GET /pipelines/:id/logs?after=<cursor>`(增量日志);页面不可见(`document.hidden`)时降到 30s,回到前台立即拉一次。
- 升级路径:契约按「日志游标 cursor + 事件序列」设计,后端就绪后平滑换 SSE,前端组件不变。
- 轮询失败(网络):顶部细条「连接中断,重试中…」(不 toast 轰炸),恢复后静默补齐。

### 3.4 无障碍要点(流水线页)

- 阶段条用 `aria-current="step"`;日志流容器 `role="log" aria-live="polite"`,但**只播报阶段切换与审批请求摘要**,不逐行播报(防屏读噪音)。
- 审批卡片获得焦点管理:出现时 `role="alert"` 通告 + 焦点移入卡片标题,批准/拒绝后焦点归还日志流。
- 「跟随/暂停跟随」同时有文字与颜色;通过/失败不只靠 ✓/✗ 颜色,附文字「通过」「失败」。
- 键盘:`J/K` 切换列表页流水线行,`Esc` 关 modal(原生 dialog 已支持),`R` 聚焦「回到最新」。
- `prefers-reduced-motion`:关闭呼吸点与淡入动画,仅保留状态色变化。

### 3.5 边缘场景

| 场景 | 策略 |
| --- | --- |
| 同 repo 已有运行中流水线 | 下发确认 modal 内标 error「order-service 已有运行中流水线 #11」,需先终止或等完成(后端锁,前端预警) |
| spec 在下发后被解冻/修改 | 流水线持有版本快照,详情头固定显示「spec v3(冻结快照)」,不受源变更影响 |
| agent 卡死无输出 | 心跳超时(90s)转 paused + 告警;用户可重试该阶段或终止 |
| 测试全挂 | 测试 tab 顶部 conclusion 卡「26 用例全部失败,可能是环境问题」,提供「重跑全部」「交给 agent 排查」 |
| 部分 repo 下发失败 | dispatching 阶段逐 repo 显示 ✓/✗;失败 repo 可单独重试,不阻塞其他 repo |
| 审批人离开页面 | approval_wait 持续挂起(不超时自动批准);列表页「等待审批」徽标 + 顶栏全局徽标提醒;【我的推断】可选配置 30 分钟超时自动拒绝 |

---

## 4. 插件中心设计(`/settings/plugins`)

### 4.1 用户流程

```
[设置 → 插件中心]
  ├─ Tab「已安装」: 列表(来源徽标/版本/启用开关/权限回显/卸载)
  │     └─ 行内「权限」展开 → 静态声明(管理面,只读)
  ├─ Tab「市场」: 已添加来源(marketplace git 仓库)的插件目录
  │     └─ [安装] → 安装确认 modal(权限声明) → 安装 → 启用
  └─ [添加来源] → modal: git URL + 名称 → 拉取 marketplace.json 校验 → 入库
[流水线运行中 agent 请求插件] → §5 审批卡片 → 批准后自动安装启用(出现在已安装列表,标「由 agent 安装」)
```

### 4.2 线框:插件中心主页

```
┌─ 设置页右区(二级侧栏在左,此处省略)──────────────────────────────┐
│ 插件中心                                                              │
│ [已安装] [市场] (tabs tabs-bordered)      [+ 添加来源 btn-primary]  │
│                                                                      │
│ Tab=已安装:                                                          │
│ ┌─ table table-zebra ──────────────────────────────────────────┐   │
│ │ 插件             来源              版本    状态      操作       │   │
│ │ mindforge-zh-cn  [市场 badge-info] 0.9.7  ●启用      [权限][卸载]│   │
│ │ style-rules      [市场]           0.9.10 ○禁用      [权限][卸载]│   │
│ │ db-ro            [git badge-ghost] 0.3.2  ●启用      [权限][卸载]│   │
│ │ term-guard       [本地 badge-ghost]0.9.10 ●启用(由 agent 安装    │   │
│ │                                             badge-warning)      │   │
│ └──────────────────────────────────────────────────────────────┘   │
│  状态列 = toggle(toggle-success);来源徽标悬停 tooltip 显示来源地址  │
│                                                                      │
│ 行内「权限」展开(点击后 colspan 行):                                │
│ ┌──────────────────────────────────────────────────────────────┐   │
│ │ 声明权限: 读取数据库(只读) · 注册 MCP 工具 ×3 · 注入 hook:     │   │
│ │           SessionStart / UserPromptSubmit                      │   │
│ │ 注入范围: 全部流水线 runner(可在「生成配置」按 runner 细分)     │   │
│ │ 更新可用: 0.9.10 → 0.9.12  [查看变更] [更新](更新走安装确认流)   │   │
│ └──────────────────────────────────────────────────────────────┘   │
│                                                                      │
│ Tab=市场:                                                            │
│ ┌ 来源选择 select(mindforge ▾) ─── [刷新目录] ─────────────────┐   │
│ │ ┌ 卡片 grid md:grid-cols-2 ────────────────────────────────┐  │   │
│ │ │ mindforge-en  0.9.7   9 agents + 19 skills    [安装]     │  │   │
│ │ │ mindforge-zh-cn 0.9.7 (已安装,可更新)        [更新]      │  │   │
│ │ │ style-rules  0.9.10  写作风格 hook            [安装]     │  │   │
│ │ └──────────────────────────────────────────────────────────┘  │   │
│ └──────────────────────────────────────────────────────────────┘   │
└──────────────────────────────────────────────────────────────────────┘
```

### 4.3 权限声明模型(设计决策)

MindForge 式 manifest 无 permissions 字段,因此权限声明采用**「manifest 显式声明(有则展示)+ 内容物推导(无则扫描推导)」双轨**,并在确认流中如实标注推导来源:

| 权限项 | 推导规则 | 展示级别 |
| --- | --- | --- |
| 注入 hook | manifest 声明 hooks 事件(SessionStart 等) | 中风险(warning 色) |
| 注册 MCP 工具 | 含 mcp server 定义 → 列工具数 | 中风险 |
| 数据库访问 | mcp-db-ro 类工具 → 标注只读/读写 | 高风险(error 色只用于「写」) |
| 网络/文件写 | 显式声明或沙箱策略推导 | 高风险 |
| 仅 skills/agents(prompt) | 无 hooks/mcp | 低风险(info) |

【我的推断】上表为设计建议;Claude Code 生态 manifest 现状无统一 permissions 字段(已验证仓库样本),推导规则需与后端协议评审敲定。

### 4.4 安装确认流(modal)

```
┌─ dialog.modal ─────────────────────────────────────────────────┐
│ 安装插件: mindforge-zh-cn@mindforge                     [×]      │
│ ──────────────────────────────────────────────────────────────── │
│ 版本 0.9.7 · 作者 MindForge · 来源 market:mindforge               │
│ 描述:9 个子代理和 19 个技能,覆盖代码评审、前后端工程…            │
│                                                                    │
│ 安装后此插件将获得:                                                │
│  ⚠ 注入 hook:SessionStart / SubagentStart(影响所有会话开场)     │
│  ⚠ 注册 MCP 工具:3 个(term-dict 查询/标注/工作区)              │
│  ℹ 仅注入提示词与工具,不修改仓库文件                              │
│  (推导项标「由内容物推导」,声明项标「作者声明」)                 │
│                                                                    │
│ 生效范围:  [全部 runner ▾]  (Codex / Claude Code / 全部)          │
│ ☑ 安装后立即启用                                                  │
│ ──────────────────────────────────────────────────────────────── │
│                              [取消] [确认安装 btn-primary]         │
└────────────────────────────────────────────────────────────────────┘
```

交互规格:

| 元素 | 触发 | 状态变化 | 反馈 | 时长/曲线 |
| --- | --- | --- | --- | --- |
| 确认安装 | 点击 | 按钮 loading;成功:modal 关、列表乐观插入行(badge「启用」)、toast success「mindforge-zh-cn 已安装」 | 失败:modal 保持,按钮上方内联 error 文字(不用 toast,保留上下文) | loading 遮罩即时;>1s 显示「正在下载…→校验 manifest→注册」步骤文字 |
| 启用/禁用 toggle | 点击 | toggle 切换 + 行状态徽标同步;请求失败回滚 toggle | toast「已启用 / 已禁用」 | 150ms;乐观更新 |
| 卸载 | 点击 | confirmDialog「卸载将同时移除其 hooks 与 MCP 注册,确认?」;被流水线使用中时阻止并提示 | toast success | 即时 |
| 更新 | 点击 | 复用安装确认 modal,顶部加「当前 0.9.10 → 目标 0.9.12」diff 链接 | 同安装 | 同安装 |
| 添加来源 | 提交 git URL | 校验中 loading → 失败内联 error「无法读取 marketplace.json,请检查地址与凭证」;成功 toast + 市场目录刷新 | URL 校验失败输入框 error 边框 | 失焦即校验 |

### 4.5 无障碍与边缘场景(插件中心)

- 来源徽标均带文字(本地/市场/git),不单靠颜色;权限级别用「⚠/ℹ + 文字」双通道。
- 表格行操作键盘可达(Tab 序),toggle 为原生 switch 语义。
- 边缘场景:来源仓库不可达(市场 tab 该来源折叠 + error 徽标 + 重试);同名插件不同来源(名称列附来源徽标区分,卸载按实例);manifest 缺 version(显示「未知版本」badge-warning,仍可安装但确认流提示);插件文件校验失败(安装失败态,提供「重试」「查看错误详情」)。

---

## 5. 运行中插件审批:嵌入日志流的交互

### 5.1 位置与形态决策

- **内嵌日志流卡片,非全局弹窗**:审批依赖日志上下文(agent 刚说了为什么需要);弹窗会打断正在阅读的日志且多人协作时造成争抢。【行业趋势】参照 GitHub Required reviewers(审批内嵌 run 视图)与 Argo CD 同步审批模式。
- 同一时刻**至多一张审批卡片**挂起(后端 Interrupt 保证);审批期间流水线状态 = approval_wait,阶段条「编码」节点显示 warning + 「等审批」徽标。
- 审批卡片 = `alert` 样式升级卡(白底内嵌于深色终端区,强对比)+ 左侧 warning 色条;顶栏与主导航「执行流水线」项加全局徽标(离场用户召回)。

### 5.2 审批卡片状态机与规格

```
pending(待批) → approved(安装中) → installed(继续运行,卡片收起为 ✓ 行)
            └→ rejected(拒绝,卡片收起为 ✕ 行,流水线继续)
```

| 元素 | 触发 | 状态变化 | 反馈 | 时长/曲线 |
| --- | --- | --- | --- | --- |
| 卡片出现 | 后端 Interrupt 事件 | 日志流插入卡片;`role=alert` 播报「agent 请求安装插件 db-ro」;焦点移入卡片标题;顶栏 badge 计数 +1;浏览器标签页标题加「(1)」 | 卡片高度展开动画 | 200ms ease-out |
| 查看完整权限 | 点击 | 卡片内展开权限清单(§4.3 同款渲染) | 展开动画 | 150ms |
| 批准安装并继续 | 点击 | 按钮 loading;approved → 卡片转 success 收起为日志一行「已批准安装 db-ro v0.3.2(操作人:当前用户)」;写入审计;顶栏 badge -1;安装完成后日志行「db-ro 已就绪」 | toast success;失败则卡片转 error 提供「重试安装」「拒绝」 | loading 即时;安装进度走日志行 |
| 拒绝 | 点击 | confirmDialog 不需要(非破坏);卡片收起为「已拒绝(db-ro),agent 将收到拒绝原因」;流水线继续 coding;可选填一行拒绝理由(input,默认「人工拒绝」) | toast info「已拒绝,流水线继续」;badge -1 | 即时 |
| 审批人切换页面 | — | 状态持久(后端挂起);列表页该行 badge-warning「等审批」;返回时卡片仍在 pending | 顶栏 badge 持续 | — |

关键产品规则(需评审确认):
1. **拒绝不终止流水线**(用户控制感:agent 可换方案继续);若 agent 因此失败,失败原因归档在阶段 error。
2. 批准 = 安装 + 启用一次完成,插件中心同步出现该插件,标「由 agent 安装」(badge-warning),管理员可事后禁用——**禁用只影响后续流水线,不影响当前运行中实例**。
3. 审批必须人来做,无自动批准默认;自动批准若要做,放「生成配置」分区作为 runner 级策略(白名单插件名列表),不在本期。

### 5.3 线框(日志流中审批时序)

```
│ 12:06:38 [agent] 需要只读查询订单库来完成汇率换算逻辑          │
│ 12:06:41 [plugin] 请求安装 db-ro@mindforge v0.3.2              │
│ ┌───────────────────────────────────────────────────────────┐ │
│ │ ▌⚠ 插件安装请求                          等待你的批准      │ │
│ │ ▌ db-ro v0.3.2 · 来源 market:mindforge · 未安装            │ │
│ │ ▌ agent 理由: 只读查询订单库以完成汇率换算(点击可跳上下文) │ │
│ │ ▌ 将获得: ▸ 读取数据库(只读, 推导自 mcp-db-ro)             │ │
│ │ ▌          ▸ 注册 MCP 工具 1 个                            │ │
│ │ ▌ [查看完整权限]                                            │ │
│ │ ▌            [拒绝]        [批准安装并继续 btn-primary]     │ │
│ └───────────────────────────────────────────────────────────┘ │
│ (收起后) 12:06:58 [plugin] ✓ 已批准安装 db-ro(操作人 yuhao)    │
│ 12:07:20 [plugin] db-ro 已就绪,注册工具 db.query              │
│ 12:07:21 [agent] 继续编码…                                     │
```

---

## 6. 视觉规格(tokens 映射)

不新增自定义 token,全部映射到 daisyUI 语义变量(保证亮暗主题与未来高对比主题零成本):

| 语义 | token(daisyUI 类) | 用途 |
| --- | --- | --- |
| 页面底 / 卡片 / 边框 | bg-base-200 / bg-base-100 / border-base-300 | 延续现状 |
| 主行动 | btn-primary | 下发、批准、回填(每屏唯一) |
| 运行中 | badge-success + text-primary 数字 | 运行状态、阶段 done |
| 等待人工 | badge-warning / step-warning | 等审批、paused、未冻结 spec |
| 失败 | badge-error / step-error / text-error | 失败阶段、失败用例、终止按钮 |
| 信息/来源 | badge-info(市场)、badge-ghost(本地/git/类型) | 来源标记、低强调元数据 |
| 终端日志区 | bg-neutral text-neutral-content(暗);亮色主题下保持深底(终端心智)【我的推断】 | 日志流唯一允许的「非主题色块」 |
| 动效 | 150ms(微反馈)/ 200ms(容器)ease-out;呼吸点 2s 循环;全部尊重 prefers-reduced-motion | 新增动效仅此三类 |

---

## 7. 信息架构总图(文字版)

```
Sentia
├─ /login
└─ /(Layout: w-56 侧栏 + h-14 顶栏)
   ├─ /                仪表盘(新增:运行中流水线数卡片,点击跳列表)
   ├─ /features        功能列表(卡片新增徽标:流水线运行中 ▸ 跳详情)
   │   └─ /features/:id  FeatureDetail
   │                     ├─ Workflow 卡片(B1-B8,现状保留)
   │                     └─ 新增按钮「下发执行」→ /pipelines/new?feature=…&spec=vN
   ├─ /pipelines ★     执行流水线列表(汇总条 + 过滤 + 表格)
   │   └─ /pipelines/:id  详情(向导/运行/终态同路由)
   │                       ├─ 左栏阶段条(5 阶段 steps-vertical)
   │                       ├─ 右栏日志流(轮询增量 + 内嵌审批卡片)
   │                       └─ 页签:日志 / 测试结果 / 变更与回传
   ├─ /apis /redis-keys /test-cases /sprints /releases /chat   (现状不动)
   └─ /settings        设置页(二级侧栏 9 分区)
       ├─ integrations / repos / databases / probes / templates (现状)
       ├─ /settings/plugins ★  插件中心
       │    ├─ Tab 已安装(表格 + 权限展开 + 启停/卸载/更新)
       │    └─ Tab 市场(来源选择 + 目录卡片 + 安装确认 modal)
       └─ org / projects / audit (现状)
```

交互闭环:FeatureDetail(spec 冻结)→ 流水线向导 → 运行中(插件审批卡片 ⇄ 插件中心事后管理)→ 测试结果 → 回填 Feature(结果回流 B6/B7)。插件中心与流水线通过「由 agent 安装」徽标双向可追溯(卡片行点击跳转该流水线运行记录)。

---

## 8. 实施切分建议(非代码,供排期参考)

1. P0:流水线列表 + 详情骨架(阶段条/日志流/轮询契约)+ 下发确认 modal。
2. P0:插件中心「已安装」+ 安装确认流(权限声明渲染先行,推导规则可后补)。
3. P1:测试结果矩阵 + 回传 tab;暂停/恢复(顺带补 B-12)。
4. P1:日志流审批卡片 + 全局徽标召回。
5. P2:市场 tab 与多来源管理、SSE 升级、更新 diff 视图。

---

## 附:调查证据索引

- 路由与导航:`web/src/router.ts`、`web/src/views/Layout.vue`(menu 9 项)、`web/src/views/Settings.vue`(8 分区)
- 组件惯例:`web/src/views/APIs.vue`(侧栏徽标/表格/空态/modal)、`FeatureDetail.vue`(steps/gate/重跑/tabs)、`Chat.vue`(chat bubble)、`Dashboard.vue`(统计卡)
- 反馈体系:`web/src/ui/feedback.ts`、`web/src/ui/FeedbackHost.vue`、`web/src/api/http.ts`(错误自动 toast)
- 样式底座:`web/src/style.css`(Tailwind v4 + daisyUI)、`web/package.json`
- 后端上下文:`internal/workflow/engine.go`(B1-B8 + gate Interrupt + resume)、`docs/prd-frontend-alignment.md`(B-7/B-12 缺口、IA 主张)、`docs/superpowers/plans/2026-11-10-settings-ia-and-repo-group-attachment.md`(内嵌 modal 先例)
- 插件形态:`MindForge/.claude-plugin/marketplace.json`、`MindForge/plugins/*/.claude-plugin/plugin.json`、MindForge README(多 harness 安装方式)
