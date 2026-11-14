# 成员开通引导与凭据管理 Spec（首次引导 / 职能预设 / 初始密码 / 首登改密）

- 日期：2026-11-13
- 状态：待评审（Draft）
- 作者：产品（Sentia PM）
- 范围：首用引导页、职能预设开通成员、初始密码交付管理、首登自助改密改显示名
- 关联：`docs/specs/2026-11-12-error-code-system-spec.md`（错误码约定）、`docs/specs/2026-11-11-i18n-spec.md`（i18n 约定）、`docs/specs/2026-11-11-rbac-menus-project-scope-spec.md`（权限矩阵）

## 修订记录

- 2026-11-14：按产品拍板落实 4 条——①密码生成：后端为唯一生成路径，初始密码改为 5 词助记词（2048 词表，熵 ≈55 bits）；初始密码暂存弃用 AES-256-GCM，改为 `users.initial_password` 明文列（§5.2/§5.3/§6）。②状态字段：弃用 `must_change_credentials` 布尔，改 `users.credential_state` 枚举（`init`/`normal`，预留 `disabled` 常量，P2 扩展点）（§5.4/§6.1）。③预设：「开发人员」卡组分配改为 `[development, architect]`，architect 不单设卡（§5.2）。④开放问题 #1/#4/#6/#8 及「密码生成端」定案；i18n 命名空间统一小写 `onboard.* / preset.* / firstlogin.*`（§7.2/§12）。
- 2026-11-13：初稿。

---

## 1. 背景与目标

### 1.1 背景（事实）

- 新部署实例只有启动时自动创建的默认管理员（`admin@sentia.local`，cmd/sentia/main.go:118-125）。管理员要开通团队，需要手动到 `/settings/org` 逐个「邀请人员」，且初始密码由管理员现编（web/src/views/Org.vue 邀请 modal，password 必填），存在弱密码、口头传递无记录、用户不知情等问题。
- 已有非阻断式首用清单 `GET /api/onboarding`（server.go:3587-3612，6 步 checklist）与 Dashboard 引导卡片（web/src/views/Dashboard.vue:16-34），其中「邀请团队成员并分组」一步判定条件为 `users 表 is_admin=0 的记录数 > 0`。但它是事后提醒，不是「第一次进来」的决策时刻引导。
- 内置组 `BuiltinGroups = {product, development, testing, operations, architect, project_admin}`（internal/model/types.go:673-674）与典型研发团队职能高度吻合，但没有任何机制把「职能 → 组 + 权限」预组合起来供管理员一键开通。
- 登录（handleLogin，server.go:542-563）返回 `{token, user}`，user 无任何「需改密」标志；改密端点 `POST /api/users/:id/password`（路由注册 server.go:280）不验旧密码；前端无自助改密/改名入口。

### 1.2 目标

| # | 目标 | 衡量 |
|---|------|------|
| G1 | 管理员首次进入空实例时被引导完成团队开通，而非自行摸索 | 引导页到达率 100%（自动弹出）；引导完成率（创建 ≥1 名成员）≥ 60%（需验证） |
| G2 | 用预设把「建 5 个职能成员」从 ~15 次手工操作降到 1 次表单确认 | 预设采用率（预设分支 / 引导完成数）≥ 50%（需验证） |
| G3 | 初始密码全程可交付、可审计、有明确失效点 | 每个初始密码有生成审计 + 查看审计 + 清除时间；首登改密完成率 ≥ 90% |
| G4 | 用户首登后凭据归本人所有 | 强制改密不可跳过；改密后初始密码字段立即抹除 |

非目标（本期不做）：邮件/IM 发送凭据、密码过期策略、SSO/LDAP、批量 CSV 导入（P2）。

---

## 2. 术语与命名决策

### 2.1 命名：职能预设 = Role Preset（下文统一「预设 / preset」）

- **决策**：新功能命名为 **preset（职能预设）**。i18n 命名空间 `onboard` / `preset` / `firstlogin`（全小写，2026-11-14 与 UI 稿对齐），错误码前缀 `USER_`（凭据侧）/ 预设侧 P0 不新增资源族（见 §6.4）。
- **理由**：
  1. `template` 一词已被 SDD 模板体系占用（`templates` 表、`/settings/templates` 路由、i18n 命名空间 `tpl`、错误码 `TPL_*` 家族），复用必然产生语义污染与代码冲突。
  2. 语义上 preset 更准：它是一包**预组合的成员配置**（组分配 + 权限矩阵建议 + 显示名预填 + 密码生成规则），不是可实例化产出文档的「模板」；组体系（BuiltinGroups）本就是预置概念，preset 是组之上的薄封装。
  3. 全代码库检索（i18n 命名空间、路由、错误码、表名）无 `preset` 冲突。

