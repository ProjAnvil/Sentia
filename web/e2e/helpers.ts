import { expect, type Locator, type Page } from '@playwright/test'

// Jiade demo data preset users (internal/demo/demo.go, password demo123 for all)
// pm = product group (feature:read/write allowed, gate:confirm allowed, entity:write denied)
// dev = development group (extra entity:write allowed, used for template/interface write paths)
export const PM = { email: 'pm@jiade.demo', password: 'demo123', name: '林晓岚' }
export const DEV = { email: 'dev@jiade.demo', password: 'demo123', name: '周明远' }
// sidebar IA section 3/D4: the project_admin group holds material:write; the only non-admin role that can see the material management group (dev no longer sees it)
export const PADMIN = { email: 'padmin@jiade.demo', password: 'demo123', name: '方雨桐' }
// sidebar IA section 11/S9 seed: the testing group holds defect:write (alongside development/admin); user for the defect write path
export const QA = { email: 'qa@jiade.demo', password: 'demo123', name: '吴倩文' }
// system administrator (created on first boot by cmd/sentia demo/serve): the only user who sees all dev/design/knowledge/material groups
export const ADMIN = { email: 'admin@sentia.local', password: 'sentia-admin', name: '系统管理员' }

// real UI login flow: /login form -> submit -> jump to dashboard (header title appearing means Layout mounted).
// the dashboard may carry ?project=<key>: when a project was adopted on the same page, localStorage memory survives login (URL sync semantics).
export async function login(page: Page, user: { email: string; password: string } = PM) {
  await page.goto('/login')
  await page.getByPlaceholder('邮箱').fill(user.email)
  await page.getByPlaceholder('密码').fill(user.password)
  await page.getByRole('button', { name: '登录' }).click()
  await expect(page.locator('header span.font-semibold')).toHaveText('仪表盘')
  await expect(page).toHaveURL(/\/(\?project=P\d+)?$/)
}

// collect uncaught page errors (pageerror) for navigation-no-crash style assertions
export function collectPageErrors(page: Page): string[] {
  const errors: string[] = []
  page.on('pageerror', (err) => errors.push(String(err)))
  return errors
}

// toast text assertion: error toasts have role=alert, others role=status (web/src/ui/FeedbackHost.vue).
// scope to the .toast-item container: a page-level role=alert banner (e.g. the read-only hint bar) must not satisfy a toast assertion (otherwise strict double match).
export function expectToast(page: Page, text: string | RegExp) {
  return expect(page.locator('.toast-item').filter({ hasText: text })).toBeVisible()
}

// DataTable row location: exclude the empty-state row (it has only one colspan td, no first-column entity data)
export function tableRows(page: Page) {
  return page.locator('table tbody tr:has(td:nth-child(2))')
}

// RBAC v2: architect (global architecture group + Jiade project owner, demo seed)
export const ARCH = { email: 'arch@jiade.demo', password: 'demo123', name: '沈立群' }
// plain development member (project member, no lead designation): control user for whom template management (template:write) is invisible (2026-11-20 project owner ruling)
export const DEV2 = { email: 'dev2@jiade.demo', password: 'demo123', name: '王浩然' }
export const QA2 = { email: 'qa2@jiade.demo', password: 'demo123', name: '陈思远' }

// RBAC v2: page.request does not share localStorage (Bearer token), so attach the auth header manually
export async function authHeaders(page: Page): Promise<Record<string, string>> {
  const token = await page.evaluate(() => localStorage.getItem('sentia_token'))
  return { Authorization: `Bearer ${token}` }
}

// unified response envelope (T3, user ruling 2026-11-17): every /api 2xx JSON body goes through server envelope.go
// wrapped as {"code":"OK","message":"ok","data":<original body>,"request_id"}; the error body is
// {"code","message","data":null}. All three consequences for e2e are handled in helpers:
//   wrapped()    - route.fulfill stubs of real /api endpoints must carry the envelope themselves (stubs bypass server middleware,
//                  the SPA interceptor unwraps as usual; a bare body would be treated as an unwrapped legacy body by the http.ts defense pass-through);
//   wrappedErr() - error stubs (fulfill 4xx/5xx JSON) use the error envelope shape (code/message/data:null);
//   unwrap()     - page.request / waitForResponse consume the live bare body; 2xx payloads need to match the SPA
//                  the same one-shot unwrap as http.ts; error bodies / legacy shapes pass through verbatim (mirrors its defensive branch).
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
