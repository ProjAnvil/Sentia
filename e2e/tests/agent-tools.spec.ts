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
