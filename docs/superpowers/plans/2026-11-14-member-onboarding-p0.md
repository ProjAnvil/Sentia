# Member Onboarding P0 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 实现《成员开通引导与凭据管理》P0：credential_state 枚举 + 后端 5 词助记词初始密码 + `/onboard` 引导页 + `/first-login` 强制首登改密 + 人员页明文凭据管理。

**Architecture:** 后端在现有 User 模型上加两列（AutoMigrate），store 层新增凭据流转方法，server 层新增 3 个端点字段/端点；前端新增两个 Layout 外路由页与守卫，Org.vue 增凭据列；预设（preset）为纯前端常量。

**Tech Stack:** Go 1.x + Fiber + GORM（sqlite）；Vue 3 + Pinia + vue-router + daisyUI 5 + vue-i18n；vitest（单测）+ Playwright（e2e，双套件）。

**Spec:** docs/specs/2026-11-13-member-onboarding-and-credentials-spec.md（PRD，含 11-14 拍板修订）；docs/specs/2026-11-13-member-onboarding-ui-design.md（UI 稿，testid/i18n/线框权威来源）。

## Global Constraints

- 注释一律英文：`make lint-error-codes` 检查 [4a Go][4b web] 注释禁表意字符；字符串字面量豁免（i18n 词典中文值安全）。
- i18n：zh-CN.ts / en-US.ts 键集必须一致；新命名空间全小写 `onboard` / `preset` / `firstlogin`；`org.*`/`err.*` 增量；`err.USER_INITIAL_PASSWORD_UNAVAILABLE`/`err.USER_PASSWORD_TOO_WEAK`/`err.USER_MUST_CHANGE_CREDENTIALS` 双侧补齐。
- 错误码：internal/errcode/codes.go 常量 + init Register（httpStatus + msgTemplate）+ 双侧 i18n；`make lint-error-codes` 必须 4/4 PASS。
- e2e 选择器红线：只许 data-testid + getByRole，禁 class 链。
- 后端单测范式：HTTP 栈不可在测试二进制构造——store 层用 `store.OpenPlain(t.TempDir()+"/x.db", nil)`，handler 逻辑抽纯函数直测（参照 internal/server/agent_shard_test.go 头注）。
- 密码策略（用户自设）：≥8 位且含大写、小写、数字（PRD §6.3）；助记词生成仅服务端：2048 词表 embed，`crypto/rand` 取 5 词 `-` 连接。
- 既有行为不变：存量库 AutoMigrate 后全部 `credential_state=normal`、`initial_password=''`，无回填；默认管理员创建即 normal。
- 前端新增 devDeps 仅限：`@vue/test-utils`、`@vitest/coverage-v8`（覆盖率要求）。

## Review Focus

1. **刷新/深链时守卫失效**（auth.user 未加载前 beforeEach 拿不到 credential_state）→ T5：守卫判定抽纯函数 `decideNav()` + `auth.load()` 加载后补偿跳转，两者都有单测。
2. **明文泄漏进列表/响应**：`initial_password` 必须 `json:"-"`，仅 view 端点与创建响应显式回传 → T1 json 序列化测试、T3 view 端点返回体测试。
3. **generate_password 与手填并传**：`generate_password=true` 时忽略 body.password；手填路径必须过强度策略 → T3 纯函数 `resolveCreatePassword()` 测试。
4. **normal 态自助改密缺 old_password / old_password 错** → `AUTH_INVALID_CREDENTIALS`；init 态免验 → T3 纯函数 `evaluateCredentialUpdate()` 测试。
5. **e2e 冷启动隔离**：主 webServer 是 demo 预置库（可能已有非 admin 用户）→ onboarding e2e 必须跑在第二个空库 webServer（端口 8400，serve-only，无 demo），`test.use({ baseURL })` 覆盖 → T8。

---

### Task 0: 分支与文档定稿

