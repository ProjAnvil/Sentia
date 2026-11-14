# 成员开通与首登引导 UI 设计规格（2026-11-13）

> 范围：首次使用引导页（空态向导）+ 职能预设（preset）开通成员 + 初始密码明文展示 + 成员首登强制改显示名/密码。
> 性质：UI/UX 设计规格，框架无关行为契约（Vue 3 + daisyUI 5 + Tailwind v4 落地）。
> 关联：PRD 由 PM 并行编写；本文档中「后端行为契约」（§3.1）是前端消费视角的最小约定，供 PRD / 后端对齐。

---

## 修订记录

- **2026-11-14**：按产品拍板落实 4 条——
  1. **密码改后端生成、卡上不预览**：预设卡去掉密码框/眼标/预生成交互，流程为「补 email → 点『开通』（`POST /users {generate_password:true}`）→ 响应回传 `initial_password` → 该行立即明文回显 + 复制」；「换一个」改为开通后的「重新生成」（`POST /users/{id}/password`，行内回显新密码）；密码形式为 5 个英文短词 `-` 连接（好念好抄）；邀请 modal 默认「自动生成」开关、手填收进高级折叠；汇总表与人员页查看交互不变（§1、§3.1、§3.2、§4.2、§4.3、§4.5、§5、§7、§8、§9）。
  2. **状态字段统一改名**：`must_change_credentials` 与列表 `credential_state: 'pending'|'changed'` 全部收敛为 `credential_state: 'init' | 'normal'`，守卫条件 `credential_state === 'init'`，徽标文案改「待首次设置 / 已就绪」；自助改密端点保持与 PRD 对齐的 `POST /api/users/me/credentials`（§1、§3.1、§4.4、§4.6、§7、§11）。
  3. **i18n**：命名空间确认全小写 `onboard.* / preset.* / firstlogin.*`；密码相关键按词组形式与新流程增删（§7）。
  4. **预设卡组调整**：「开发」卡 = development + architect（架构随卡开通，不单设卡），卡片副文案体现「含架构职能」（§0.1、§4.2、§7）。

---

## 0. 全局决策

### 0.1 术语与命名（DR）

- **「职能预设」英文一律用 preset**，全站避开已被「模板中心」（`tpl.*`、/settings/templates）占用的 template 一词。新 i18n 命名空间：`onboard.*`、`preset.*`、`firstlogin.*`；新增公共键进 `common.*`；人员页增量键进 `org.*`。
- 5 个预设与内置组对应（组名 = DB 英文 key，i18n `group.*` 显示；「开发」卡对应 development + architect 双组，架构不单设卡——2026-11-14 拍板）：

| preset key | 预填显示名（zh） | 组（DB key） | 图标建议（内联 SVG，lucide 风格 stroke） |
|---|---|---|---|
| `product` | 产品经理 | `product` 产品 | clipboard-list（需求清单） |
| `project_admin` | 项目管理 | `project_admin` 项目管理 | gantt-chart / kanban（排期） |
| `development` | 开发 | `development` 开发 + `architect` 架构（架构随卡开通，不单设卡） | code（`</>`） |
| `testing` | 测试 | `testing` 测试 | flask-conical（试管） |
| `operations` | 运维 | `operations` 运维 | server（机架） |

  图标为 24×24 单色 stroke、`stroke="currentColor"`、`aria-hidden="true"` 装饰用法。项目未引图标库，为不新增依赖建议内联 SVG。【我的推断】

### 0.2 视觉红线继承（P0 规格 §1.2，改结构前必读）

- 只允许使用已在用的 daisyUI 类：`card / table / badge / btn / modal(dialog) / toast / alert / fieldset / input / select / steps / menu / join / loading / skeleton` 等。**注意：`hero`、`swap` 不在允许清单**——引导页不用 hero 类，用 `min-h-screen bg-base-200` + 居中 card（与 Login.vue 同构）；密码可见性切换用 `join` 内 btn + 图标切换实现，不用 swap。【已验证惯例：允许类清单见 P0 规格 §1.1】
- 按钮 loading：`<span class="loading loading-spinner loading-sm">`；页面首载用 `PageSkeleton`，行内/按钮用 spinner；页面数据失败一律 inline `ErrorState` + 重试，toast 只播报操作结果；错误文案自然语言（`errMsg(e)` + 指引），无错误码裸奔。
- **本设计不新增全局 design token**，不改变视觉风格（沿用 §6 语义类清单）。

### 0.3 与 Dashboard 首用 checklist 的关系（防双重引导）

| | `/onboard` 引导页（本规格新增） | Dashboard checklist 卡（现有，Dashboard.vue:16-34） |
|---|---|---|
| 职责 | 团队冷启动「一次性」分支决策（录入方式二选一） | 配置进度「持续性」清单（6 步、逐步勾选） |
| 触发 | 登录后 `first_run=true` 且未跳过时强制经过一次 | Dashboard 常驻，`done` 后自动消失 |
| 数据源 | 登录响应 / `/onboarding` 新增 `first_run` 字段 | 现有 `GET /onboarding` steps |
| 关系 | 结束（含跳过）后落到 checklist 继续引导；checklist「邀请团队成员并分组」步完成条件（非 admin 用户 > 0）正是 preset 分支的直接产出 | 不改动；P1 建议：该步未完成时卡片下方加一行「按职能快速开通 →」链接到 `/onboard?step=preset`（键 `dash.presetShortcut`，见 §7） |

「稍后再说」后再次进入入口共两处：① 人员管理页工具栏「按职能开通」按钮（打开 modal 版 preset 流，见 §4.4）；② P1 的 Dashboard checklist 链接。

### 0.4 引用与置信度

- daisyUI 5 组件清单（steps/join/badge/modal 均在 v5）：daisyUI 官方仓库 `skills/daisyui/SKILL.md`。【已验证惯例】
- 首登强制改密常见于「管理员分发明文初始密码」的补偿控制（Auth0 社区把强制 reset 视为明文分发的伴随反模式补救）：community.auth0.com/t/92088。【行业趋势】
- NIST SP 800-63B Rev.4（2025-08）：最小 8 字符、支持长口令、允许粘贴、不强制组成规则、不做周期性轮换（首登改密属一次性事件，不违背）：netwrix.com/en/resources/blog/nist-password-guidelines、securityboulevard.com NIST SP 800-63B Rev.4 密码更新文。【已验证惯例】
- modal 三要素（遮罩/触发/焦点陷阱）：saasfactor.co modal UX。本产品 AppModal 已具备。【已验证惯例】

---

## 1. 用户流程（文字版流程图，标注 页面/路由 vs modal）

