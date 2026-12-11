import { test, expect } from '@playwright/test'
import { watchConsole, login, expectNoErrors, expectToast, fillLegend, confirmDialog, PM, ADMIN } from './helpers'

test.describe('交互：发布记录（管理员）', () => {
  test('发布列表加载；有数据时查看弹窗与重发 Webhook 有反馈', async ({ page }) => {
    const errors = watchConsole(page)
    await login(page, ADMIN)
    await page.goto('/releases')
    await expect(page.locator('thead')).toContainText('版本')
    const rows = page.locator('tbody tr')
    if ((await rows.count()) > 0) {
      // View detail: right-side subpage (DetailPanel, ?release=<key> syncs the URL, 2026-11-20 shareable-link batch)
      await rows.first().getByRole('button', { name: '查看' }).click()
      await expect(page.getByText('发布单详情')).toBeVisible()
      await expect(page.getByText('回滚说明')).toBeVisible()
      await expect(page).toHaveURL(/release=/)
      await page.locator('[data-testid="detail-panel-close"]').click()
      // Resend webhook: pass the DOM confirm dialog first, then send the request;
      // No CI URL configured expects an error hint; a configured one expects a success hint; both are valid feedback
      const respPromise = page.waitForResponse((r) => r.url().includes('/resend-webhook'))
      await rows.first().getByRole('button', { name: '重发 Webhook' }).click()
      await expect(page.locator('dialog[open]').last()).toContainText('重发部署通知')
      await page.locator('dialog[open]').last().getByRole('button', { name: '确认重发' }).click()
      const resp = await respPromise
      expect([200, 400, 500]).toContain(resp.status())
      await expectToast(page)
    } else {
      // Demo data has no release records: rendering the table header is enough for a healthy page
      await expect(page.locator('tbody')).toBeEmpty()
    }
    await expectNoErrors(errors)
  })
})

test.describe('交互：机器环境（管理员）', () => {
  test('重新探测：发出请求并出现完成提示', async ({ page }) => {
    const errors = watchConsole(page)
    await login(page, ADMIN)
    await page.goto('/probes')
    const respPromise = page.waitForResponse((r) => r.url().includes('/api/probes/refresh'))
    await page.getByRole('button', { name: '重新探测' }).click()
    const resp = await respPromise
    expect(resp.status()).toBe(200)
    await expectToast(page, /探测完成/)
    await expectNoErrors(errors)
  })
})

test.describe('交互：组织与权限（管理员）', () => {
  test('人员：邀请 → 重置密码 → 删除；矩阵页签切换与权限开关', async ({ page }) => {
    const errors = watchConsole(page)
    await login(page, ADMIN)
    await page.goto('/org')

    // invite people (onboarding batch: an initial password is generated automatically, no password input;
    // after creation the dialog shows credentials once; clicking OK closes it)
    const email = `e2e-${Date.now()}@test.local`
    await page.getByRole('button', { name: '邀请人员' }).click()
    const dlg = page.locator('dialog[open] .modal-box')
    await fillLegend(page, '邮箱', email)
    await fillLegend(page, '姓名', 'E2E测试员')
    const respPromise = page.waitForResponse((r) => r.url().includes('/api/users') && r.request().method() === 'POST')
    await dlg.locator('[data-testid="org-invite-create"]').click()
    expect((await respPromise).status()).toBe(200)
    // credentials shown once (email + initial password phrase); after confirming close, the member list shows a row
    await expect(dlg.getByText('初始密码')).toBeVisible()
    await dlg.getByRole('button', { name: '确定', exact: true }).click()
    // 2026-11-21 org page rework: the member list is card rows (no table)
    const row = page.locator('[data-testid="org-members-pane"] div.group', { hasText: email }).first()
    await expect(row).toBeVisible()

    // reset initial password: inline menu (member actions) -> confirm dialog OK -> POST /users/:id/password
    await row.getByRole('button', { name: /成员操作/ }).click()
    await row.locator('[data-testid^="org-user-resetpw-"]').click()
    await expect(page.locator('dialog[open]').last()).toContainText('重新发放初始密码')
    const pwdResp = page.waitForResponse((r) => r.url().includes('/password'))
    await confirmDialog(page, true)
    expect((await pwdResp).status()).toBe(200)
    await expectToast(page, /已重新发放初始密码/)

    // delete user (same inline row menu)
    await row.getByRole('button', { name: /成员操作/ }).click()
    const delResp = page.waitForResponse((r) => r.url().includes(`/api/users/`) && r.request().method() === 'DELETE')
    await row.locator('[data-testid^="org-user-del-"]').click()
    await confirmDialog(page, true)
    expect((await delResp).status()).toBe(200)
    await expect(row).toHaveCount(0)

    // the permission matrix moved to /settings/permissions with the org page split (2026-11-21):
    // the switch appears after a tab change; toggle once then restore (tabs use role=tab)
    await page.goto('/settings/permissions')
    await page.getByRole('tab', { name: '角色 × 动作矩阵' }).click()
    const toggle = page.locator('input.toggle').first()
    await expect(toggle).toBeVisible()
    const before = await toggle.isChecked()
    const putResp = page.waitForResponse((r) => r.url().includes('/api/matrix') && r.request().method() === 'PUT')
    await toggle.click()
    expect((await putResp).status()).toBe(200)
    // restore
    const restoreResp = page.waitForResponse((r) => r.url().includes('/api/matrix') && r.request().method() === 'PUT')
    await page.locator('input.toggle').first().click()
    expect((await restoreResp).status()).toBe(200)
    await expect(page.locator('input.toggle').first()).toBeChecked({ checked: before })
    await expectNoErrors(errors)
  })

  test('无 org:write 权限角色看不到禁止提示但操作被拒（产品角色删用户返回 403）', async ({ page }) => {
    const errors = watchConsole(page)
    await login(page, PM)
    await page.goto('/org')
    // the page itself is readable
    await expect(page.getByRole('button', { name: '邀请人员' })).toBeVisible()
    // call the API directly to verify RBAC (the product role can click the button in the UI, but the backend must reject)
    const token = await page.evaluate(() => localStorage.getItem('sentia_token'))
    const resp = await page.request.delete('http://localhost:8321/api/users/2', {
      headers: { Authorization: `Bearer ${token}` },
    })
    expect(resp.status()).toBe(403)
    await expectNoErrors(errors)
  })
})