### 2.2 术语表

| 术语 | 定义 |
|------|------|
| 预设（preset） | 内置的职能开通套餐：`key`（product/pm/dev/qa/ops）+ 建议显示名 + 组分配 + 权限矩阵建议。前端常量 + 后端 `generate_password` 能力组成，P0 不落库、不建新表 |
| 首用引导页（first-use wizard） | 登录后发现「数据为空」时展示的全屏二选一页：手动录入 / 套用预设 |
| 初始密码（initial password） | 管理员创建成员时由系统生成（或管理员设定）、暂存于服务端、展示在人员管理页供管理员交付、用户首登改密后立即失效的过渡凭据 |
| 首登改密（first-login credential setup） | `credential_state=init` 的用户登录后被强制引导完成的「改显示名 + 改密码」流程 |
| 与 template 体系的边界 | preset 只描述「人怎么建、给什么权限」，不产出任何文档/结构；不读写 `templates` 表，不出现在 `/settings/templates`，i18n 不进 `tpl` 命名空间 |

---

## 3. 用户故事

1. 作为**首次部署的管理员**，我登录后看到空系统时，希望系统直接告诉我下一步怎么把团队建起来，而不是自己翻设置页。（对应 G1）
2. 作为**管理员**，我希望勾选 5 个职能、补几个 email 就把整套团队建好，权限按职能预配，不用逐个研究权限矩阵。（G2）
3. 作为**管理员**，成员建好后我要把账号密码交给本人；希望密码在人员管理页可见、可复制，且我看过/交付过的动作有记录。（G3）
4. 作为**管理员**，我希望成员首次登录后初始密码立即失效，不用惦记「谁还用着初始密码」。（G3/G4）
5. 作为**被创建的成员**，我第一次登录时希望系统让我把占位显示名和初始密码改成自己的，一次完成，不被其他页面干扰。（G4）

---

## 4. 触发条件与生命周期

### 4.1 「数据为空」的判定（决策）

**系统内不存在非 admin 用户**，即 `users 表中 is_admin=0 的记录数 = 0`。

- 理由：与 `GET /api/onboarding` 中 member 步骤的判定（server.go:3592 `Where("is_admin = 0").Count`）完全对齐，避免两套「空」定义漂移；实现上直接复用该接口返回，不新增判定端点。
- 不采用「项目/功能为空」等更宽定义：首用引导的命题是「把人建起来」，人的判定最贴近且已有先例。

### 4.2 引导页出现规则（精确）

登录成功进入 `/` 时，前端依次判定（全部为真才自动跳转 `/onboard`）：

1. 当前用户 `is_admin=true`（非 admin 不可能出现在空实例，双保险）；
2. `GET /api/onboarding` 返回的 `steps` 中 `key=member` 的 `done=false`；
3. `localStorage.sentia_first_use_wizard_dismissed` 不存在（见 4.3）。

### 4.3 消失与再次入口（决策：可跳过 + 状态不落库）

| 事件 | 行为 |
|------|------|
| 创建了 ≥1 个非 admin 用户（任一路径：预设/手动/普通邀请） | 条件 2 永久为假，引导页自然不再出现（服务端事实驱动，非一次性标记） |
| 点击「跳过，稍后设置」 | 写 `localStorage.sentia_first_use_wizard_dismissed = {v:1, at:<ts>}`，本次及后续不再自动弹出；**member 步骤仍未完成时不算 onboarding done**，Dashboard 引导卡片继续显示该步骤 |
| 再次进入 | 两个常驻入口：① Dashboard 引导卡片点「邀请团队成员并分组」→ 打开 `/onboard`（复用同一页）；② `/settings/org` 人员 tab 顶部提示条（P1） |
| 跳过后反悔 | Dashboard 卡片入口永远可用；localStorage 标记只抑制「自动弹出」，不删除手动入口 |

- 跳过状态放 localStorage 而非服务端的理由：P0 最小改动；代价是多管理员/多浏览器会各自弹一次——空实例通常只有一个管理员操作，可接受（服务端化列入 P2，见 §12）。

---

## 5. 功能详述

### 5.1 首用引导页 `/onboard`

全屏单页（不复用 Dashboard 卡片组件，视觉上要「决策时刻」感）：