```
【管理员线】
(1) /login 登录页【路由页，现有】
      │ 登录成功；响应新增 first_run / credential_state 两标志（§3.1）
      ▼
(2) 路由守卫判定（router.beforeEach 扩展）
      ├─ first_run=true 且 localStorage 未标记跳过
      │        ▼
      │  (3) /onboard 空态引导页【路由页，新增；Layout 之外】Step1 选择方式
      │        ├─「套用职能预设」──────▶ (4) Step2 预设配置【同路由内部 step，不新增路由】
      │        │      └─ 每卡补 email 后点「开通」：POST /users {generate_password:true}
      │        │         → 响应回传 initial_password（词组）→ 行内明文回显（复制/重新生成）
      │        │                ▼
      │        │        (5) Step3 开通完成页【同路由内部 step】凭据明文汇总
      │        │                └─「进入仪表盘」/「去人员管理」──▶ (9)
      │        ├─「逐个手动录入」──────▶ (6) /settings/org 人员 tab【路由页，现有】
      │        │      ├─ 空态引导文案（§4.4）
      │        │      ├─「邀请人员」modal 逐个创建【AppModal，现有改造；默认自动生成】
      │        │      └─「按职能开通」modal（再次进入入口①）【AppModal，新增】
      │        └─「稍后再说」写 localStorage 标记 ──▶ (9) / Dashboard（checklist 卡继续引导）
      └─ first_run=false ──────────────▶ (9) / 主应用（Layout）

【成员线】
(7) /login 登录成功（credential_state === 'init'）
      └─ 守卫强制重定向 ▶ (8) /first-login 首登改凭据页【路由页，新增；Layout 之外；不可关闭】
               └─ 保存成功（POST /api/users/me/credentials → toast + 过场）──▶ (9) / 主应用
               └─ 唯一逃生口：「退出登录」回 /login

【后续回看】
人员管理页「初始密码」列：仅 credential_state='init'（成员完成首次设置前）且 org:write 可见；
成员完成首次设置后 → 徽标翻绿「已就绪」，明文查看入口消失（服务端也不再返回）。
```

守卫优先级：`无 token → /login`（现有）＞ `credential_state === 'init' → /first-login` ＞ `first_run 且未跳过 → /onboard` ＞ 目标路由。

---

## 2. 信息架构

### 2.1 路由变更

| 路由 | 类型 | 说明 |
|---|---|---|
| `/onboard` | 新增，Layout 之外全屏页 | 内部三步状态机（choose → preset → done）；`?step=preset` 支持深链直达第二步（Dashboard 回流入口用） |
| `/first-login` | 新增，Layout 之外全屏页 | 不可跳过；守卫兜底 |
| `router.beforeEach` | 扩展 | 见 §1 优先级；判定数据来自 auth store（登录 / `/me` 时缓存两标志） |
| localStorage | 新增 key | `sentia_onboard_dismissed`（值 `'1'`，点「稍后再说」时写入；first_run 变 false 后不再读） |

### 2.2 共享组件（新增，均为轻量纯前端）

| 文件 | 职责 | 行为契约 |
|---|---|---|
| `web/src/ui/PasswordInput.vue` | 密码输入 + 眼睛切换（首登页新密码/确认、邀请 modal 高级手填共用） | props：`modelValue`、`autocomplete`；emits：`update:modelValue`。内部仅明/密切换（`aria-pressed`）；生成/复制职责移除——密码由后端生成，明文行单独展示（§3.2 修订） |
| `web/src/ui/PresetProvision.vue` | 预设卡（补 email → 开通）+ 已开通明文列表 + 结果表（Step2+Step3 整体） | props：`mode: 'page' \| 'modal'`（modal 模式隐藏 steps 条、宽度自适应）；emits：`done(results: ProvisionedUser[])`、`close`。内部状态机见 §5.1。`ProvisionedUser = { id, email, name, groups, initial_password }`——密码仅来自服务端响应，前端不生成 |
| `web/src/ui/CredentialCell.vue` | 人员表内「初始密码」单元格（掩码/查看/复制） | props：`user`（含 `credential_state`）；emits 无（内部自取 `GET /users/{id}/initial-password`）。掩码 `••••••••` 默认，「查看」即时拉取明文，30s 自动回掩码 |

### 2.3 宿主关系

- `views/Onboard.vue`（路由页）= steps 条 + Step1 两张选项卡 + 内嵌 `PresetProvision mode="page"`。
- Org 人员 tab 工具栏「按职能开通」= `AppModal :open :title :maxW="'max-w-3xl'"` 内嵌 `PresetProvision mode="modal"`，完成后 toast + 列表刷新。

---

## 3. 后端行为契约（前端消费视角，供 PRD 对齐）

### 3.1 数据标志

| 端点 | 变更 |
|---|---|
| `POST /login`、`GET /me` | 响应各新增 `first_run: boolean`（非 admin 用户数 = 0）与 `credential_state: 'init' \| 'normal'`（'init' = 初始密码尚未由本人重设；守卫条件 `credential_state === 'init'`）。auth store 登录/me 时缓存，守卫与 Layout 消费 |
| `POST /users` | 新增 `generate_password: true` 选项：服务端生成初始密码并在响应回传 `initial_password` 与新用户 `id`（预设卡「开通」与邀请 modal 默认路径；不传则沿用现有手填密码 body） |
| `GET /users` | 行新增 `credential_state: 'init' \| 'normal'`（admin 自身为 'normal'/不适用） |
| `GET /users/{id}/initial-password`（新增） | 仅 `credential_state='init'` 且调用者 org:write 时返回 `{password}`（词组明文）；否则 PERM_DENIED / NOT_FOUND。明文不进列表接口，逐次按需取 |
| `POST /users/{id}/password`（现有重置，兼作「重新生成」） | 重置后 `credential_state` 置/回到 `'init'`（成员仍须首登设置）；请求可带 `generate_password: true`，由服务端生成并回传新 `initial_password`（预设行「重新生成」用） |
| `POST /api/users/me/credentials`（新增，与 PRD §6.2 对齐） | body `{name, new_password, old_password?}`（`credential_state='init'` 时 `old_password` 可省）；校验 new_password ≠ 初始密码（服务端校验，前端同规则预检）、≥8 字符；成功后 `credential_state` → `'normal'`、清空 `initial_password` 明文列；审计 `user.credentials.self_update` |
| 审计 | 建议新增 `credential.view`（谁在何时查看了明文）与 `credential.regen`（重新生成），与现有 `auth.login` 等同格式 |

### 3.2 密码生成（后端生成，前端只展示）【2026-11-14 修订】

