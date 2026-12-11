// global helpers: login, console error collection, toast assertions
import { test, expect, type Page } from '@playwright/test'

export const ADMIN = { email: 'admin@sentia.local', password: 'sentia-admin' }
export const PM = { email: 'pm@jiade.demo', password: 'demo123' }
export const QA = { email: 'qa@jiade.demo', password: 'demo123' }

/** Collect page console errors and assert empty at test end (excluding known non-application errors). */
export function watchConsole(page: Page): string[] {
  const errors: string[] = []
  page.on('console', (msg) => {
    if (msg.type() !== 'error') return
    const text = msg.text()
    // ignore browser-internal / network noise (downloads, prefetch, 4xx resource hints)
    if (text.includes('Download is done') || text.includes('net::ERR_ABORTED') || text.includes('Failed to load resource')) return
    errors.push(text)
  })
  page.on('pageerror', (err) => errors.push(`pageerror: ${err.message}`))
  return errors
}

export async function login(page: Page, creds = PM) {
  await page.goto('/login')
  await page.getByPlaceholder('邮箱').fill(creds.email)
  await page.getByPlaceholder('密码').fill(creds.password)
  await page.getByRole('button', { name: '登录' }).click()
  await expect(page).toHaveURL(/\/$/)
  // sidebar and user area appear (logout moved into the sidebar footer with the sidebar IA batch; both drawer/rail shapes render it as a button)
  await expect(page.locator('aside nav.menu')).toBeVisible()
  await expect(page.getByRole('button', { name: '退出', exact: true })).toBeVisible()
}

export async function expectNoErrors(errors: string[]) {
  expect(errors, `console 出现错误:\n${errors.join('\n')}`).toEqual([])
}

/** Assert a toast appears; pass a regex to constrain the copy. */
export async function expectToast(page: Page, pattern?: RegExp) {
  const alert = page.locator('.toast .alert').last()
  await expect(alert).toBeVisible()
  if (pattern) await expect(alert).toContainText(pattern)
}

/** Fill fields by fieldset legend text. By default looks inside the open dialog; pass scope for page-level forms (e.g. /features/new).
 *  Plain-text fields use fill; markdown fields (Vditor) have no visible input/textarea (only hidden file/textarea),
 *  so click contenteditable and type to trigger its input -> v-model chain. */
export async function fillLegend(page: Page, legend: string, value: string, scope = 'dialog[open] .modal-box') {
  const fs = page
    .locator(`${scope} fieldset`, { has: page.locator('legend', { hasText: legend }) })
    .first()
  const plain = fs.locator('input:not([type=file]), textarea').first()
  // wait rather than probe instantly: ordinary fields become visible soon after the dialog opens; the hidden textarea of a markdown field is never visible,
  // after 2s falls into the contenteditable branch (click auto-wait covers the async Vditor mount)
  const isPlain = await plain.waitFor({ state: 'visible', timeout: 2000 }).then(() => true, () => false)
  if (isPlain) {
    await plain.fill(value)
    return
  }
  const ce = fs.locator('.vditor-wysiwyg [contenteditable="true"]').first()
  await ce.click()
  await page.keyboard.type(value)
}

/** Click OK / Cancel in a confirm dialog (FeedbackHost). */
export async function confirmDialog(page: Page, yes: boolean) {
  const dlg = page.locator('dialog[open]').last()
  await expect(dlg).toBeVisible()
  await dlg.getByRole('button', { name: yes ? '确定' : '取消' }).click()
}