- 标题：把团队搬进 Sentia；副标题：检测到还没有其他成员，选一种开始方式。
- 选项 A「手动录入」：说明文案（逐个添加、完全自定义）→ 点击后路由跳 `/settings/org`（人员 tab）并自动打开现有邀请 modal（Org.vue 的 AppModal）。
- 选项 B「套用职能预设」（主推，视觉高亮）：说明文案（5 个研发职能、权限预配、密码自动生成）→ 进入预设向导（5.2）。
- 底部次级链接「跳过，稍后设置」（行为见 4.3）。

### 5.2 职能预设向导

**步骤 1：选职能（多选卡片）**

内置 5 个预设（前端常量，建议后续如需服务端化再迁移）：

| 预设 key | 建议显示名（name 预填，可改） | 组分配（英文 key） | 权限矩阵建议（P0 只读展示当前组的实际权限，不另行写入矩阵） |
|----------|------------------------------|--------------------|------------------------------------------------------------|
| `pm` | 产品经理 | `product` | 沿用 product 组现有 seed：feature:read / feature:write / prd:write / chat:use / defect:write |
| `proj_mgmt` | 项目管理 | `project_admin` | 沿用 project_admin 组 seed：feature:read / entity:write / chat:use / defect:write |
| `dev` | 开发人员 | `development` + `architect`（双组） | 沿用两组 seed 的并集（含 B4 生成 spec / B5 生成 plan 的架构 gate 权限；评审核对） |
| `qa` | 测试人员 | `testing` | 沿用 testing 组 seed：feature:read / testcase:write / defect:write / chat:use |
| `ops` | 运维人员 | `operations` | 沿用 operations 组 seed：feature:read / chat:use |

- 每张卡片展开显示「将获得的权限」清单（数据源：现有矩阵查询接口，与权限 tab 同源），并注明「创建后可在 矩阵 tab 调整」。
- **标注（推断，需评审核对）**：上表权限列为按 i18n `action.*` 键与 workflow gate 角色推断的建议展示；P0 的正确行为是「展示组的实际 seed 权限」，以 internal/store 的 seed 数据为准，评审时逐组核对，本表不作为写入依据。
- **「开发人员」预设分配双组（拍板 2026-11-14：architect 属于 development）**：架构职能随开发预设一并开通，不单设第 6 张卡，维持 5 张卡片的信息密度；需要「只给架构权限不给开发权限」的个例走手动录入或在成员详情调整组。
- 预设创建的成员一律 `is_admin=false`。

**步骤 2：填 email + 确认显示名（表格行内编辑）**

- 每个勾选的预设一行：列 = 职能 / 显示名（预填建议名，可改）/ Email（必填，**由管理员逐个补填**）/ 组（只读展示）。
- **email 来源决策：管理员逐个必填，不做占位生成。** 理由：
  1. Email 是登录名（uniqueIndex），Sentia 无邮件服务，占位 email（如 `dev1@sentia.local`）没有任何投递/找回价值，只会固化成永久无效登录名；
  2. 现有 `PUT /api/users/:id` 不提供改 email 的产品入口，占位脏数据无法由用户自愈；
  3. 成本可控：最多 5 行；想批量再填的场景留 P2（CSV 导入）。
- 提交前校验：email 格式 + 调 `GET /api/users` 前端去重（重复直接标红，见 §8）。

**步骤 3：提交创建**

- 逐行调用现有 `POST /api/users`（server.go:621-642），body 扩展见 §6.2：`generate_password=true`，不传明文 password。密码由服务端生成（规则见下）。
- 部分失败不回滚、不中断：行级结果反馈（成功/失败原因），已创建的保留（取舍理由：成员创建彼此独立，无事务必要；批量端点 P0 不做，减少后端面）。
- 全部提交后进入结果页。

**步骤 4：结果页（交付清单）**

- 表格：email / 显示名 / 组 / 初始密码（掩码 + 眼睛按钮查看 + 复制按钮）+ 行状态。
- 顶部提示：请将账号与初始密码安全地交给对应成员；对方首次登录时将被要求修改密码。
- 按钮：「完成」→ 回 Dashboard（onboarding member 步骤此刻已 done）。
- 结果页数据与人员管理页同源（§5.3），关掉结果页不丢失密码可见性。