- 形式：**5 个英文短词以 `-` 连接**（如 `harbor-mango-quiet-linen-paper`）——词组好念、好抄、可口述交付，成员手输不易错。词表与强度论证以 PRD 为准，本规格不重复约定。
- 生成时机：一律服务端（`POST /users {generate_password:true}` 开通、`POST /users/{id}/password {generate_password:true}` 重新生成），明文只在响应中一次性回传；**前端不做任何本地生成**，只在已开通行、汇总表、人员页查看点展示。
- 「重新生成」（原「换一个」）= 服务端重置并回传新词组，行内即时回显；重置后 `credential_state` 保持/回到 `'init'`。
- NIST 800-63B Rev.4 要求不变：首登新密码 ≥8 字符、允许粘贴、无组成规则（见 §4.6）。

---

## 4. 屏设计（线框 + 组件选型 + 要点）

### 4.1 `/onboard` Step1 选择方式

```
┌────────────────────────────────────────────────────────────────────┐
│                     bg-base-200 · min-h-screen · 垂直居中            │
│                                                                    │
│          ┌──────────────────────────────────────────┐              │
│          │  ● 选择方式 ──○ 配置预设 ──○ 完成          │ (steps)      │
│          └──────────────────────────────────────────┘              │
│                                                                    │
│                  欢迎使用 Sentia                     (h1 text-3xl)  │
│          系统里还没有其他成员——选一种方式把团队加进来 (text-base-content/60)│
│                                                                    │
│  ┌───────────────────────────┐  ┌───────────────────────────┐      │
│  │ [badge-ghost 逐个手动录入] │  │ [badge-primary 推 荐]     │      │
│  │  (icon: 表单/铅笔 24px)    │  │  (icon: users 24px)       │      │
│  │                           │  │                           │      │
│  │ 逐个手动录入 (card-title)  │  │ 套用职能预设 (card-title)  │      │
│  │ 去人员管理页自己填邮箱、    │  │ 选职能、补邮箱，一键开通；    │      │
│  │ 姓名与初始密码，一次一人。  │  │ 密码自动生成、当场可复制。    │     │
│  │                           │  │                           │      │
│  │ [去人员管理 (btn-outline)] │  │ [开始配置 (btn-primary)]   │      │
│  └───────────────────────────┘  └───────────────────────────┘      │
│                                                                    │
│                          「稍后再说」(link · text-base-content/60)   │
│     可稍后在「设置 → 人员管理」或仪表盘引导卡继续 (text-xs /50)        │
└────────────────────────────────────────────────────────────────────┘
```

组件选型：两张选项卡 = `card card-border bg-base-100`（预设卡 `border-primary/40` + 右上 `badge badge-primary` 推荐），整卡为单个 `<button>`（内嵌内容，无嵌套交互元素，键盘一次 Tab 即达）；顶部进度 = `ul.steps.steps-sm`（daisyUI steps，aria 用 `<ol>` + `aria-current="step"`）。
视觉层级：每屏一个主 CTA——预设卡用 primary 按钮与 primary 边框占主权重；手动卡 outline 降权；「稍后再说」为最弱 link。【已验证惯例】

### 4.2 `/onboard` Step2 配置预设（PresetProvision 主体）【2026-11-14 修订：卡上不再有密码框/眼标/预生成——密码由后端在开通时生成并回传，行内明文回显】

```
┌──────────────────────────────────────────────────────────────────────┐
│ ○ 选择方式 ──● 配置预设 ──○ 完成                      [← 上一步 ghost] │
│ 配置职能预设 (h2)                                                      │
│ 补上成员邮箱即可；显示名与角色组已按职能预填，可修改。(hint text-xs)     │
│                                                                      │
│ ┌───────────────┐ ┌───────────────┐ ┌───────────────┐               │
│ │(icon) 产品经理 │ │(icon) 项目管理 │ │(icon) 开发     │  ← 5 卡网格   │
│ │[badge-ghost 产品]│ │[badge-ghost 项目管理]│ │[badge 开发][badge 架构]│ lg:3列     │
│ │显示名[产品经理_]│ │显示名[项目管理_]│ │含架构职能(text-xs)│ md:2列     │
│ │邮箱  [________]│ │邮箱  [________]│ │显示名[开发___] │  base:1列   │
│ │               │ │               │ │邮箱  [______] │               │
│ │ [开通 (btn-xs outline,邮箱有效才 enabled,点击 loading)]              │
│ └───────────────┘ └───────────────┘ └───────────────┘               │
│                                                                      │
│ 已开通（2）(h3) — 初始密码由系统生成，行内为词组明文                     │
│ ┌────────────────────────────────────────────────────────────────┐   │
│ │产品经理 pm@x.com  [badge 产品] harbor-mango-quiet-linen [📋][重新生成]│
│ │开发     dev@x.com [badge 开发·架构] mango-quiet-paper… [📋][重新生成]│
│ └────────────────────────────────────────────────────────────────┘   │
│                            [ 查看凭据汇总 → (btn-primary, n≥1 enabled)]│
└──────────────────────────────────────────────────────────────────────┘
```

要点：
- 每卡 = `card card-compact bg-base-100`；卡内仅两输入（显示名预填可改、邮箱）+「开通」按钮（`btn btn-xs btn-outline`，邮箱格式通过才 enabled）。**卡上无任何密码元素**（修订 1）。
- 「开通」点击 → 按钮 loading → `POST /users {email, name, groups, generate_password:true}` → 成功：行插入下方「已开通」列表，**词组明文直出** + 复制 + 「重新生成」；失败（邮箱占用/网络）：按钮复位，卡下 inline 错误，不产生列表行。
- 「已开通」列表行：`table table-zebra table-sm`；密码列 `font-mono` 明文（本屏即交付屏，不做掩码）；「重新生成」`btn btn-xs btn-ghost` → `POST /users/{id}/password {generate_password:true}` → 行内替换新词组 + toast `preset.regenDone`。此处不提供删除（删人走人员页现有确认流）。
- 开发卡带双组徽章 `[开发][架构]` + 副文案 `preset.roleIncludeArchitect`（含架构职能），架构不单设卡（拍板 4）。
- 主 CTA「查看凭据汇总」→ Step3（n≥1 才 enabled）；modal 宿主（人员页「按职能开通」）同构，done 事件携带 results。

### 4.3 `/onboard` Step3 开通完成页（凭据汇总）

