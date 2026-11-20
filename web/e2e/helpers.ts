import { expect, type Locator, type Page } from '@playwright/test'

// Jiade 演示数据预置用户（internal/demo/demo.go，密码统一 demo123）
// pm=产品组（feature:read/write ✓ gate:confirm ✓ entity:write ✗）
// dev=开发组（额外 entity:write ✓，用于模板/接口写路径）
export const PM = { email: 'pm@jiade.demo', password: 'demo123', name: '林晓岚' }
export const DEV = { email: 'dev@jiade.demo', password: 'demo123', name: '周明远' }
// sidebar IA §3/D4：project_admin 组持 material:write——物料管理组唯一非 admin 可见角色（dev 现不可见）
export const PADMIN = { email: 'padmin@jiade.demo', password: 'demo123', name: '方雨桐' }
// sidebar IA §11/S9 seed：testing 组持 defect:write（与 development/admin 并列）——缺陷写路径用户
export const QA = { email: 'qa@jiade.demo', password: 'demo123', name: '吴倩文' }
// 系统管理员（cmd/sentia demo/serve 首启创建）：唯一同时见研发/设计/知识库/物料全部分组的用户
export const ADMIN = { email: 'admin@sentia.local', password: 'sentia-admin', name: '系统管理员' }

// 真实 UI 登录流程：/login 表单 → 提交 → 跳转仪表盘（顶栏标题出现即 Layout 挂载完成）。
// 仪表盘可能携带 ?project=<key>：同页此前采纳过项目时 localStorage 记忆跨登录保留（URL 同步语义）。
export async function login(page: Page, user: { email: string; password: string } = PM) {
  await page.goto('/login')
  await page.getByPlaceholder('邮箱').fill(user.email)
  await page.getByPlaceholder('密码').fill(user.password)
  await page.getByRole('button', { name: '登录' }).click()
  await expect(page.locator('header span.font-semibold')).toHaveText('仪表盘')
  await expect(page).toHaveURL(/\/(\?project=P\d+)?$/)
}

// 收集页面未捕获错误（pageerror），供「导航无崩溃」类断言使用
export function collectPageErrors(page: Page): string[] {
  const errors: string[] = []
  page.on('pageerror', (err) => errors.push(String(err)))
  return errors
}

// toast 文本断言：error toast 带 role=alert，其余 role=status（web/src/ui/FeedbackHost.vue）。
// 限定 .toast-item 容器：页面级 role=alert 横幅（如只读提示条）不得满足 toast 断言（否则 strict 双匹配）。
export function expectToast(page: Page, text: string | RegExp) {
  return expect(page.locator('.toast-item').filter({ hasText: text })).toBeVisible()
}

// DataTable 行定位：排除空态行（空态行只有一个跨列 td，无第一列实体数据）
export function tableRows(page: Page) {
  return page.locator('table tbody tr:has(td:nth-child(2))')
}

// RBAC v2：架构师（全局 架构 组 + Jiade 项目 owner，demo seed）
export const ARCH = { email: 'arch@jiade.demo', password: 'demo123', name: '沈立群' }
// 普通开发成员（项目 member、无负责人 designation）：模板管理（template:write）不可见的对照用户（2026-11-20 项目owner裁决）
export const DEV2 = { email: 'dev2@jiade.demo', password: 'demo123', name: '王浩然' }
export const QA2 = { email: 'qa2@jiade.demo', password: 'demo123', name: '陈思远' }

// RBAC v2：page.request 不共享 localStorage（Bearer token），鉴权头手工附加
export async function authHeaders(page: Page): Promise<Record<string, string>> {
  const token = await page.evaluate(() => localStorage.getItem('sentia_token'))
  return { Authorization: `Bearer ${token}` }
}

// 统一响应包装（T3，user ruling 2026-11-17）：所有 /api 2xx JSON 体经 server envelope.go
// 包成 {"code":"OK","message":"ok","data":<原体>,"request_id"}；错误体为
// {"code","message","data":null}。对 e2e 的三个后果都在 helpers 落地：
//   wrapped()    — route.fulfill 桩掉真实 /api 端点时必须自带包装（桩绕过 server 中间件，
//                  SPA 拦截器照常解包；裸体会被 http.ts 的防御直通分支当成未包装遗留体）；
//   wrappedErr() — 错误桩（fulfill 4xx/5xx JSON）用错误包装形状（code/message/data:null）；
//   unwrap()     — page.request / waitForResponse 消费的是线上裸体，2xx 载荷需要与 SPA
//                  http.ts 相同的一次性解包；错误体/遗留形状原样透传（镜像其防御分支）。
export function wrapped(body: unknown) {
  return { code: 'OK', message: 'ok', data: body, request_id: 'r_e2e' }
}