**密码自动生成规则（已拍板 2026-11-14）**：**后端生成为唯一生成路径**——preset 开通用 `generate_password=true`；手动邀请 modal 也默认自动生成，手填口作为高级选项保留（手填密码须满足新密码强度规则，见 §6.3）。形式为「速记本/助记词风格」passphrase：内置 2048 个常用英文短词表（Go `embed` 常量文件，随二进制发布），`crypto/rand` 均匀随机取 5 词、以 `-` 连接，如 `harbor-mango-quiet-linen-paper`；熵 ≈ 5 × log₂(2048) = 55 bits。取舍：好念好抄，降低管理员口头/工单交付时的抄错率；熵低于等长随机串，由强制首登改密（INIT 状态不可跳过）兜底。每个用户独立生成，禁止复用。服务端生成而非前端：生成逻辑单点、避免前端弱随机。

### 5.3 初始密码管理（已拍板 2026-11-14：明文列暂存，展示在人员管理页，直到本人重设）

**存储方案（拍板记录）**：`users.initial_password` **明文列**。初稿曾建议 AES-256-GCM 加密列（可逆存储），产品拍板明确「允许明文」——交付体验与实现简洁优先，风险以下述缓解措施承接。登录校验照常走 `PasswordHash`（bcrypt），明文列**仅供交付展示，不参与任何认证路径**。

- **谁能查看**：仅持有 `org:write` 的用户（即 admin），且仅当该成员 `credential_state=init && initial_password != ""`。
- **展示位置**：`/settings/org` 人员 tab 新增「初始密码」列：INIT 状态成员显示掩码 `••••••••` + 眼睛（查看，调 §6.2 端点）/ 复制按钮；已重设（normal）显示徽标「已由本人修改」；从未有初始密码的用户显示 `-`。逐行按需取回明文（每次查看单独请求），列表接口不批量携带明文——缩小误暴露面（`SELECT *`、日志、导出不直接暴露），同时满足「在人员页可见可交付」。
- **审计**（复用 `s.St.Audit`，store.go:229）：`user.initial_password.view`（detail=target user id + email）；复制按钮走同一端点、同一条 audit，不重复打点。
- **清除时机（精确）**：该用户 `SetPassword`（auth.go:81）成功即 `initial_password=""` 且 `credential_state=normal`。即：首登改密成功、或未来任何改密路径，一律立即抹除，不存在「改了密还能看旧初始密码」的状态。
- **管理员重置密码的联动**：现有 Org.vue 行内重置（`POST /users/:id/password`，Org.vue:331）语义升级为「重置初始密码」：成功后写新的 `initial_password`（明文暂存）、`credential_state` 回到 `init`、audit `user.password.reset`。管理员自定义的新密码同样入库暂存，交付路径统一。

**安全注记（拍板记录 + 缓解）**：明文列意味着拿到 DB 文件/备份即得到所有未重设成员的登录凭据；业界另有 show-once（创建时展示一次，之后只能重置）方案，本次不采用（产品拍板）。依据：a) Sentia 为 self-host 团队工具，无邮件/IM 通道，管理员人工交付是主要分发方式，持久可见避免「关掉页面就永远拿不到密码」造成的无效重置；b) 交付窗口预期极短（创建→成员首登），强制首登改密兜底失效；c) 缓解措施四层——明文列不参与认证、仅 `org:write` 可见且逐次审计、列表接口不批量携带明文、`SetPassword` 即抹除。运维建议（非功能要求）：生产部署对 DB 文件与备份施加严格文件权限，备份保留期尽量短。

### 5.4 首登改密（强制，不可跳过）

**凭据状态机（拍板 2026-11-14，弃用初稿的 `must_change_credentials` 布尔）**：`users.credential_state` 枚举——

| 状态 | 常量建议 | 语义 | 进入 |
|------|----------|------|------|
| `init` | `CredentialStateInit` | 初始密码待本人重设 | 服务端自动生成初始密码后、管理员重置密码后 |
| `normal` | `CredentialStateNormal` | 凭据已就绪，归本人所有 | 本人改密成功；默认管理员创建即 normal |
| `disabled` | `CredentialStateDisabled` | 预留，P0/P1 不实现任何禁用逻辑（P2 扩展点） | — |

**数据流**：

1. 登录响应（handleLogin）、`GET /api/me`、`GET /api/users` 列表行均携带 `credential_state`。
2. 前端路由守卫：token 有效且 `credential_state=init` 时，除 `/first-login` 与登出外的一切路由强制重定向 `/first-login`。决策：**强制，不放「稍后再说」**——初始密码已被管理员经手，凭据主权必须当场移交；拦截造成的困惑用文案解决（「这是你第一次登录，请先设置自己的名称和密码」）。
3. `/first-login` 页面：显示名（预填当前 name）+ 新密码 + 确认新密码；提交 `POST /api/users/me/credentials`（§6.2）。
4. 成功后端：`credential_state=normal`、抹 `initial_password`（经 SetPassword 天然发生）、audit `user.credentials.self_update`；前端刷新 user 状态放行路由，跳 Dashboard。