**Files:**
- Modify: `docs/specs/2026-11-13-member-onboarding-and-credentials-spec.md`（`/welcome` → `/onboard` 统一，UI 稿为准）
- Create: 本计划文件（已建）

- [ ] **Step 1:** `git checkout -b feat/member-onboarding`
- [ ] **Step 2:** sed 替换 PRD 内 `/welcome` → `/onboard`（共 2 处左右：§5.1 标题、§11 P0 范围）
- [ ] **Step 3:** 提交 docs（两份 spec + plan）：`git add docs/ && git commit -m "docs(onboard): member onboarding & credentials specs + P0 plan"`

### Task 1: 模型字段 + 助记词生成器（Go）

**Files:**
- Create: `internal/store/wordlist.txt`（2048 词，BIP39 English wordlist，每行一词）
- Create: `internal/store/passphrase.go`
- Create: `internal/store/passphrase_test.go`
- Modify: `internal/model/types.go:13-23`（User struct）
- Test: `internal/store/passphrase_test.go`

**Interfaces:**
- Produces: `model.CredentialStateInit/Normal/Disabled`（string 常量 "init"/"normal"/"disabled"）；`store.GeneratePassphrase() (string, error)`；`store.PasswordMeetsPolicy(pw string) bool`；User 字段 `CredentialState string`（json:"credential_state"，gorm size:16 default:normal）与 `InitialPassword string`（json:"-"，gorm size:255）

- [ ] **Step 1: 写失败测试**

```go
// internal/store/passphrase_test.go
func TestWordlistIntegrity(t *testing.T)      // exactly 2048 lines; each ^[a-z]{3,8}$; all unique
func TestGeneratePassphraseFormat(t *testing.T) // 5 words joined by "-"; every word in list; two calls differ
func TestPasswordMeetsPolicy(t *testing.T)    // "Abcdefg1" true; "abcdefg1"(no upper) "ABCDEFG1"(no lower) "Abcdefgh"(no digit) "Ab1"(short) false
func TestUserCredentialJSONHiding(t *testing.T) // json.Marshal(User{InitialPassword:"x"}) 输出不含 "x"，含 "credential_state"
```

- [ ] **Step 2:** `go test ./internal/store/` → FAIL（函数未定义）
- [ ] **Step 3:** 实现：wordlist.txt（BIP39 English 2048 词）；passphrase.go：`//go:embed wordlist.txt`，`GeneratePassphrase` 用 `crypto/rand` 逐词 `rand.Int(rand.Reader, big.NewInt(2048))`；`PasswordMeetsPolicy` 按策略；types.go 加两字段+三常量（英文注释说明 init/normal/disabled 语义与 disabled 为 P2 预留）
- [ ] **Step 4:** `go test ./internal/store/ ./internal/model/ && go build ./...` → PASS
- [ ] **Step 5:** Commit `feat(store): credential_state fields + mnemonic passphrase generator`

### Task 2: store 层凭据流转

**Files:**
- Modify: `internal/store/auth.go:21-40`（CreateUser）、`:81-87`（SetPassword）
- Modify: `cmd/sentia/main.go:75-79,118-125`（CreateUser 调用点传 normal）
- Test: `internal/store/auth_credentials_test.go`（新建）

**Interfaces:**
- Consumes: Task 1 常量与 `GeneratePassphrase`
- Produces:
  - `CreateUser(email, name, password string, isAdmin bool, groups []string, credentialState string) error` — bcrypt 哈希照旧；`credentialState==CredentialStateInit` 时 `InitialPassword=password`；其余状态 InitialPassword 留空
  - `SetPasswordAsInitial(id int64, password string) error` — 哈希 + `InitialPassword=password` + `credential_state=init`（管理员重置/重新生成统一走这）
  - `CompleteFirstLogin(id int64, name, newPassword string) error` — 事务：哈希 + `InitialPassword=""` + `credential_state=normal` + 更新 Name
  - `GetUserByEmail` 已有；`HasNonAdminUser() (bool, error)`
  - 删除/替换旧 `SetPassword`（调用点只剩 handleSetPassword，Task 3 一并改；本任务先保留旧函数避免编译断，Task 3 删）

