import { expect, type Page } from '@playwright/test'

// Jiade 演示数据预置用户（internal/demo/demo.go，密码统一 demo123）
// pm=产品组（feature:read/write ✓ gate:confirm ✓ entity:write ✗）
// dev=开发组（额外 entity:write ✓，用于模板/接口写路径）
export const PM = { email: 'pm@jiade.demo', password: 'demo123', name: '产品经理' }
export const DEV = { email: 'dev@jiade.demo', password: 'demo123', name: '开发组长' }
// sidebar IA §3/D4：project_admin 组持 material:write——物料管理组唯一非 admin 可见角色（dev 现不可见）
export const PADMIN = { email: 'padmin@jiade.demo', password: 'demo123', name: '项目管理' }
// sidebar IA §11/S9 seed：testing 组持 defect:write（与 development/admin 并列）——缺陷写路径用户
export const QA = { email: 'qa@jiade.demo', password: 'demo123', name: '测试工程师' }
// 系统管理员（cmd/sentia demo/serve 首启创建）：唯一同时见研发/设计/知识库/物料全部分组的用户
export const ADMIN = { email: 'admin@sentia.local', password: 'sentia-admin', name: '系统管理员' }

// 真实 UI 登录流程：/login 表单 → 提交 → 跳转仪表盘（顶栏标题出现即 Layout 挂载完成）
export async function login(page: Page, user: { email: string; password: string } = PM) {
  await page.goto('/login')
  await page.getByPlaceholder('邮箱').fill(user.email)
  await page.getByPlaceholder('密码').fill(user.password)
  await page.getByRole('button', { name: '登录' }).click()
  await expect(page.locator('header span.font-semibold')).toHaveText('仪表盘')
  await expect(page).toHaveURL(/\/$/)
}

// 收集页面未捕获错误（pageerror），供「导航无崩溃」类断言使用
export function collectPageErrors(page: Page): string[] {
  const errors: string[] = []
  page.on('pageerror', (err) => errors.push(String(err)))
  return errors
}

// toast 文本断言：error toast 带 role=alert，其余 role=status（web/src/ui/FeedbackHost.vue）
export function expectToast(page: Page, text: string | RegExp) {
  return expect(page.locator('[role="alert"], [role="status"]').filter({ hasText: text })).toBeVisible()
}

// DataTable 行定位：排除空态行（空态行只有一个跨列 td，无第一列实体数据）
export function tableRows(page: Page) {
  return page.locator('table tbody tr:has(td:nth-child(2))')
}

// RBAC v2：架构师（全局 架构 组 + Jiade 项目 owner，demo seed）
export const ARCH = { email: 'arch@jiade.demo', password: 'demo123', name: '架构师' }

// RBAC v2：page.request 不共享 localStorage（Bearer token），鉴权头手工附加
export async function authHeaders(page: Page): Promise<Record<string, string>> {
  const token = await page.evaluate(() => localStorage.getItem('sentia_token'))
  return { Authorization: `Bearer ${token}` }
}