```
┌────────────────────────────────────────────────────────────────────┐
│ ○ 选择方式 ──○ 配置预设 ──● 完成                                     │
│ ✔ 开通完成 (h2 · text-success) — 3 个账号已创建                       │
│                                                                    │
│ ┌────────────────────────────────────────────────────────────────┐ │
│ │ ⚠ (alert-warning) 初始密码以明文展示，请当面或经内部可信渠道交给    │ │
│ │   成员本人；成员首次登录时会被要求修改显示名与密码，此后不再显示。  │ │
│ └────────────────────────────────────────────────────────────────┘ │
│ ┌────────────────────────────────────────────────────────────────┐ │
│ │显示名    邮箱         组          初始密码(font-mono)     状态     │ │
│ │产品经理  pm@x.com     产品     harbor-mango-quiet-linen [📋][待首次设置|黄]│
│ │项目管理  pj@x.com   项目管理   mango-quiet-linen-paper [📋][待首次设置|黄]│
│ │开发      dev@x.com  开发·架构  quiet-linen-paper-harbor [📋][待首次设置|黄]│
│ └────────────────────────────────────────────────────────────────┘ │
│ [复制全部凭据 (btn-outline)]                  [进入仪表盘 (btn-primary)]│
└────────────────────────────────────────────────────────────────────┘
```

要点：
- 本页密码**明文直出**（这是「复制交付」目的屏，不做默认掩码）。表格 `table table-zebra table-sm`，密码列 `font-mono` + 行级复制按钮 + 「重新生成」（与 Step2 同一行件；重新生成后本行与 Step2 列表同步）。
- 状态列徽标文字化（不靠颜色单独表达）：全部行 `badge badge-warning badge-sm 待首次设置`——本页只汇总已开通成功者，开通失败不产生数据行（失败重试在 Step2 卡上进行）。
- 「复制全部凭据」格式（纯文本，方便贴 IM）：

```
Sentia 账号凭据（请妥善保管，首登后请立即修改密码）
产品经理  pm@x.com  初始密码: harbor-mango-quiet-linen
项目管理  pj@x.com  初始密码: mango-quiet-linen-paper
登录地址: <当前 origin>/login
```

- 次级动作「去人员管理」放 outline 链接（页脚，图略）。

### 4.4 人员管理页（/settings/org · 人员 tab）改造

```
┌ 人员管理 ────────────────────────────────────────────────────────────┐
│ [邀请人员 (btn-primary)] [按职能开通 (btn-outline btn-sm)]            │
│ ⓘ 初始密码仅管理员可见，请线下交付给成员本人 (text-xs /50)            │
│ (users 为空时) 还没有成员——逐个「邀请人员」，或「按职能开通」快速创建。│
│ ┌──────────────────────────────────────────────────────────────────┐│
│ │姓名     邮箱        组       凭据状态           初始密码    操作   ││
│ │产品经理 pm@x.com   产品  [待首次设置|黄] harbor-mango-… [👁][📋] 编辑 删││
│ │开发     dev@x.com  开发·架构 [已就绪|绿]          —        编辑 删 ││
│ │admin    admin@s…  —     [—|badge-ghost]          —         —     ││
│ └──────────────────────────────────────────────────────────────────┘│
└──────────────────────────────────────────────────────────────────────┘
```

规则：
- 「初始密码」列仅当行 `credential_state='init'` 且当前用户 `org:write` 时渲染（后端也以独立端点兜底，前端隐藏不是唯一防线）；单元格 = CredentialCell：掩码 + 「查看」（首次点击才调 `GET /users/{id}/initial-password`，之后 30s 自动回掩码；展示的即词组明文）+ 复制。
- 「凭据状态」列徽标：`'init'` → `badge-warning 待首次设置`；`'normal'` → `badge-success 已就绪`；admin 行不适用（`—`）。
- 「按职能开通」按钮：打开 AppModal（max-w-3xl）内嵌 PresetProvision(mode=modal)，完成 emit done → 关闭 + toast `preset.toastCreated`（含人数）+ 列表刷新。这是 preset 流的**再次进入入口①**。
- 工具栏下方固定一行权限提示文案（不随行 hover 出现，保证管理员交付凭据时始终看到警示）。

### 4.5 邀请人员 modal 改造（与 preset 流对齐）【2026-11-14 修订：默认自动生成，手填收进高级折叠】

```
┌ 邀请人员 (AppModal) ──────────────────────────────┐
│ * 为必填                                           │
│ 邮箱*   [____________________________]            │
│ 姓名*   [____________________________]            │
│ 组      [✓]开发 [ ]产品 [ ]测试 [ ]运维 [ ]…      │
│ 初始密码                                          │
│ [toggle ✓ 默认开] 自动生成 —— 创建后于人员列表查看  │
│ ▸ 高级：手动指定密码 (collapse，关闭自动生成后展开) │
│    └ 手填 input（此时必填，org.errPassword 校验）  │
│ ⓘ 自动生成的密码为好念的英文词组，请线下交付成员     │
│                        [取消 (btn)] [创建 (btn-primary)] │
└───────────────────────────────────────────────────┘
```

- 「初始密码」默认走**服务端自动生成**（toggle 默认开，创建即 `POST /users {generate_password:true}`，modal 内无密码预览）；关闭自动生成后展开「高级：手动指定密码」折叠区，手填路径恢复必填校验（`org.errPassword` 键继续服役）。
- 创建成功 toast 附带提醒（`org.inviteCreatedHint`）：「账号已创建，请将凭据线下交给成员」；凭据于人员列表该行 `'init'` 态查看（§4.4）。

### 4.6 `/first-login` 首登强制改凭据

**决策：全屏路由页（非 modal），且无任何关闭途径；唯一逃生口是「退出登录」。**

理由：
1. **不可绕过必须在守卫层**：modal 只遮当前页，用户改 URL 即绕过；路由 + `beforeEach` 兜底（任何深链、刷新、后退都拉回 /first-login）才是强制语义。【已验证惯例：StackOverflow/常见 CMS 实现均为登录后重定向专页】
2. **modal 自带「可关闭」的视觉预期**（X / Esc / 点遮罩），出现一个关不掉的 modal 是反直觉设计语言；全屏页天然表达「这是进入应用的前置条件」。Auth0 社区亦指出该环节源于明文分发密码，属必要补偿控制，应以最明确的形态呈现。【行业趋势】
3. 表单 3 字段 + 强度条 + 规则提示，全屏有空间；移动端键盘弹出时 modal 更局促。
4. 视觉与 /login 同构（bg-base-200 + 居中 card），登录 → 改凭据是同一条 auth 动线，层级连续。

```
┌────────────────────────────────────────────────────┐
│              bg-base-200 · min-h-screen · 居中       │
│   ┌──────────────────────────────────────────┐     │
│   │ Sentia                        (title)    │     │
│   │ 首次登录，请完善你的账号        (h1)      │     │
│   │ 初始密码由管理员分发。请把显示名改成你的   │     │
│   │ 称呼，并设置一个只有你知道的新密码。       │     │
│   │                                          │     │
│   │ 显示名*   [张三______________]           │     │
│   │ 新密码*   [______________] join:[👁]     │     │
│   │           ▓▓▓░░░░ (progress 强度,sm)     │     │
│   │           ✓ 至少 8 个字符                │     │
│   │           ○ 不能与初始密码相同            │     │
│   │ 确认新密码* [______________] join:[👁]    │     │
│   │ (错误时) role=alert 红字一句             │     │
│   │                                          │     │
│   │        [ 保存并进入 (btn-primary w-full) ]│     │
│   │        退出登录 (link text-xs, 唯一逃生口) │     │
│   └──────────────────────────────────────────┘     │
└────────────────────────────────────────────────────┘
完成过场：提交成功 → 按钮 ✓ → 500ms → toast「已更新，欢迎加入！」→ push('/')
```