- [ ] **Step 1: 失败测试**（OpenPlain 临时库）：init 创建 → 两列落值；normal 创建（admin 引导路径）→ InitialPassword 空；SetPasswordAsInitial → 回 init+新明文；CompleteFirstLogin → normal+清空+改名；HasNonAdminUser false→创建非 admin→true；AutoMigrate 存量行 default normal
- [ ] **Step 2:** `go test ./internal/store/` → FAIL
- [ ] **Step 3:** 实现（英文注释：明文列仅供交付展示、不参与认证）；main.go 两处 CreateUser 调用传 `model.CredentialStateNormal`
- [ ] **Step 4:** `go test ./... && go build ./...` → PASS
- [ ] **Step 5:** Commit `feat(store): credential state transitions + initial password stash`

### Task 3: 错误码 + 端点变更

**Files:**
- Modify: `internal/errcode/codes.go`（3 常量 + init Register）
- Modify: `internal/server/server.go:276-291`（路由）、`:542-563`（handleLogin）、`:621-642`（handleCreateUser）、`:685-701`（handleSetPassword）、me handler
- Create: `internal/server/credentials_helpers.go` + `internal/server/credentials_helpers_test.go`
- Test: `credentials_helpers_test.go`

**Interfaces:**
- Consumes: Task 1/2 全部 Produces
- Produces:
  - 错误码：`USER_INITIAL_PASSWORD_UNAVAILABLE`(404)、`USER_PASSWORD_TOO_WEAK`(400)、`USER_MUST_CHANGE_CREDENTIALS`(403，P1 预留仅注册)
  - `resolveCreatePassword(bodyPassword string, generate bool) (pw string, generated bool, errCode string)` — generate 优先调 GeneratePassphrase；手填不过 `PasswordMeetsPolicy` → `USER_PASSWORD_TOO_WEAK`
  - `evaluateCredentialUpdate(state, initialPassword, oldPasswordHash, bodyOld, bodyNew string) error` — init：免 old、`bodyNew != initialPassword`；normal：bodyOld 必填且 bcrypt 匹配；新密码过策略；返回 errcode 常量名或 ""
  - 端点：
    - `POST /api/users` body +`GeneratePassword bool`；响应用嵌入结构 `{model.User; InitialPassword string \`json:"initial_password,omitempty"\`}`；CreateUser 传 init；audit `user.create` 不变
    - `GET /api/users/:id/initial-password`（org:write）：state!=init 或明文空 → `USER_INITIAL_PASSWORD_UNAVAILABLE`；否则 `{password, credential_state}` + audit `user.initial_password.view`
    - `POST /api/users/me/credentials`（登录态）：body `{Name, NewPassword, OldPassword}`；成功 `CompleteFirstLogin` + audit `user.credentials.self_update` → `{ok:true}`
    - `POST /api/users/:id/password` 升级：body +`GeneratePassword`；成功走 `SetPasswordAsInitial` + audit `user.password.reset`；generate 时响应 `{ok:true, initial_password}`；手填路径同样过策略
    - `POST /api/login` 响应 +`first_run: bool`（= `!HasNonAdminUser()`）；`GET /api/me` 同；`GET /api/users` 行自动带 `credential_state`（json tag），`initial_password` 永不出现
  - 路由注册顺序：`/api/users/me/credentials` 在 `/api/users/:id/*` 之前注册

