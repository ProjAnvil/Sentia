// Chat tool permissions moved from the chat-page shield to Settings → Chat
// Settings (admin-owned org baseline). This suite proves the admin path writes
// only on explicit save, restores the original baseline, and that non-admins
// cannot write or find a shield entry in chat.
import { expect, test } from '@playwright/test'
import { ADMIN, PM, authHeaders, login, unwrap } from './helpers'

const TOOL = 'sentia_create_feature'

test.describe('chat settings', () => {
  test('admin edits the org baseline with explicit save and restores it', async ({ page }) => {
    await login(page, ADMIN)
    const h = await authHeaders(page)
    const before = ((await page.request.get('/api/chat/tool-policies', { headers: h }).then(unwrap)) as any)
      .policies.find((p: any) => p.name === TOOL)
    expect(before, 'the manifest exposes the write tool').toBeTruthy()
    const originalOverride = before.override || ''
    const target = before.effective === 'allow' ? 'deny' : 'allow'

    const bodies: any[] = []
    page.on('request', (request) => {
      if (request.method() === 'PUT' && request.url().includes('/api/chat/tool-policies')) {
        bodies.push(JSON.parse(request.postData() || '{}'))
      }
    })

    try {
      await page.goto('/settings/chat')
      await expect(page.getByRole('navigation', { name: '设置分区' }).getByRole('link', { name: '聊天设置' })).toBeVisible()
      await expect(page.getByTestId('chat-settings-page')).toBeVisible()

      const row = page.locator(`[data-testid="chat-settings-row"][data-tool="${TOOL}"]`)
      await expect(row).toBeVisible()
      await row.getByTestId(`chat-settings-policy-${target}`).click()

      await expect(page.getByTestId('chat-settings-save')).toBeEnabled()
      expect(bodies, 'selection alone never writes').toHaveLength(0)

      await page.getByTestId('chat-settings-save').click()
      await expect.poll(() => bodies.length).toBe(1)
      expect(bodies[0], 'only the changed tool is sent').toEqual({ tool: TOOL, policy: target })
      await expect(page.getByTestId('chat-settings-save')).toBeDisabled()
      await expect(row.getByTestId(`chat-settings-policy-${target}`)).toHaveAttribute('aria-pressed', 'true')
    } finally {
      await page.request.put('/api/chat/tool-policies', {
        headers: h,
        data: { tool: TOOL, policy: originalOverride },
      })
    }
  })

  test('non-admin write is denied and chat has no policy shield', async ({ page }) => {
    await login(page, PM)
    const h = await authHeaders(page)
    const denied = await page.request.put('/api/chat/tool-policies', {
      headers: h,
      data: { tool: TOOL, policy: 'allow' },
    })
    expect(denied.status(), 'tool policy is admin-only').toBe(403)

    await page.goto('/chat')
    await expect(page.getByTestId('chat-shell')).toBeVisible()
    await expect(page.getByTestId('chat-policy-btn')).toHaveCount(0)
  })
})
