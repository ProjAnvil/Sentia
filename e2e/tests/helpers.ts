// 全局辅助：登录、console error 收集、toast 断言
import { test, expect, type Page } from '@playwright/test'

export const ADMIN = { email: 'admin@sentia.local', password: 'sentia-admin' }
export const PM = { email: 'pm@jiade.demo', password: 'demo123' }
export const QA = { email: 'qa@jiade.demo', password: 'demo123' }

/** 收集页面 console error，测试结束断言为空（排除已知的非应用错误）。 */
export function watchConsole(page: Page): string[] {
  const errors: string[] = []
  page.on('console', (msg) => {
    if (msg.type() !== 'error') return
    const text = msg.text()
    // 忽略浏览器内部/网络层面的噪音（如下载、prefetch、4xx 资源加载提示）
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
  // 侧边栏与用户区出现(logout 随 sidebar IA 批次移入侧栏 footer 的 drawer/rail 两种形态,均以按钮呈现)
  await expect(page.locator('aside nav.menu')).toBeVisible()
  await expect(page.getByRole('button', { name: '退出', exact: true })).toBeVisible()
}

export async function expectNoErrors(errors: string[]) {
  expect(errors, `console 出现错误:\n${errors.join('\n')}`).toEqual([])
}

/** 断言 toast 出现，可传正则约束文案。 */
export async function expectToast(page: Page, pattern?: RegExp) {
  const alert = page.locator('.toast .alert').last()
  await expect(alert).toBeVisible()
  if (pattern) await expect(alert).toContainText(pattern)
}

/** 按 fieldset 的 legend 文本填写字段。默认在打开的对话框内查找；传 scope 可切到页面级表单（如 /features/new）。
 *  纯文本字段走 fill；markdown 字段（Vditor）无可见 input/textarea（只有隐藏的 file/textarea），
 *  需点击 contenteditable 后键盘输入才能触发其 input → v-model 链。 */
export async function fillLegend(page: Page, legend: string, value: string, scope = 'dialog[open] .modal-box') {
  const fs = page
    .locator(`${scope} fieldset`, { has: page.locator('legend', { hasText: legend }) })
    .first()
  const plain = fs.locator('input:not([type=file]), textarea').first()
  // 等待而非瞬时探测：普通字段在对话框打开后很快可见；markdown 字段的隐藏 textarea 永不可见，
  // 2s 后落入 contenteditable 分支（click 自带等待覆盖 Vditor 异步挂载）
  const isPlain = await plain.waitFor({ state: 'visible', timeout: 2000 }).then(() => true, () => false)
  if (isPlain) {
    await plain.fill(value)
    return
  }
  const ce = fs.locator('.vditor-wysiwyg [contenteditable="true"]').first()
  await ce.click()
  await page.keyboard.type(value)
}

/** 在确认对话框（FeedbackHost）点击确定/取消。 */
export async function confirmDialog(page: Page, yes: boolean) {
  const dlg = page.locator('dialog[open]').last()
  await expect(dlg).toBeVisible()
  await dlg.getByRole('button', { name: yes ? '确定' : '取消' }).click()
}