- [ ] **Step 1: 失败测试**：`resolveCreatePassword` 四分支（generate 优先/手填合法/手填弱密码/generate 忽略 body）；`evaluateCredentialUpdate` 五分支（init 免 old/新密=初始密码/normal 缺 old/normal old 错/normal old 对+策略过）；`TestUserJSONNoLeak`（UserWithGroups 序列化无 initial_password）
- [ ] **Step 2:** `go test ./internal/server/` → FAIL
- [ ] **Step 3:** 实现 codes.go 三码（注释带 spec 落点）、helpers、五处 handler 修改、路由注册
- [ ] **Step 4:** `go test ./... && go vet ./... && make lint-error-codes`（err.* 双侧文案在 Task 4 补齐后此门禁才全绿——本步骤先跑前三段，Task 4 Step 4 全量跑）→ 前三段 PASS
- [ ] **Step 5:** Commit `feat(server): credential endpoints — generate_password / initial-password view / me credentials`

### Task 4: i18n 词典双侧增量

**Files:**
- Modify: `web/src/i18n/zh-CN.ts`、`web/src/i18n/en-US.ts`
- Test: 既有键集一致性门禁（若有 parity 测试则跑；无则 `web/src/i18n/__tests__/parity.spec.ts` 新建：导入两词典，flatten 键集 diff 为空）

**Interfaces:**
- Produces: `onboard.*`（Step1 标题/两选项/跳过）、`preset.*`（UI 稿 §7.2 全量，含 5 预设名/描述/开通/凭据行/结果页）、`firstlogin.*`（§7.3 全量）、`org.credentialInit/credentialChanged/credentialView/credentialCopy/credentialRegen/resetInitial/inviteAutoGenLabel/inviteManualAdvanced`、`err.USER_INITIAL_PASSWORD_UNAVAILABLE/USER_PASSWORD_TOO_WEAK/USER_MUST_CHANGE_CREDENTIALS`（zh 文案取 PRD §6.3 表）、`common.*` 增量（§7.5）

- [ ] **Step 1:** 按 UI 稿 §7.1–§7.5 逐键录入 zh-CN.ts（键名以 UI 稿为准，英文值翻译自然）
- [ ] **Step 2:** en-US.ts 录入同键集（en 整页可用标准）
- [ ] **Step 3:** `cd web && npx vitest run src/i18n` → PASS（键集零差）；`make lint-error-codes` → 4/4 PASS
- [ ] **Step 4:** Commit `feat(i18n): onboard/preset/firstlogin dictionaries (zh+en)`

### Task 5: auth store + 路由守卫 + FirstLogin 页

**Files:**
- Modify: `web/src/stores/auth.ts`、`web/src/router.ts`
- Create: `web/src/views/FirstLogin.vue`、`web/src/ui/PasswordInput.vue`、`web/src/routerNav.ts`（纯函数）
- Test: `web/src/__tests__/routerNav.spec.ts`、`web/src/views/__tests__/FirstLogin.spec.ts`

**Interfaces:**
- Consumes: Task 4 i18n 键；后端 `/api/users/me/credentials`、login/me 的 `first_run`/`credential_state`
- Produces:
  - auth store：state +`firstRun: boolean`；login/load(me) 缓存 `resp.first_run`；action `completeFirstLogin(name, newPassword)` → POST → 重取 me（credential_state 变 normal、清跳转态）；`dismissOnboard()` 写 `localStorage.sentia_onboard_dismissed='1'`
  - `decideNav(toPath, ctx: {token: string|null, credentialState: string|null, firstRun: boolean, onboardDismissed: boolean}): string|true` — 优先级：无 token→/login ＞ init→/first-login（自身放行）＞ firstRun 且未跳过→/onboard（/onboard、/first-login、/login 放行）
  - router.ts：`beforeEach` 调 `decideNav`（ctx 取 auth store + localStorage）；新增顶层路由 `/onboard`（Onboard.vue）、`/first-login`；auth.load() 完成后若判定目标 ≠ true 则 `router.replace`
  - FirstLogin.vue：UI 稿 §4.6（name 预填/新密码/确认/规则行 rule-len、rule-diff/强度 progress/提交→completeFirstLogin→toast→push('/')/退出登录 link）；testid 全按 §9
  - PasswordInput.vue：v-model + eye 切换（`firstlogin-toggle-password` 类 testid 由页面传 slot/prop）

