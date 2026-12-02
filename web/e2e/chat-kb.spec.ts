// S4.7 — chat with a seeded OpenAI-compatible SSE stub. This run uses a separate
// Sentia instance whose llm.base/model/key are injected from the e2e boot data;
// the ordinary e2e instance (no LLM) stays on the degraded path in chat.spec.ts.
import { expect, test } from '@playwright/test'
import { authHeaders, login, PM, unwrap } from './helpers'

const KB_BASE = 'http://127.0.0.1:8402'

test.describe('chat with kbcli evidence stub', () => {
  test.use({ baseURL: KB_BASE })

  test('agent answer streams [1]/[2] after kbcli_search and sentia_grep tool calls', async ({ page }) => {
    await login(page, PM)

    // Pin a concrete project so kbcli_search is project-scoped (the tool refuses to guess).
    const h = await authHeaders(page)
    const projects = await page.request.get('/api/projects', { headers: h }).then(unwrap)
    const project = projects[0]
    if (!project?.key) throw new Error('e2e boot data has no project key')
    await page.evaluate(({ key, id }) => {
      localStorage.setItem('sentia_project', key)
      localStorage.setItem('sentia_projects_cache', JSON.stringify([{ id, key, name: key }]))
    }, { key: String(project.key), id: Number(project.id) })
    await page.reload()

    await page.goto('/chat')
    const box = page.locator('textarea[placeholder*="问点什么"]')
    await box.fill('retry policy evidence')
    await page.getByRole('button', { name: '发送', exact: true }).click()

    // The stub's final answer is scripted around the two seeded evidence numbers.
    const answer = page.locator('.chat-start .chat-bubble').last()
    await expect
      .poll(async () => answer.innerText(), { timeout: 30_000, message: 'stub answer should land' })
      .toContain('[1]')
    await expect(answer).toContainText('[2]')

    // Tool timeline keeps both calls on the existing SSE event names. It
    // collapses after the turn; expand the summary before asserting rows.
    await page.getByTestId('tool-timeline-summary').click()
    const timeline = page.getByTestId('tool-timeline')
    await expect(timeline).toContainText('kbcli_search')
    await expect(timeline).toContainText('sentia_grep')

    // The retrieval drawer shows the evidence carried by the citations event.
    const badge = page.locator('[data-testid^="chat-cite-badge-"]').last()
    await expect(badge).toBeVisible({ timeout: 15_000 })
    await badge.click()
    const drawer = page.getByTestId('chat-retrieval-drawer')
    await expect(drawer).toBeVisible()
    await expect(drawer.getByTestId('citation-item').first()).toBeVisible()
  })

  test('stub server answers only the OpenAI-compatible completions path', async ({ request }) => {
    const response = await request.post('http://127.0.0.1:8401/v1/chat/completions', {
      data: { model: 'stub-model', messages: [{ role: 'user', content: 'retry policy' }], stream: true },
    })
    expect(response.ok()).toBe(true)
    const body = await response.text()
    expect(body).toContain('kbcli_search')
    expect(body).toContain('data: [DONE]')
  })
})