**旧密码校验决策：首登（INIT）场景不要求。** 理由：session 刚由该初始密码建立，用户已证明持有它，再输一遍是冗余仪式；且与现有改密端点「不验旧密码」的行为一致。风险（token 被盗后攻击者抢先改密）在首登场景与现状持平，不因本功能放大；normal 状态的自助改密（P1 侧边栏入口）则**要求旧密码**，该能力在 me/credentials 端点上以 `old_password` 字段预留（INIT 状态豁免，normal 状态必填）。

**覆盖范围**：预设创建、手动邀请（含首用引导 A 分支）、管理员重置密码——所有产生初始密码的路径一律置 `credential_state=init`。默认管理员（admin@sentia.local）创建即 `normal`（拍板 2026-11-14）：它是部署通道凭据，已有文档与 `SENTIA_ADMIN_PASSWORD` 覆盖机制，纳入强制流程会挡住升级后的运维登录。

**服务端硬拦截**：维持 P1（本次拍板未推翻默认）——INIT 用户绕过前端直接调业务写接口，P0 仅前端拦截，P1 起服务端返回 `USER_MUST_CHANGE_CREDENTIALS`。

---

## 6. API 与数据模型变更清单

### 6.1 数据模型（GORM AutoMigrate 自动加列，store.go:122-145）

```go
// internal/model/types.go User 增补
CredentialState string `json:"credential_state" gorm:"size:16;default:normal"` // init / normal（disabled 预留）
InitialPassword string `json:"-" gorm:"size:255"` // 明文暂存，仅供交付展示；绝不 json 输出，不参与认证

// 建议常量（CredentialStateDisabled 预留，P0/P1 无禁用逻辑）
const (
    CredentialStateInit     = "init"
    CredentialStateNormal   = "normal"
    CredentialStateDisabled = "disabled"
)
```

- 无新表（P0 预设为前端常量）。迁移说明：AutoMigrate 加列 `credential_state`（default `normal`）与 `initial_password`（空串），存量用户全部为 `normal`、`initial_password` 为空，**无回填脚本**，行为不变。

### 6.2 端点变更

| 端点 | 变更 | 权限 | 说明 |
|------|------|------|------|
| `POST /api/users` | body 增加可选 `generate_password bool`；为 true 时忽略传入的 `password`，服务端生成（§5.2 助记词规则，后端为唯一生成路径）并写 `initial_password` 明文列 + 置 `credential_state=init`；响应 user 对象附加 `initial_password string`（仅本次创建响应返回明文一次） | `org:write`（不变） | 手动传 `password`（邀请 modal 高级选项）同样置 `init` 并明文暂存（§5.3 联动） |
| `GET /api/users/:id/initial-password` | **新增**：返回 `{password, credential_state}`；仅当 `credential_state=init && initial_password != ""`，否则报 `USER_INITIAL_PASSWORD_UNAVAILABLE`；每次调用 audit `user.initial_password.view` | `org:write` | 人员页查看/复制的取数端点 |
| `POST /api/users/me/credentials` | **新增**：body `{name string, new_password string, old_password string?}`；`credential_state=init` 时 `old_password` 可省；normal 状态必填且校验失败报 `AUTH_INVALID_CREDENTIALS`；成功 = SetPassword + 更新 name + `credential_state=normal` + 抹明文 | 登录态（本人） | 首登页与 P1 自助改密共用 |
| `POST /api/users/:id/password` | 语义升级：成功后写 `initial_password` 明文 + `credential_state=init` + audit `user.password.reset` | 本人或 admin（不变） | 管理员重置 = 重新发放初始密码 |
| `POST /api/login`、`GET /api/me`、`GET /api/users` | 响应 user / 列表行携带 `credential_state`（字段自动带出，无结构变更） | — | 前端守卫与人员页徽标数据源 |

### 6.3 错误码新增（internal/errcode/codes.go Register + zh/en 双侧 `err.<CODE>`，现无 USER_ 族，本 spec 新建该族）