- [ ] **Step 1: 失败测试**：routerNav 纯函数 8 分支（覆盖 Review Focus 1 的判定矩阵）；FirstLogin 挂载测试（@vue/test-utils + mock api）：规则预检禁用提交、新密≠确认报错、提交成功调用 store action、err code 展示
- [ ] **Step 2:** `cd web && npm i -D @vue/test-utils`，然后 `npx vitest run` → 新用例 FAIL
- [ ] **Step 3:** 实现（英文注释）
- [ ] **Step 4:** `npx vitest run && npm run build` → PASS
- [ ] **Step 5:** Commit `feat(web): first-login page + credential/onboard route guards`

### Task 6: Onboard 页 + 预设开通组件

**Files:**
- Create: `web/src/views/Onboard.vue`、`web/src/ui/PresetProvision.vue`、`web/src/ui/presets.ts`
- Test: `web/src/ui/__tests__/presets.spec.ts`、`web/src/ui/__tests__/PresetProvision.spec.ts`

**Interfaces:**
- Consumes: T5 store；T4 i18n；`POST /users {email,name,groups,is_admin:false,generate_password:true}`
- Produces:
  - `presets.ts`：`PRESETS: Array<{key: string, groups: string[]}>` = product/project_admin/development(+architect)/testing/operations；预设名/描述走 i18n `preset.name-{key}`/`preset.desc-{key}`
  - PresetProvision.vue：props `{embedded?: boolean}`、emit `finish(created: ProvisionedUser[])`；`ProvisionedUser = {id, email, name, groups, password}`；卡：name 预填 t(preset.name-{key})、email、开通按钮 → 行入 created list（明文+复制+重新生成 `POST /users/:id/password {generate_password:true}`）；本地 email 查重；testid 按 §9
  - Onboard.vue：内部 step 状态机 choose→preset→done；`?step=preset` 深链；skip→dismissOnboard()+push('/')；manual→dismissOnboard()+push('/settings/org')；done 步渲染结果表（copy-all/go-org/go-dash）
- [ ] **Step 1: 失败测试**：presets 数据完整性（5 项、development 含 architect、key 唯一）；PresetProvision：mock api 开通成功追加行并回显密码、email 重复 inline 错误、regen 替换密码
- [ ] **Step 2:** vitest FAIL → **Step 3:** 实现 → **Step 4:** `npx vitest run && npm run build` PASS
- [ ] **Step 5:** Commit `feat(web): /onboard wizard + role preset provisioning`

### Task 7: Org.vue 凭据列 + 邀请 modal 自动生成

**Files:**
- Create: `web/src/ui/CredentialCell.vue`
- Modify: `web/src/views/Org.vue`（人员 tab）
- Test: `web/src/ui/__tests__/CredentialCell.spec.ts`

**Interfaces:**
- Consumes: `GET /users/:id/initial-password`；T6 PresetProvision（modal 宿主）；T4 org.* 键
- Produces: CredentialCell props `{userId, state}`，state=init 显示 warning 徽标「待首次设置」+ 查看（GET → 明文 30s 自动回掩码）+ 复制；normal 显示 success「已就绪」；Org 人员表加列；工具栏「按职能开通」按钮（AppModal 宿主 PresetProvision，org-preset-open）；邀请 modal：autogen toggle 默认开（org-invite-autogen-toggle）+「高级：手动指定」折叠（org-invite-manual-input），创建成功行内/模态内回显 initial_password 一次+复制；行内重置密码 = confirm → `POST /users/:id/password {generate_password:true}` → toast 新密码
- [ ] **Step 1: 失败测试**（CredentialCell 两态 + 查看过期回掩码，viem fake timers）
- [ ] **Step 2:** FAIL → **Step 3:** 实现 → **Step 4:** `npx vitest run && npm run build` PASS
- [ ] **Step 5:** Commit `feat(web): org credentials column + autogen invite`

