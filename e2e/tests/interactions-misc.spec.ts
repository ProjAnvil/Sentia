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
      // 查看详情：右侧子页面（DetailPanel，?release=<key> 同步 URL，2026-11-20 可分享链接批次）
      await rows.first().getByRole('button', { name: '查看' }).click()
      await expect(page.getByText('发布单详情')).toBeVisible()
      await expect(page.getByText('回滚说明')).toBeVisible()
      await expect(page).toHaveURL(/release=/)
      await page.locator('[data-testid="detail-panel-close"]').click()
      // 重发 Webhook：先过 DOM 确认框（「确认重发」），再发请求；
      // 未配置 CI 地址时预期错误提示，已配置时为成功提示——两者都是有效反馈
      const respPromise = page.waitForResponse((r) => r.url().includes('/resend-webhook'))
      await rows.first().getByRole('button', { name: '重发 Webhook' }).click()
      await expect(page.locator('dialog[open]').last()).toContainText('重发部署通知')
      await page.locator('dialog[open]').last().getByRole('button', { name: '确认重发' }).click()
      const resp = await respPromise
      expect([200, 400, 500]).toContain(resp.status())
      await expectToast(page)
    } else {
      // 演示数据无发布单：表格头渲染即页面正常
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

    // 邀请人员（onboarding 批次：默认自动生成初始密码，无密码输入框；
    // 创建成功后弹窗内一次性展示凭据，点「确定」关闭）
    const email = `e2e-${Date.now()}@test.local`
    await page.getByRole('button', { name: '邀请人员' }).click()
    const dlg = page.locator('dialog[open] .modal-box')
    await fillLegend(page, '邮箱', email)
    await fillLegend(page, '姓名', 'E2E测试员')
    const respPromise = page.waitForResponse((r) => r.url().includes('/api/users') && r.request().method() === 'POST')
    await dlg.locator('[data-testid="org-invite-create"]').click()
    expect((await respPromise).status()).toBe(200)
    // 凭据一次性展示（邮箱 + 初始密码词组），确定关闭后成员列表出现行
    await expect(dlg.getByText('初始密码')).toBeVisible()
    await dlg.getByRole('button', { name: '确定', exact: true }).click()
    // 2026-11-21 组织页重做：成员列表为卡片行（无表格）
    const row = page.locator('[data-testid="org-members-pane"] div.group', { hasText: email }).first()
    await expect(row).toBeVisible()

    // 重置初始密码：行内 ⋮ 菜单（成员操作）→ 确认框「确定」→ POST /users/:id/password
    await row.getByRole('button', { name: /成员操作/ }).click()
    await row.locator('[data-testid^="org-user-resetpw-"]').click()
    await expect(page.locator('dialog[open]').last()).toContainText('重新发放初始密码')
    const pwdResp = page.waitForResponse((r) => r.url().includes('/password'))
    await confirmDialog(page, true)
    expect((await pwdResp).status()).toBe(200)
    await expectToast(page, /已重新发放初始密码/)

    // 删除用户（同一行内菜单）
    await row.getByRole('button', { name: /成员操作/ }).click()
    const delResp = page.waitForResponse((r) => r.url().includes(`/api/users/`) && r.request().method() === 'DELETE')
    await row.locator('[data-testid^="org-user-del-"]').click()
    await confirmDialog(page, true)
    expect((await delResp).status()).toBe(200)
    await expect(row).toHaveCount(0)

    // 权限矩阵随组织页拆分迁至 /settings/permissions（2026-11-21）：
    // 页签切换后开关出现，切换一次再还原（页签为 role=tab）
    await page.goto('/settings/permissions')
    await page.getByRole('tab', { name: '角色 × 动作矩阵' }).click()
    const toggle = page.locator('input.toggle').first()
    await expect(toggle).toBeVisible()
    const before = await toggle.isChecked()
    const putResp = page.waitForResponse((r) => r.url().includes('/api/matrix') && r.request().method() === 'PUT')
    await toggle.click()
    expect((await putResp).status()).toBe(200)
    // 还原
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
    // 页面本身可读
    await expect(page.getByRole('button', { name: '邀请人员' })).toBeVisible()
    // 直接调用 API 验证 RBAC（UI 层产品角色也能点按钮，但后端必须拒绝）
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
    // 设置页拆分为分区（/settings→general）；LLM 配置在 大模型设置 分区
    await page.goto('/settings/integrations')
    await expect(page.getByRole('heading', { name: '大模型设置' })).toBeVisible()
    await expect(page.getByText('CI 发布 Webhook')).toBeVisible()

    // 未填端点时测试连接按钮禁用
    const testBtn = page.getByRole('button', { name: '测试连接' })
    await expect(testBtn).toBeDisabled()

    // 环境探测开关在 环境探测 分区：保存探测开关（勾选 uv=关闭 uv 探测后保存）
    await page.goto('/settings/probes')
    const uvLabel = page.locator('label', { hasText: 'uv' })
    await uvLabel.locator('input').check()
    const putResp = page.waitForResponse((r) => r.url().includes('/api/settings') && r.request().method() === 'PUT')
    await page.locator('.card', { hasText: '环境探测开关' }).getByRole('button', { name: '保存' }).click()
    expect((await putResp).status()).toBe(200)
    await expectToast(page, /探测开关已保存/)

    // 还原：取消勾选 uv 再保存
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

    // 用户消息气泡
    await expect(page.locator('.chat-end .chat-bubble', { hasText: question })).toBeVisible()
    // 降级容忍：LLM 未配置时返回检索片段（assistant 气泡）并弹出警告；配置后则为正常回复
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
    // 业务需求总数统计卡有数值（演示数据 ≥1；stat 卡片批次：.stat > .stat-value）
    await expect(page.locator('.stat', { hasText: '业务需求总数' }).locator('.stat-value')).not.toHaveText('0')
    await expectNoErrors(errors)
  })
})