test.describe('交互：设置（管理员）', () => {
  test('探测开关保存、测试连接按钮未配端点时禁用', async ({ page }) => {
    const errors = watchConsole(page)
    await login(page, ADMIN)
    // settings page split into sections (/settings -> general); LLM config is in the LLM settings section
    await page.goto('/settings/integrations')
    await expect(page.getByRole('heading', { name: '大模型设置' })).toBeVisible()
    await expect(page.getByText('CI 发布 Webhook')).toBeVisible()

    // the test-connection button is disabled when the endpoint is empty
    const testBtn = page.getByRole('button', { name: '测试连接' })
    await expect(testBtn).toBeDisabled()

    // the environment probe switch is in the environment probe section: save the probe switch (uncheck uv = disable uv probe, then save)
    await page.goto('/settings/probes')
    const uvLabel = page.locator('label', { hasText: 'uv' })
    await uvLabel.locator('input').check()
    const putResp = page.waitForResponse((r) => r.url().includes('/api/settings') && r.request().method() === 'PUT')
    await page.locator('.card', { hasText: '环境探测开关' }).getByRole('button', { name: '保存' }).click()
    expect((await putResp).status()).toBe(200)
    await expectToast(page, /探测开关已保存/)

    // restore: uncheck uv and save again
    await uvLabel.locator('input').uncheck()
    await page.locator('.card', { hasText: '环境探测开关' }).getByRole('button', { name: '保存' }).click()
    await expectToast(page, /探测开关已保存/)
    await expectNoErrors(errors)
  })
})

test.describe('交互：Chatbot（产品角色，LLM 降级容忍）', () => {
  test('新会话 → 发送问题 → 用户气泡出现，降级模式下给出检索片段或警告提示', async ({ page }) => {
    const errors = watchConsole(page)
    await login(page, PM)
    await page.goto('/chat')
    await page.getByRole('button', { name: '新会话' }).click()

    const question = '余额查询的 spec 是什么？'
    await page.getByPlaceholder(/问点什么/).fill(question)
    const respPromise = page.waitForResponse((r) => r.url().includes('/api/chat') && r.request().method() === 'POST')
    await page.getByRole('button', { name: '发送', exact: true }).click()
    const resp = await respPromise
    expect(resp.status()).toBe(200)
    await resp.finished()

    // user message bubble
    await expect(page.locator('.chat-end .chat-bubble', { hasText: question })).toBeVisible()
    // degradation tolerant: with no LLM configured it returns retrieved fragments (assistant bubble) and a warning; configured gives a normal reply
    const assistantBubble = page.locator('.chat-start .chat-bubble')
    const warningToast = page.locator('.toast .alert', { hasText: 'LLM 未配置' })
    await expect(assistantBubble.or(warningToast).first()).toBeVisible({ timeout: 30_000 })
    await expectNoErrors(errors)
  })
})

test.describe('交互：仪表盘（产品角色）', () => {
  test('统计卡片渲染且数据加载', async ({ page }) => {
    const errors = watchConsole(page)
    await login(page, PM)
    await page.goto('/')
    await expect(page.getByText('业务需求总数')).toBeVisible()
    await expect(page.getByText('gate 一次通过率')).toBeVisible()
    await expect(page.getByText('chatbot 周活跃会话')).toBeVisible()
    // the business requirement total stat card has a value (demo data >=1; stat card batch: .stat > .stat-value)
    await expect(page.locator('.stat', { hasText: '业务需求总数' }).locator('.stat-value')).not.toHaveText('0')
    await expectNoErrors(errors)
  })
})