| Code | 触发 | zh-CN 建议 |
|------|------|------------|
| `USER_INITIAL_PASSWORD_UNAVAILABLE` | 查看初始密码但已清除或从未生成 | 初始密码不可用：已由本人修改或不存在 |
| `USER_PASSWORD_TOO_WEAK` | 用户自设新密码不满足强度规则：≥8 位且含大小写字母与数字（§5.2 的助记词生成规则仅用于服务端生成初始密码，不约束用户自设密码） | 密码强度不足：至少 8 位且含大小写字母和数字 |
| `USER_MUST_CHANGE_CREDENTIALS` | （P1 预留）INIT（credential_state=init）状态调用其他写接口被服务端硬拦截 | 请先完成首次登录设置 |

### 6.4 刻意不做的 API

- `GET /api/presets`、`POST /api/presets/apply`：P0 预设是纯前端常量 + 复用逐条 `POST /api/users`，不引入服务端资源与 `PRESET_*` 错误码族；服务端化（自定义预设、跨端一致）留给 P1 评估。

### 6.5 审计事件汇总

`preset.apply`（前端埋点侧，服务端逐条已有 user.create）、`user.initial_password.view`、`user.password.reset`、`user.credentials.self_update`。

---

## 7. 前端与 i18n 变更清单

### 7.1 页面/组件

| 位置 | 变更 |
|------|------|
| `web/src/views/Onboard.vue`（新） | 首用引导页 + 预设向导 4 步（5.1/5.2）；路由 `/onboard`（需登录态） |
| `web/src/views/FirstLogin.vue`（新） | 首登改密页；路由 `/first-login`（需登录态） |
| `web/src/router`（守卫） | 4.2 自动跳转逻辑 + 5.4 强制拦截逻辑（INIT 状态白名单 = first-login/logout，其余路由一律不放行） |
| `web/src/views/Dashboard.vue` | 引导卡片 member 步骤点击跳 `/onboard`（原 `/org`），其余不动 |
| `web/src/views/Org.vue` | 人员 tab 加「初始密码」列（掩码/眼睛/复制/已重设徽标，据 `credential_state`）；邀请 modal 默认「自动生成密码」，「手动填写」作为高级选项收起展开（手填须过强度校验）；行内重置文案改为「重置初始密码」 |
| `web/src/layout` 侧边栏用户区 | P1：加「修改密码/名称」入口（调 me/credentials，普通状态要求旧密码） |

### 7.2 i18n（zh-CN.ts / en-US.ts 键集必须一致，按页面命名空间；2026-11-14 起命名空间统一小写，与 UI 稿对齐）

| 命名空间 | 内容 |
|----------|------|
| `onboard`（新，小写） | 首用引导页标题/副标题、两选项卡文案、跳过链接 |
| `preset`（新，小写） | 预设向导 4 步、5 预设名与描述（含「开发人员」双组说明）、结果页交付提示 |
| `firstlogin`（新，小写） | 首登改密页标题、表单标签、成功/失败文案、拦截提示 |
| `org`（增补） | 初始密码列、查看/复制、已由本人修改徽标、重置初始密码、自动生成/手动填写开关 |
| `err`（增补） | `err.USER_INITIAL_PASSWORD_UNAVAILABLE` / `err.USER_PASSWORD_TOO_WEAK` / `err.USER_MUST_CHANGE_CREDENTIALS` |

复用既有键：`group.*`（职能/组显示名）、`action.*`（权限清单展示）、`common.defaultAdmin` 不动。

### 7.3 e2e（两套均需覆盖）

- `web/e2e`：空库首次登录弹引导 → 预设建 2 成员 → 人员页见掩码/查看/复制 → 新成员登录被拦 `/first-login` → 改名改密成功 → 初始密码列变徽标、再次查看报不可用。
- 根 `e2e/tests`：API 层——generate_password 响应含明文一次且为 5 词助记词格式、login/me/users 携带 `credential_state`、me/credentials 免旧密码（init 态）/normal 态缺 old_password 报错、view 端点权限与 audit 断言。

---

## 8. 边界与异常