export function wrappedErr(code: string, message: string) {
  return { code, message, data: null }
}

export async function unwrap(res: { json(): Promise<any> }): Promise<any> {
  const body = await res.json()
  if (body && typeof body === 'object' && (body as Record<string, unknown>).code === 'OK' && 'data' in body) {
    return (body as { data: unknown }).data
  }
  return body
}

// ---------- human-key cutover: nested detail URL builders (/projects/:pkey/…) ----------
// URLs address entities by key; specs create rows through the API (numeric ids) — these
// helpers resolve the key-shaped route from the API payloads (one page request each).
export async function pkeyOf(page: Page, h: Record<string, string>, projectId: number): Promise<string> {
  const projects = await page.request.get('/api/projects', { headers: h }).then(unwrap)
  const hit = (projects || []).find((p: any) => Number(p.id) === Number(projectId))
  if (!hit?.key) throw new Error(`project ${projectId} has no key`)
  return String(hit.key)
}

export async function featureUrlOf(page: Page, h: Record<string, string>, featureId: number): Promise<string> {
  const f = await page.request.get(`/api/features/${featureId}`, { headers: h }).then(unwrap)
  return `/projects/${await pkeyOf(page, h, f.project_id)}/features/${f.key}`
}

export async function defectUrlOf(page: Page, h: Record<string, string>, defectId: number): Promise<string> {
  const d = await page.request.get(`/api/defects/${defectId}`, { headers: h }).then(unwrap)
  const f = await page.request.get(`/api/features/${d.feature_id}`, { headers: h }).then(unwrap)
  return `/projects/${await pkeyOf(page, h, f.project_id)}/defects/${d.key}`
}

export async function pipelineUrlOf(page: Page, h: Record<string, string>, pipelineId: number): Promise<string> {
  const p = await page.request.get(`/api/pipelines/${pipelineId}`, { headers: h }).then(unwrap)
  const f = await page.request.get(`/api/features/${p.feature_id}`, { headers: h }).then(unwrap)
  return `/projects/${await pkeyOf(page, h, f.project_id)}/pipelines/${p.key}`
}

// fillMd types markdown into a unified MarkdownEditor (Vditor IR surface): the host div
// carries data-testid (md-editor by default, per-surface suffixes for multi-editor pages)
// and the editing area is its contenteditable child.
export function mdSurface(page: Page, testid = 'md-editor') {
  // Vditor keeps a hidden empty pre beside the live one — pin the visible editing surface.
  return page.getByTestId(testid).locator('pre[contenteditable="true"]:visible')
}

export async function fillMd(page: Page, text: string, testid = 'md-editor') {
  // Vditor IR only runs genuine keystrokes through its input pipeline (a wholesale
  // DOM insert via locator.fill() never reaches the v-model) — click, select all, type.
  await typeIntoMd(page.getByTestId(testid), text, page)
}

// fillMdIn is the scoped variant of fillMd (modal/panel-bounded editors).
export async function fillMdIn(scope: Locator, text: string, testid: string, page: Page) {
  await typeIntoMd(scope.getByTestId(testid), text, page)
}

// typeIntoMd waits for Vditor's async init (toolbar DOM + settle), then wholesale-inserts
// the text (locator.fill). Vditor's input processing is asynchronous — the v-model lands a
// few hundred ms AFTER the DOM — so the helper also settles post-fill; callers asserting on
// derived state (dirty/save-enabled) should keep polling expects.
async function typeIntoMd(host: Locator, text: string, page: Page) {
  await host.locator('.vditor-toolbar').waitFor({ state: 'visible' })
  await page.waitForTimeout(300)
  const surface = host.locator('pre[contenteditable="true"]:visible')
  await surface.fill(text)
  await page.waitForTimeout(250)
}
