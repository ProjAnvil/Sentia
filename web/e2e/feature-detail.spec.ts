import { test, expect } from '@playwright/test'
import { login, PM } from './helpers'

test.describe('功能详情', () => {
  test('无效 id：NotFoundState 出现且「返回功能列表」可用', async ({ page }) => {
    await login(page, PM)
    await page.goto('/features/999999')

    // 后端 404 → useAsyncPage notFound → NotFoundState（role=alert）
    const notFound = page.getByRole('alert').filter({ hasText: '找不到该功能' })
    await expect(notFound).toBeVisible()
    await expect(notFound).toContainText('该功能可能已被删除，或链接不正确。')

    // 返回列表：跳转 /features，列表页展示 demo 功能
    await notFound.getByRole('link', { name: '返回功能列表' }).click()
    await expect(page).toHaveURL(/\/features$/)
    await expect(page.locator('header span.font-semibold')).toHaveText('业务需求')
    await expect(page.getByText('对公账户余额查询')).toBeVisible()
  })

  test('面包屑：功能链接可见、当前项 aria-current，点击回功能列表', async ({ page }) => {
    await login(page, PM)
    // 从功能列表进入 demo 功能详情（不硬编码 id，与 confirm-dialog.spec 同路径）
    await page.goto('/features')
    await page.getByRole('row', { name: /查看功能 #\d+ 对公账户余额查询/ }).click()
    await expect(page.getByRole('heading', { name: /对公账户余额查询/ })).toBeVisible()

    // daisyUI breadcrumbs：首项「功能」链接 + 当前项 li（#id 标题）aria-current="page"
    const crumbs = page.locator('.breadcrumbs')
    await expect(crumbs.getByRole('link', { name: '业务需求', exact: true })).toBeVisible()
    await expect(crumbs.locator('li[aria-current="page"]')).toContainText(/对公账户余额查询/)

    await crumbs.getByRole('link', { name: '业务需求', exact: true }).click()
    await expect(page).toHaveURL(/\/features$/)
  })

  // UIUX-G closeout (2026-11-15): route-level dirty guard — in-page tab switches
  // already asked; leaving the page via the sidebar dropped the spec draft silently.
  test('spec 草稿 dirty 经侧栏离开：确认弹窗拦截导航', async ({ page }) => {
    await login(page, PM)
    await page.goto('/features')
    await page.getByRole('row', { name: /查看功能 #\d+ 对公账户余额查询/ }).click()
    await expect(page.getByRole('heading', { name: /对公账户余额查询/ })).toBeVisible()

    // spec tab（默认）：legacy 全量组只读（§9.4 a），先切到 shard 分组才出现编辑入口
    await page.getByRole('combobox', { name: 'spec 分组（系统需求分片）' }).selectOption({ label: 'core-banking · 余额查询与缓存失效' })
    // 进入编辑并改动草稿（tablist 工具条上的编辑按钮，区别于需求行的编辑）
    const toolbar = page.getByRole('tablist').locator('../..') // tablist → overflow 盒 → 工具条
    await toolbar.getByRole('button', { name: '编辑', exact: true }).click()
    const draft = page.locator('textarea.font-mono')
    await expect(draft).toBeVisible()
    await draft.fill('# e2e-fd-dirty-route-leave-marker')

    // 侧栏离开 → confirmDialog；取消后留在功能详情且草稿原样
    await page.getByRole('navigation', { name: '主导航' }).getByRole('link', { name: '业务需求', exact: true }).click()
    const dlg = page.locator('dialog.modal[open]')
    await expect(dlg).toContainText('未保存')
    await dlg.getByRole('button', { name: '取消' }).click()
    await expect(page).toHaveURL(/\/features\/\d+$/)
    await expect(page.locator('textarea.font-mono')).toHaveValue('# e2e-fd-dirty-route-leave-marker')
  })
})