- 表单：显示名（预填当前 `user.name`，必填）、新密码、确认新密码。**不验旧密码**（PM 默认）：初始密码本应作废，且是「只有管理员和你知道」的共享秘密，验它无增量安全；该判断由服务端 `credential_state='init'` 一次性窗口兜底（窗口内账号能做的只有这一件事）。若安全评审后续要求验旧，布局在「新密码」上方加一字段即可，已预留。
- 密码规则（NIST 800-63B Rev.4）：≥8 字符、允许粘贴、无组成规则、不得与初始密码相同（前端预检 + 服务端强校验）；强度条 `progress progress-primary progress-sm`（长度分档，不做花式熵动画）。
- 会话过期提交 → 401 → 跳 `/login?redirect=/first-login`，文案 `firstlogin.stale`。

---

## 5. 交互规格（状态机 + 微交互）

### 5.1 状态机

**OnboardPage**：`judge(loading→ready|error)` → `choose` →（手动：离开 / 预设：`configure`，开通在卡上逐次即时完成）→ `done`；任意时刻「稍后再说」（choose 阶段）→ `dismissed` → 离开。judge 失败 = 全页 ErrorState + 重试（四态契约）。

**PresetCard（每卡）**：`empty` →（邮箱格式通过）`ready`；「开通」→ `creating(按钮 loading)` → 成功：行落入「已开通」列表（服务端回传词组明文回显）并清空邮箱回 `empty`（显示名保留预填值，方便连续加同类）| 失败：卡下 inline 错误 + 回 `ready`。邮箱非法：开通 disabled + blur 时 inline 错误。

**ProvisionedRow（已开通行）**：`created（词组明文 + 复制 + 重新生成）` →（重新生成）`regenerating(行内 loading-spinner)` → 新词组替换 + toast → `created`。无 queued/failed 行态——开通在卡上即时完成，失败不产生数据行（失败态见 PresetCard）。

**CredentialCell**：`masked` →（查看，惰性 fetch）`revealed` →（30s 计时 | 手动隐藏）→ `masked`；fetch 失败 → toast 错误 + 保持 masked。

**FirstLoginPage**：`idle` → `submitting` → `success(过场→redirect)` | `error(inline + 回 idle)`；字段级校验 blur + 提交时全检。

**邀请 modal**：沿用 useForm 现有模式；「初始密码」默认自动生成（无输入项），仅「高级：手动指定」路径出现 PasswordInput 且必填校验生效。

### 5.2 微交互四段式

| # | 元素 | 触发器 → 规则 → 反馈 → 循环/模式 |
|---|---|---|
| M1 | 选项卡（Step1 两卡） | hover/focus-visible → 仅指针设备 hover；卡片 `shadow-sm→shadow-md` + `-translate-y-0.5`、预设卡边框 `border-primary/40→border-primary` → 150ms ease-out → 单次；focus 态同款 ring（hover 与 focus 同权） |
| M2 | 密码眼睛切换 | click → `aria-pressed` 翻转 + input type 切换 + 图标换 → 图标 100ms opacity 交叉 → 单次；`prefers-reduced-motion` 下无动画仅切换 |
| M3 | 复制按钮 | click → clipboard.writeText → toast `common.copied`（success）+ 按钮文字「复制→已复制」2s 后还原 → 200ms ease-out → 单次；失败（权限/非安全上下文）→ toast `common.copyFailed` 引导手动选择 |
| M4 | 重新生成（已开通行） | click → 行内按钮 loading → `POST /users/{id}/password {generate_password:true}` → 新词组替换行内明文 + toast `preset.regenDone` → 150ms ease-out → 可多次 |
| M5 | 开通行插入 | 开通响应返回 → 「已开通」列表顶部插入行（词组明文直出），height+opacity 展开 → 150ms ease-out → 可重复；reduced-motion 下仅 opacity |
| M6 | 卡「开通」按钮 | click → disabled + loading-spinner → 成功：✓ 300ms 后复位（可继续开通下一人）；失败：卡下 inline 错误 → 100ms 内反馈 → 可重试；aria-live polite 播报「{name} 开通成功，初始密码已生成」或失败原因 |
| M7 | CredentialCell 自动回掩码 | revealed 30s 无操作 → 自动回 masked（无 toast，静默）→ 无动画 → 循环可再查看 |
| M8 | 首登提交 | click → 按钮 disabled+spinner → 成功：按钮 ✓ 500ms 后 redirect + toast；失败：表单下方 role=alert 红字 → 100ms 内反馈 → 单次/可重试 |
| M9 | 步骤切换（Step1→2→3） | steps 条当前步 `step-primary` 填充过渡 + 内容区淡入 → 150ms ease-out → 单向（Step2 有「上一步」） |

反馈及时性核对：所有 click 100ms 内有可见状态变化（disabled/spinner/行插入）；「开通」为单卡一次 POST（预期 <1s，按钮 spinner 即时反馈），无整批等待，不需要骨架屏。

### 5.3 错误处理与用户控制感

- 错误预防优先：卡「开通」按钮随邮箱校验 disabled；主 CTA「查看凭据汇总」n=0 disabled；新密码确认不一致即时提示（不等到提交）。
- 可撤销优于确认弹窗：开通前一切输入可自由修改；开通后误开的人走人员页删除（保留现有 confirmDialog），引导页不设「移除」以防误删真实账号。
- 强制页的用户控制感：/first-login 不可跳过但**可退出**（退出登录），不让用户被困。
- AI/生成内容条款不适用（密码为服务端随机生成，非 AI 生成；「重新生成」即拒绝并重生成，不丢任何用户输入）。

---

## 6. 视觉规格（沿用，不新增 token）