### Task 8: e2e（web/e2e + 根 e2e/tests）

**Files:**
- Modify: `web/playwright.config.ts`（webServer 数组化：8400 空库 serve-only 第二实例）
- Create: `web/e2e/onboarding.spec.ts`、`e2e/tests/onboarding-api.spec.ts`
- Test: 两文件本身

**Interfaces:**
- Consumes: §9 testid；T1–T7 全部；helpers.ts 的 login/watchConsole（8400 用例自备 `loginRaw(page, 'admin@sentia.local', 'sentia-admin')`）
- Produces: 
  - web/e2e/onboarding.spec.ts：`test.use({ baseURL: 'http://127.0.0.1:8400' })`；主线 = §9 建议（onboard-page 可见 → skip → org-preset-open → development 卡 email → provision → 行内词组断言 `^[a-z]+(-[a-z]+){4}$` → finish → 结果表 → 新 context 成员登录 → URL=/first-login → 改名改密 → '/' → admin 视角状态徽标翻转+明文入口消失）
  - e2e/tests/onboarding-api.spec.ts：API 级（page.request + authHeaders，参照 rbac.spec 模式）：generate_password 响应含 5 词明文一次；login/me/users 带 credential_state；me/credentials init 免 old、normal 缺 old 报 AUTH_INVALID_CREDENTIALS；view 端点 non-org:write 403、清态后 USER_INITIAL_PASSWORD_UNAVAILABLE
- [ ] **Step 1:** web/playwright.config.ts webServer 改数组：原 8399 demo 实例不动 + 新增 `{command: go build + rm -rf .e2e-onboard-data + exec serve --addr 127.0.0.1:8400 --data .e2e-onboard-data, url: http://127.0.0.1:8400/, port 覆盖}`；确认 demo 预置是否含非 admin 用户（决定 8399 用例是否受 first_run 影响——若含则无影响，若不含则现有套件登录后会被劫持到 /onboard，需在 helpers login 后统一 dismiss）
- [ ] **Step 2:** 写 onboarding.spec.ts（英文 describe/test 名）
- [ ] **Step 3:** `cd web && npx playwright test e2e/onboarding.spec.ts` → PASS；再全量 `npx playwright test` → 全绿（存量不回归）
- [ ] **Step 4:** 写根 e2e/tests/onboarding-api.spec.ts；跑根套件命令（查根 playwright 配置位置）→ PASS
- [ ] **Step 5:** Commit `test(e2e): onboarding UI mainline + API contract specs`

### Task 9: 覆盖率与全量验证

**Files:**
- Modify: `web/package.json`（devDeps + `test:unit:coverage`）、`Makefile`（`test-cov` target）

- [ ] **Step 1:** `cd web && npm i -D @vitest/coverage-v8`（@vue/test-utils 已在 T5 装）；scripts 加 `"test:unit:coverage": "vitest run --coverage"`
- [ ] **Step 2:** Makefile 加：`test-cov: go test ./... -coverprofile=cover.out && go tool cover -func=cover.out | tail -1 && cd web && npm run test:unit:coverage`
- [ ] **Step 3:** 全量：`make test-cov && make lint-error-codes && go vet ./... && cd web && npm run build && npx playwright test` + 根套件 → 全绿；记录两处覆盖率数字（新增代码行覆盖：store/passphrase、credentials helpers、routerNav、FirstLogin、PresetProvision、CredentialCell 应 ≥85%）
- [ ] **Step 4:** Commit `chore(test): coverage tooling + full-suite green`

### Task 10: 全分支终审

- [ ] **Step 1:** code-reviewer agent 审 `git diff main...feat/member-onboarding`（关注：明文泄漏、权限边界、守卫绕过、i18n 键差、e2e 红线）
- [ ] **Step 2:** 修复 findings 并复跑受影响测试；提交
- [ ] **Step 3:** 汇报：变更清单、测试结果、覆盖率数字、遗留（P1/P2 项）