| # | 场景 | 处理 |
|---|------|------|
| 1 | 预设提交中某行 email 与已有用户重复 | 该行报 `CONFLICT`，行内标红显示原因；其余行继续；不回滚已成功行 |
| 2 | 预设两个职能填了同一个 email | 前端提交前拦截（行级唯一性校验），提示逐个区分 |
| 3 | 管理员查看初始密码时对方恰好已改密 | 端点返回 `USER_INITIAL_PASSWORD_UNAVAILABLE`，前端该行即时刷新为「已由本人修改」 |
| 4 | INIT（credential_state=init）用户直接调业务写接口（绕过前端） | P0 仅前端拦截（风险声明：token 可操作后端）；P1 服务端对写接口（me/credentials 除外）返回 `USER_MUST_CHANGE_CREDENTIALS`（拍板维持 P1） |
| 5 | 7 天 session 内始终未重设密码 | 每次进入应用仍被拦在 /first-login；无额外过期机制 |
| 6 | 邀请 modal 手动填写密码（高级选项） | 手填密码须满足自设密码强度规则（`USER_PASSWORD_TOO_WEAK`）；自动生成路径不适用该校验；两条路径均置 `credential_state=init` |
| 7 | 手动邀请（A 分支/日常邀请） | 拍板后默认自动生成初始密码（手填为高级选项）；一律进入初始密码机制：明文暂存 + `credential_state=init` + 人员页可见（统一心智：凡是别人设的密码都要被本人换掉） |
| 8 | 默认管理员 admin@sentia.local | 创建即 `credential_state=normal`（拍板 2026-11-14，§5.4）；其密码继续走部署文档/环境变量 |
| 9 | 多管理员/多浏览器各自弹引导 | 可接受（§4.3）；member done 后所有人不再弹 |
| 10 | 并发查看同一初始密码 | 无状态冲突；audit 各自记录 |
| 11 | 前端生成密码 vs 服务端 | 已拍板：后端为唯一生成路径（§5.2），前端不实现生成逻辑 |
| 12 | 非 admin 打开 `/onboard` | 路由守卫重定向 Dashboard（页面属管理员动作） |

---

## 9. 埋点与指标

事件（前端，命名沿用现有埋点风格）：

- `onboarding.wizard.shown / manual_selected / preset_selected / skipped`
- `preset.apply.submitted(rows) / row_succeeded / row_failed(reason)`
- `initial_password.view / copy`
- `first_login.shown / submitted / succeeded / failed(reason)`

核心指标：

1. 首用引导完成率 = member done 用户数 / wizard.shown（目标 ≥ 60%，基线需验证）
2. 预设采用率 = preset_selected / (preset_selected + manual_selected)（目标 ≥ 50%）
3. 初始密码存活时长 = 首登改密成功时间 − 创建时间（P95 < 72h；超过则提示管理员催办）
4. 首登改密完成率 = succeeded / shown（目标 ≥ 90%）
5. 交付审计覆盖 = 每个未改密用户的 view 事件 ≥ 1（管理员工具内可查，不另做报表）

---

## 10. 风险

| 风险 | 等级 | 缓解 |
|------|------|------|
| 明文列持久化初始密码：DB 文件/备份泄露即暴露未重设成员凭据 | 高 | 产品拍板接受（§5.3 安全注记）；四层缓解——明文列不参与认证、org:write 限定 + 逐次审计、列表不批量携带明文、SetPassword 即抹除；强制首登改密兜底；运维侧建议 DB/备份文件级权限与短保留期 |
| P0 仅前端强制改密，可被 API 绕过 | 中 | 攻击者需先持有初始密码，绕过收益低；P1 服务端硬拦截补齐 |
| 强制拦截造成新用户困惑 | 中 | 文案明确「为什么」+ 登出可用；首登页极简 3 字段 |
| email 必填增加开通摩擦，管理员编造 email | 中 | 表单占位文案给出真实示例；P2 CSV 批量；观察预设采用率与失败原因分布 |
| 密钥与 DB 同机，加密防御有限 | 低（声明过） | 文档明示威胁模型；支持环境变量独立存放密钥 |
| 与现有 onboarding 卡片语义重复造成两套引导 | 低 | 同一判定源（/api/onboarding）、同一入口收敛到 /onboard，卡片仅作再次入口 |

---

## 11. 分期与验收标准

### P0（最小闭环，目标 1 个迭代）

范围：User 新增 `credential_state` + `initial_password` 两列（AutoMigrate，含 `CredentialState*` 常量与 2048 词助记词表 embed 文件）；`POST /api/users` 的 `generate_password`（后端唯一生成路径，含邀请 modal 默认自动生成）；`GET /api/users/:id/initial-password`；`POST /api/users/me/credentials`；login/me/users 携带 `credential_state`；`/onboard`（含预设向导全 4 步）；`/first-login` + 路由守卫；Org.vue 初始密码列 + 重置联动；错误码 + i18n 双侧（onboard/preset/firstlogin 小写命名空间）；两套 e2e。

验收：