| 类别 | 取值（全部沿用现状） |
|---|---|
| 语义色 | `primary`（主 CTA/推荐徽标/步骤填充）、`success`（开通成功、已就绪、完成 ✓）、`warning`（待首次设置徽标、安全提示 alert）、`error`（行失败、校验文案、input-error） |
| 间距 | 页面级 `space-y-4`、卡内 `gap-3`、网格 `gap-3`（8px 基数，现状） |
| 圆角/阴影 | `card shadow-sm`（hover `shadow-md`，仅 M1）、`rounded`（daisyUI 默认） |
| 字体 | 标题 `font-bold text-3xl`（h1）/`text-xl`（h2）；正文 `text-sm`；hint `text-xs text-base-content/50`；密码一律 `font-mono` |
| 动效 | 时长 100ms（状态切换）/150ms（位移、淡入）/200ms（徽标替换）；曲线统一 `ease-out`；全部尊重 `prefers-reduced-motion`（位移降级为 opacity） |
| 布局 | /onboard、/first-login：`min-h-screen bg-base-200` + 内容 `max-w-4xl`/`max-w-md` 居中（Grid 定页面骨架）；预设卡网格 `grid gap-3 md:grid-cols-2 lg:grid-cols-3`（容器自适应：卡内输入在窄容器全宽）；表格移动端 `overflow-x-auto`，凭据汇总表在 <md 建议行卡片化（`sm:flex` 重排）或维持横向滚动（P0 允许下限） |
| 触控目标 | 移动端主按钮用默认 `btn`（≥44px 高）；`btn-xs` 仅桌面表格行内动作，移动端表格动作列改 `btn-sm` |

---

## 7. i18n 键清单（zh-CN / en-US 键集一致，全部新增键）

命名空间规则沿用 i18n 规格：en 为 DB 基准、zh 为显示层翻译；`{n}` 为命名参数。以下按键集分组，两文件同步落。命名空间统一小写：`onboard.* / preset.* / firstlogin.* / org.* / common.*`（2026-11-14 确认无大写混用）。

### 7.1 `onboard.*`

| key | zh-CN | en-US |
|---|---|---|
| `onboard.title` | 欢迎使用 Sentia | Welcome to Sentia |
| `onboard.subtitle` | 系统里还没有其他成员——选一种方式把团队加进来 | No other members yet — pick a way to bring your team in |
| `onboard.stepChoose` | 选择方式 | Choose |
| `onboard.stepConfigure` | 配置预设 | Configure |
| `onboard.stepDone` | 完成 | Done |
| `onboard.optionManualTitle` | 逐个手动录入 | Enter members manually |
| `onboard.optionManualDesc` | 去人员管理页自己填邮箱、姓名与初始密码，一次一人。 | Go to Members and fill in email, name and initial password yourself, one at a time. |
| `onboard.optionPresetTitle` | 套用职能预设 | Apply role presets |
| `onboard.optionPresetDesc` | 选职能、补邮箱，一键开通，密码自动生成、当场可复制。 | Pick a role, add an email and create the account in one click — the password is generated for you. |
| `onboard.recommended` | 推荐 | Recommended |
| `onboard.goManual` | 去人员管理 | Open Members |
| `onboard.goPreset` | 开始配置 | Get started |
| `onboard.later` | 稍后再说 | Maybe later |
| `onboard.laterHint` | 可稍后在「设置 → 人员管理」或仪表盘引导卡继续 | Continue later from Settings → Members or the dashboard guide |

### 7.2 `preset.*`（含 Step2/Step3/modal 宿主共用）【2026-11-14 随「后端生成」流程重写】

| key | zh-CN | en-US |
|---|---|---|
| `preset.title` | 配置职能预设 | Configure role presets |
| `preset.hint` | 补上成员邮箱即可；显示名与角色组已按职能预填，可修改。 | Just add each member's email; display name and role group are pre-filled and editable. |
| `preset.name` | 显示名 | Display name |
| `preset.email` | 邮箱 | Email |
| `preset.emailPh` | name@company.com | name@company.com |
| `preset.role.product` | 产品经理 | Product Manager |
| `preset.role.project_admin` | 项目管理 | Project Admin |
| `preset.role.development` | 开发 | Developer |
| `preset.role.testing` | 测试 | QA Engineer |
| `preset.role.operations` | 运维 | Ops Engineer |
| `preset.roleIncludeArchitect` | 含架构（architect）职能 | Includes Architect duties |
| `preset.provision` | 开通 | Create |
| `preset.errEmail` | 请输入有效邮箱 | Enter a valid email |
| `preset.emailTaken` | 该邮箱已开通或已存在于系统中 | This email is already created or exists in the system |
| `preset.createdTitle` | 已开通（{n}） | Created ({n}) |
| `preset.createdHint` | 初始密码由系统自动生成，行内为词组明文 | Initial passwords are system-generated word phrases, shown in plain text |
| `preset.emptyCreated` | 还没开通成员——从上面选一个职能开始 | Nothing created yet — pick a role above to start |
| `preset.pwGenerated` | 初始密码（已自动生成，好念好抄） | Initial password (auto-generated, easy to read aloud) |
| `preset.regen` | 重新生成 | Regenerate |
| `preset.regenDone` | 已重新生成，请把新密码交给成员 | Password regenerated — hand the new one to the member |
| `preset.finish` | 查看凭据汇总 | View credentials |
| `preset.back` | 上一步 | Back |
| `preset.doneTitle` | 开通完成 | Accounts created |
| `preset.doneDesc` | {n} 个账号已创建，初始密码在成员完成首次设置前保持可查看。 | {n} account(s) created; initial passwords stay viewable until each member's first-time setup. |
| `preset.securityNote` | 初始密码以明文展示：请当面或经内部可信渠道交给成员本人；成员首次登录时会被要求修改显示名与密码，此后不再显示明文。 | Initial passwords are shown in plain text: hand them to each member privately. Members must change their display name and password at first sign-in, after which the plain text is no longer shown. |
| `preset.copyAll` | 复制全部凭据 | Copy all credentials |
| `preset.copyAllHeader` | Sentia 账号凭据（请妥善保管，首登后请立即修改密码） | Sentia account credentials (keep safe; change password at first sign-in) |
| `preset.copyAllLoginAt` | 登录地址 | Sign-in URL |
| `preset.goOrg` | 去人员管理 | Open Members |
| `preset.goDash` | 进入仪表盘 | Go to dashboard |
| `preset.toastCreated` | 已开通 {n} 个账号 | {n} account(s) created |
| `preset.statusPending` | 待首次设置 | Awaiting setup |

（2026-11-14 随流程修订删除的键：`preset.passwordLabel`、`preset.add`、`preset.pendingTitle`、`preset.pendingEmpty`、`preset.remove`、`preset.submit`、`preset.rowFailed`、`preset.retryRow`、`preset.partialFail`、`preset.statusFailed`。）

### 7.3 `firstlogin.*`

