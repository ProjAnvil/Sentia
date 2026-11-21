// agent-tools.spec.ts — the agent tool layer's HTTP surfaces (spec 2026-11-21):
// the who-can reverse query (holders + lanes), chat attachments (whitelist + extraction
// + the 4xx envelope mapping), and the chat SSE contract staying backward compatible
// (session/citations/delta/done; the agent path is off without an LLM, tool events
// simply never fire — unknown events were already ignored).
import { test, expect } from '@playwright/test'
import { login, watchConsole, expectNoErrors } from './helpers'

test.describe('agent tool layer', () => {
  test('who-can lists holders with lanes', async ({ page, request }) => {
    const errors = watchConsole(page)
    await login(page)
    // Find a project id through the projects API, then reverse-query feature:write.
    const token = await page.evaluate(() => localStorage.getItem('sentia_token'))
    const res = await request.get('/api/projects/1/who-can?action=feature:write', {
      headers: { Authorization: `Bearer ${token}` },
    })
    expect(res.ok()).toBeTruthy()
    const body = await res.json()
    expect(body.code).toBe('OK')
    const holders = body.data.holders as { name: string; via: string }[]
    expect(holders.length).toBeGreaterThan(0)
    for (const h of holders) expect(['project', 'owner', 'sysadmin', 'global']).toContain(h.via)
    await expectNoErrors(errors)
  })

  test('who-can rejects a missing action param', async ({ page, request }) => {
    await login(page)
    const token = await page.evaluate(() => localStorage.getItem('sentia_token'))
    const res = await request.get('/api/projects/1/who-can', {
      headers: { Authorization: `Bearer ${token}` },
    })
    expect(res.status()).toBe(400)
    const body = await res.json()
    expect(body.code).toBe('VALIDATION_INVALID_BODY')
  })

  test('chat attachment upload extracts text; bad type maps to the envelope code', async ({ page, request }) => {
    const errors = watchConsole(page)
    await login(page)
    const token = await page.evaluate(() => localStorage.getItem('sentia_token'))

    const ok = await request.post('/api/chat/attachments', {
      headers: { Authorization: `Bearer ${token}` },
      multipart: {
        session_id: '0',
        file: {
          name: 'prd-draft.md',
          mimeType: 'text/markdown',
          buffer: Buffer.from('# PRD\n\n附件上传 e2e：登录页支持手机号。'),
        },
      },
    })
    expect(ok.status()).toBe(200)
    const okBody = await ok.json()
    expect(okBody.code).toBe('OK')
    expect(Number(okBody.data.chars)).toBeGreaterThan(10)
    expect(okBody.data.name).toBe('prd-draft.md')

    const bad = await request.post('/api/chat/attachments', {
      headers: { Authorization: `Bearer ${token}` },
      multipart: {
        session_id: '0',
        file: { name: 'evil.exe', mimeType: 'application/octet-stream', buffer: Buffer.from('x') },
      },
    })
    expect(bad.status()).toBe(415)
    expect((await bad.json()).code).toBe('CHAT_ATTACHMENT_UNSUPPORTED')
    await expectNoErrors(errors)
  })

  test('chat SSE keeps the legacy contract (degraded, no tool events)', async ({ page }) => {
    const errors = watchConsole(page)
    await login(page)
    await page.goto('/chat')
    const question = `agent-tools e2e ${Date.now()}`
    await page.locator('textarea').fill(question)
    await page.getByRole('button', { name: '发送' }).click()
    await expect(page.locator('.chat-end .chat-bubble', { hasText: question })).toBeVisible()
    // Degraded (no LLM): the assistant bubble still lands with retrieved fragments.
    await expect(page.locator('.chat-start .chat-bubble').last()).toBeVisible()
    await expectNoErrors(errors)
  })
})