1. 空库首次登录自动进 `/onboard`，两个分支均可完成「创建 ≥1 名非 admin 成员」，完成后 onboarding member 步骤变 done，引导不再自动出现（含跳过路径）。
2. 预设流程：勾选任意 5 职能、补 email、提交后每个成员落入正确组、`is_admin=false`，人员页初始密码列可查看/复制，每次查看有 audit 记录。
3. 新成员登录被强制拦在 `/first-login`，免旧密码完成改名+改密后进入系统；此后初始密码不可查看（`USER_INITIAL_PASSWORD_UNAVAILABLE`），人员页显示「已由本人修改」。
4. 存量库（已有非 admin 用户）升级后：不弹引导、全部用户 `credential_state=normal` 且 `initial_password` 为空、旧行为完全不变（无回填脚本）。
5. zh-CN/en-US 键集 diff 为空；错误码均 Register 且双侧有文案。

### P1（体验补齐）

范围：服务端硬拦截（`USER_MUST_CHANGE_CREDENTIALS`）；侧边栏自助改密/改名（普通状态验旧密码）；`/settings/org` 未完成引导的提示条；预设权限预览与矩阵 tab 联动微调；审计页展示新事件类型。

验收：INIT 用户裸调 `POST /api/projects` 等写接口返回 403 + `USER_MUST_CHANGE_CREDENTIALS`；自助改密输错旧密码报 `AUTH_INVALID_CREDENTIALS`；预设向导内可对单个成员增删组并即时生效。

### P2（规模化）

范围：CSV 批量导入成员（补 email 摩擦的解）；自定义预设（服务端化 presets 资源 + `PRESET_` 错误族）；跳过状态服务端化（多管理员一致）；`credential_state=disabled` 的账号禁用逻辑落地（P0/P1 仅有预留常量，无任何禁用行为）。

验收：CSV 导入 50 成员 < 1 分钟且逐行结果反馈；disabled 状态用户登录被拒且有明确错误文案。

---

## 12. 开放问题（需产品负责人拍板，均附默认建议）

| # | 问题 | 默认建议 |
|---|------|----------|
| 1 | email 是否允许占位生成（如 `dev1@sentia.local`）？ | **[已拍板 2026-11-14] 不允许**，必填真实登录名（理由见 §5.2；占位将成永久脏数据） |
| 2 | 首登改密是否可跳过？ | **不可跳过**（强制）；文案解释 + 登出兜底 |
| 3 | 首登改密是否验旧密码？ | **不验**（session 刚证明持有初始密码）；P1 普通自助改密则必验 |
| 4 | 初始密码存储用可逆加密列还是明文列？ | **[已拍板 2026-11-14] 明文列** `users.initial_password`（弃用初稿的 AES-256-GCM 方案；bcrypt 认证照常，明文仅供交付展示，缓解见 §5.3 安全注记） |
| 5 | 管理员手动输入的初始密码是否也进「可查看暂存」机制？ | **是**，所有初始密码统一机制，避免两套心智 |
| 6 | 默认管理员 admin@sentia.local 是否也强制首登改密？ | **[已拍板 2026-11-14] 否**，创建即 `credential_state=normal`（部署通道凭据，强制会阻断升级后运维登录） |
| 7 | INIT 状态的服务端硬拦截放 P0 还是 P1？ | **P1**（拍板 2026-11-14 维持默认；P0 攻击前提是已持初始密码，收益低；避免 P0 膨胀） |
| 8 | 预设是否含 architect（架构）职能？ | **[已拍板 2026-11-14] 不单设卡**：architect 属于 development，「开发人员」预设分配 `[development, architect]` 双组随卡开通（§5.2） |
| 9 | 引导跳过状态存 localStorage 还是服务端？ | **P0 localStorage**，P2 服务端化（多管理员一致性） |

另：「密码生成端」（前端 vs 服务端）的分歧已于 2026-11-14 拍板定案——**后端为唯一生成路径**（preset 与手动邀请均默认 `generate_password=true`，手填为高级选项），详见 §5.2；服务端硬拦截维持 P1（拍板未推翻默认）。

---

## 附：评审检查清单（Review checklist）

- [ ] §5.2 权限矩阵建议列与 internal/store seed 逐组核对（标注为推断）
- [ ] 错误码三个新码进错误码 spec 的 §3.2 增补表
- [ ] `org:write` 是否等于「仅 admin」确认（矩阵可授组，需确认 seed 中 org:write 只授 admin）
- [ ] 安全注记（§5.3）由安全/架构会签
- [ ] e2e 两套任务拆分到迭代计划