| key | zh-CN | en-US |
|---|---|---|
| `firstlogin.title` | 首次登录，请完善你的账号 | First sign-in — set up your account |
| `firstlogin.subtitle` | 初始密码由管理员分发。请把显示名改成你的称呼，并设置一个只有你知道的新密码。 | Your initial password was handed out by an admin. Set your display name and a new password only you know. |
| `firstlogin.name` | 显示名 | Display name |
| `firstlogin.namePh` | 怎么称呼你 | How should we address you |
| `firstlogin.newPassword` | 新密码 | New password |
| `firstlogin.confirmPassword` | 确认新密码 | Confirm password |
| `firstlogin.ruleLen` | 至少 8 个字符 | At least 8 characters |
| `firstlogin.ruleDiff` | 不能与初始密码相同 | Must differ from the initial password |
| `firstlogin.errMismatch` | 两次输入的密码不一致 | Passwords do not match |
| `firstlogin.submit` | 保存并进入 | Save and continue |
| `firstlogin.doneToast` | 已更新，欢迎加入！ | Updated — welcome aboard! |
| `firstlogin.failed` | 保存失败，请检查网络后重试 | Could not save — check your network and try again |
| `firstlogin.stale` | 登录已过期，请重新登录后再试 | Session expired — sign in again and retry |
| `firstlogin.logout` | 退出登录 | Sign out |

### 7.4 `org.*` 增量（现有键不动）【2026-11-14 部分键值随状态改名/自动生成流程更新】

| key | zh-CN | en-US |
|---|---|---|
| `org.credentialStatus` | 凭据状态 | Credential status |
| `org.credentialInit` | 待首次设置 | Awaiting setup |
| `org.credentialChanged` | 已就绪 | Ready |
| `org.credentialHint` | 初始密码仅管理员可见，请线下交付给成员本人 | Initial passwords are visible to member admins only — hand them over privately |
| `org.credentialView` | 查看 | View |
| `org.credentialHide` | 隐藏 | Hide |
| `org.presetBtn` | 按职能开通 | Provision by role |
| `org.inviteAutoGenLabel` | 自动生成 | Auto-generate |
| `org.inviteAutoGen` | 自动生成好念的英文词组密码，创建后于人员列表查看并线下交付 | Generates a speakable word-phrase password; view it in the member list after creation and hand it over privately |
| `org.inviteManualAdvanced` | 高级：手动指定密码 | Advanced: set password manually |
| `org.inviteCreatedHint` | 账号已创建，请将凭据线下交给成员 | Account created — hand the credentials to the member privately |
| `org.emptyGuide` | 还没有成员——逐个「邀请人员」，或「按职能开通」快速创建。 | No members yet — invite one by one, or provision quickly by role. |

### 7.5 `common.*` 增量 + `dash.*` P1 建议

| key | zh-CN | en-US |
|---|---|---|
| `common.copy` | 复制 | Copy |
| `common.copied` | 已复制 | Copied |
| `common.copyFailed` | 无法访问剪贴板，请选中文本手动复制 | Clipboard unavailable — select the text to copy manually |
| `common.show` | 显示 | Show |
| `common.hide` | 隐藏 | Hide |
| `dash.presetShortcut`（P1，可选） | 按职能快速开通 → | Quick-provision by role → |

注意：`org.initialPassword`（初始密码 / Initial password）已存在，直接复用为列头与 modal 字段名，不新增。

---

## 8. 空态 / 加载 / 错误态矩阵（四态契约全覆盖）

| 屏 | 加载 | 空态 | 错误 |
|---|---|---|---|
| /onboard | 判定请求期间 `PageSkeleton variant="cards" :count="2"`（Step1 内容区）；Step2 预设卡为静态常量，无加载 | 空态本身即本屏前提；Step2 已开通列表空 → `preset.emptyCreated` 引导文案 | 判定失败（/onboarding 或登录标志缺失）→ 全页 `ErrorState` + 重试；卡级开通失败见 Step2 行 |
| Step2 开通 | 卡「开通」按钮 spinner（单次 POST，预期 <1s）；「重新生成」行内 spinner | — | 卡级失败：`errMsg` 归一文案 inline 在卡下 + 按钮复位可重试（邮箱占用/网络断开同路径）；已开通行不受影响 |
| Step3 结果 | —（内存态） | 不可能空（入口由 n≥1 保证） | 本页无失败行（开通失败不产生数据行，重试在 Step2）；「复制全部」失败 → `common.copyFailed` |
| Org 人员 tab | 沿用现有加载 | users 空 → `org.emptyGuide`（新增引导，含两个入口按钮语义） | 列表加载失败沿用 ErrorState；`initial-password` 拉取失败 → toast + 单元格回掩码 |
| 邀请 modal | 创建按钮 spinner | — | 邮箱重复（服务端唯一索引冲突）→ 字段下 inline「邮箱已被占用」（走 err.* 映射）；「高级：手动指定」路径恢复密码必填校验 |
| /first-login | 无首载请求（数据来自 auth store） | — | 提交失败 inline（`firstlogin.failed` + errMsg）；401 → 跳 /login?redirect=/first-login；「与初始密码相同」→ 规则行变红 + 字段错误 |

---

## 9. data-testid 清单（供 Playwright；不依赖 class 链）

| 屏/组件 | testid |
|---|---|
| /onboard Step1 | `onboard-page` `onboard-steps` `onboard-option-manual` `onboard-option-manual-cta` `onboard-option-preset` `onboard-option-preset-cta` `onboard-skip` |
| Step2（PresetProvision） | `preset-grid` `preset-card-{key}`（key ∈ product/project_admin/development/testing/operations）`preset-name-input-{key}` `preset-email-input-{key}` `preset-email-error-{key}` `preset-provision-{key}`（卡「开通」）`preset-back` `preset-created-list` `preset-created-row-{i}` `preset-password-{i}`（行内词组明文）`preset-password-copy-{i}` `preset-password-regen-{i}` `preset-finish` |
| Step3 结果 | `preset-result` `preset-result-row-{i}` `preset-result-password-{i}` `preset-result-status-{i}` `preset-result-regen-{i}` `preset-result-copy-all` `preset-result-go-org` `preset-result-go-dash` |
| Org 人员 tab | `org-users-table` `org-preset-open` `org-credential-status-{id}` `org-credential-view-{id}` `org-credential-copy-{id}` `org-invite-modal` `org-invite-autogen-toggle` `org-invite-manual-input` `org-invite-create` |
| /first-login | `firstlogin-page` `firstlogin-name-input` `firstlogin-password-input` `firstlogin-confirm-input` `firstlogin-toggle-password` `firstlogin-toggle-confirm` `firstlogin-rule-len` `firstlogin-rule-diff` `firstlogin-error` `firstlogin-submit` `firstlogin-logout` |