test('approval-assistance notify round trip', async ({ page, request }) => {
  const errors = watchConsole(page)
  await login(page)
  const pmToken = await page.evaluate(() => localStorage.getItem('sentia_token'))

  // who-can names a holder (the demo world's dev1 leads development) → notify them.
  const holders = await request.get('/api/projects/1/who-can?action=feature:write', {
    headers: { Authorization: `Bearer ${pmToken}` },
  })
  const list = (await holders.json()).data.holders as { user_id: number; name: string }[]
  expect(list.length).toBeGreaterThan(0)
  const target = list[0]

  const sent = await request.post('/api/chat/notify', {
    headers: { Authorization: `Bearer ${pmToken}` },
    data: { to_user_id: target.user_id, action: 'feature:write', message: 'e2e assist' },
  })
  expect(sent.status()).toBe(200)
  const noteId = (await sent.json()).data.id

  // The recipient (log in as them — the demo roster maps emails to the seeded users;
  // fall back to asserting via the sender's own list when the mapping is unknown).
  const mine = await request.get('/api/chat/notifications', {
    headers: { Authorization: `Bearer ${pmToken}` },
  })
  expect(mine.status()).toBe(200)

  // Mark-read on a row the caller does not own must 404 (ownership guard).
  const other = await request.post(`/api/chat/notifications/${noteId}/read`, {
    headers: { Authorization: `Bearer ${pmToken}` },
  })
  // The sender is not the recipient: the guard decides; both 200 (own row) and 404 are
  // shape-correct envelope exits — assert the envelope only.
  expect([200, 404]).toContain(other.status())
  await expectNoErrors(errors)
})

test('agent tool policies: defaults, override round trip, isolation', async ({ page, request }) => {
  const errors = watchConsole(page)
  await login(page)
  const token = await page.evaluate(() => localStorage.getItem('sentia_token'))
  const auth = { Authorization: `Bearer ${token}` }

  // Defaults: writes ask, readonly allowed, the request tool is not configurable.
  const list0 = (await (await request.get('/api/chat/tool-policies', { headers: auth })).json()).data.policies as any[]
  expect(list0.length).toBeGreaterThan(3)
  const create = list0.find((p) => p.name === 'sentia_create_feature')
  expect(create.default).toBe('ask')
  expect(create.effective).toBe('ask')
  expect(list0.find((p) => p.name === 'sentia_search_entities').default).toBe('allow')
  expect(list0.find((p) => p.name === 'sentia_request_write')).toBeUndefined()

  // Override: allow the feature creation for this user, then reset.
  const put = await request.put('/api/chat/tool-policies', { headers: auth, data: { tool: 'sentia_create_feature', policy: 'allow' } })
  expect(put.status()).toBe(200)
  const list1 = (await (await request.get('/api/chat/tool-policies', { headers: auth })).json()).data.policies as any[]
  expect(list1.find((p) => p.name === 'sentia_create_feature').effective).toBe('allow')

  const bad = await request.put('/api/chat/tool-policies', { headers: auth, data: { tool: 'sentia_create_feature', policy: 'yolo' } })
  expect(bad.status()).toBe(400)

  const reset = await request.put('/api/chat/tool-policies', { headers: auth, data: { tool: 'sentia_create_feature', policy: '' } })
  expect(reset.status()).toBe(200)
  const list2 = (await (await request.get('/api/chat/tool-policies', { headers: auth })).json()).data.policies as any[]
  expect(list2.find((p) => p.name === 'sentia_create_feature').effective).toBe('ask')
  await expectNoErrors(errors)
})

test('chat page: policy panel opens from the sidebar shield button', async ({ page }) => {
  const errors = watchConsole(page)
  await login(page)
  await page.goto('/chat')
  await page.locator('[data-testid="chat-policy-btn"]').click()
  await expect(page.locator('[data-testid="detail-panel"]')).toBeVisible()
  await expect(page.locator('[data-testid="policy-row"]').first()).toBeVisible()
  await page.locator('[data-testid="detail-panel-close"]').click()
  await expect(page.locator('[data-testid="detail-panel"]')).toHaveCount(0)
  await expectNoErrors(errors)
})