e2e 主线建议（红线：一律 data-testid + getByRole，禁止 class 链）：冷启动登录 → 断言 `onboard-page` 可见 → skip → Org 页 `org-preset-open` → 「开发」卡填 email → `preset-provision-development` → 断言 `preset-created-row-0` 内词组明文 → 再开通一人 → `preset-finish` → 结果表断言两行明文 → 复制全部 → 新 context 成员登录 → 断言 URL=/first-login 且无关闭钮 → 改名改密 → 进入 `/` → 管理员视角断言 `org-credential-status-{id}` 文本翻转为「已就绪」、明文入口消失。

---

## 10. 无障碍与响应式要点

### 10.1 键盘流（Tab 顺序 = DOM 顺序）

- /onboard Step1：h1（进入时 `tabindex="-1"` 聚焦）→ 预设卡按钮 → 手动卡按钮 → 「稍后再说」。整卡单 `<button>`，卡内无嵌套交互。
- Step2：按卡序「显示名→邮箱→开通」，5 卡依次；随后已开通行（行内：复制→重新生成）；最后主 CTA「查看凭据汇总」、上一步。Enter 在卡表单内即触发「开通」。
- Step3：复制全部 → 去人员管理 → 进入仪表盘；行内复制在各自行 Tab 序。
- Org 凭据列：查看（`aria-pressed`）→ 复制；徽标为纯文本（screen reader 可读）。
- /first-login：h1 → 显示名 → 新密码 → 眼 → 确认 → 眼 → 提交 → 退出登录。校验错误 `role="alert"` + `aria-describedby`（复用邀请 modal 已验证模式）；AppModal 原生 Esc 关闭 + 焦点陷阱 + 还原焦点（现有能力）。
- 键盘快捷键：不新增全局快捷键（向导场景无高频键盘诉求）；Esc 只关 modal 不回退页面步骤（页面步骤用「上一步」，防误触丢配置）。

### 10.2 读屏与语义

- steps 用 `<ol>`，当前步 `aria-current="step"`；行开通进度用 `aria-live="polite"` 播报成功/失败（不只靠颜色/图标）。
- 所有图标按钮 `aria-label`（显示/隐藏/复制/重新生成/查看）；眼睛类按钮加 `aria-pressed`。
- 状态徽标、错误提示均为文字（badge 文字本身就是语义），不 color-only。
- toast 宿主为 `role="status"` 区域（沿用 FeedbackHost；实施时验证复制成功播报可达）。

### 10.3 对比度与字号

- 新增文本对比度目标 WCAG AA：hint 用 `text-base-content/60`（/50 仅大号/装饰场景）；`badge-warning` 上深色文字在 light/dark 两主题实测 ≥4.5:1（daisyUI 5 默认主题达标，dark 自定义主题需实施时核验一次）。
- 密码（词组）`font-mono` + 预留换行（长词组不截断语义）。

### 10.4 响应式与动效偏好

- 断点：预设网格 `md:grid-cols-2 lg:grid-cols-3`，容器变化优先（卡内输入全宽自适应）；结果表与人员表 `overflow-x-auto` 兜底，<md 结果表可降级为卡片列表。
- /onboard 与 /first-login 内容列 `max-w-4xl` / `max-w-md`，小屏 padding `p-4`。
- `prefers-reduced-motion`：M1 位移、M5 展开位移全部降级为纯 opacity/无动画；自动回掩码（M7）与所有状态切换保持（非动效类反馈不受影响）。

---

## 11. 边缘场景

1. **连续开通多名成员**：逐卡独立 POST、即开即得，无批量提交与整批等待；卡与卡之间无依赖，可随时中断续开。
2. **中途断网**：当次卡 POST 失败 → 卡下 inline 错误 + 按钮复位，恢复后原卡重试即可；已开通行不受影响；「重新生成」失败同理（行内 toast + 旧明文保留）。
3. **邮箱站内重复**（唯一索引）：卡上邮箱输入本地查重（对照已开通列表与已知成员）预拦截；并发撞库由服务端冲突返回 → 卡下 inline「邮箱已被占用」。
4. **邮箱格式非法**：「开通」按钮 disabled + blur inline 错误（错误预防优于提交后报错）。
5. **剪贴板被拒**（非 HTTPS / 权限）：`common.copyFailed` toast，密码框可聚焦全选手动复制。
6. **成员在 /first-login 刷新**：标志来自 /me，刷新后仍被守卫拉回；已填字段丢失（仅 2-3 字段，不做草稿持久化，可接受）。
7. **管理员在成员首登前重置/重新生成密码**：`credential_state` 置/回到 'init'、新词组明文可查看；成员用新密码登录仍强制首次设置（流程不变）。
7b. **成员首登提交时管理员恰好重新生成**：服务端以最新初始密码校验「不相同」规则，冲突则返回错误文案，前端 inline 提示重试。
8. **结果页误关/刷新**：内存凭据丢失**不构成事故**——凭据仍在人员 tab `'init'` 态行可重新查看（这是 Org 页凭据列的存在意义）；结果页提示文案已指向该入口。
9. **admin 被误加入待开通**：5 个预设均为普通成员组，无 admin 组卡，天然规避越权创建。
10. **`/onboard` 判定与真实状态竞态**（另一管理员已开人）：守卫以登录/me 时快照为准；Step2 开通后若 first_run 已翻 false，仅影响下次不再进入，不影响当前流程。
11. **「稍后再说」后被引导页轰炸**：localStorage 标记一次即永静默；若期间已有成员创建（first_run=false）标记自动失效不清理也无副作用。
12. **默认管理员提示**（Login 页 `common.defaultAdmin` 明文）：建议 P1 与 `first_run` 绑定，非新装环境不再展示（避免长期泄露默认凭据线索）——需 PM 确认，不在本规格实施范围。

---

## 12. 页面/组件清单（实施索引）

| # | 产物 | 位置建议 |
|---|---|---|
| 1 | 引导页（Step1 + steps 条） | `web/src/views/Onboard.vue`（新） |
| 2 | 首登改凭据页 | `web/src/views/FirstLogin.vue`（新） |
| 3 | 预设配置/结果面板（page & modal 双宿主） | `web/src/ui/PresetProvision.vue`（新） |
| 4 | 密码输入（眼睛切换） | `web/src/ui/PasswordInput.vue`（新） |
| 5 | 人员表凭据单元格 | `web/src/ui/CredentialCell.vue`（新） |
| 6 | Org.vue 人员 tab：凭据列 + 状态徽标 + 「按职能开通」+ 空态引导 + 邀请 modal 自动生成开关/高级手填 | `web/src/views/Org.vue`（改） |
| 7 | 路由 + 守卫扩展 | `web/src/router.ts`（改） |
| 8 | auth store 缓存 `first_run` / `credential_state` | `web/src/stores/auth.ts`（改） |
| 9 | i18n 两文件新增 §7 键集 | `web/src/i18n/zh-CN.ts` / `en-US.ts`（改） |
