// AI perception dispatch (Task 10): Repos row action "AI perception design" -> POST /perceive 202 ->
// 2s poll of /perception/latest -> terminal presentation.
// deterministic choice: the e2e webServer chain (demo seed + serve) does not set SENTIA_LLM_BASE,
// demo seed does not write llm.base (internal/demo has no llm-related seed), so the in-process consumer
// deterministic fail-fast; Result always contains "LLM not configured", so assert the failure path (inline
// Result copy + error toast + latest.status=failed). The done->draft jump needs a real LLM
// or an OpenAI-compatible stub with function calling, nondeterministic, excluded from e2e (Go side
// agent_test covers done semantics with scriptedModel).
// RBAC: PM is the Jiade project owner (project overlay allows entity:write, 202 is not a negative case);
// use QA (testing group, project member, no global or overlay entity:write) to assert 403;
// QA cannot enter either the service or the code repo pages (material domain material:write), so the UI entry is unreachable.
// known pitfall: page.request does not share the localStorage Bearer token, so authHeaders must be attached manually.
import { test, expect } from '@playwright/test'
import { login, DEV, authHeaders, unwrap, wrapped } from './helpers'

// demo seed: test engineer (testing group, Jiade project member)
const QA = { email: 'qa@jiade.demo', password: 'demo123' }

test.describe('AI 感知设计（Repos 行操作）', () => {
  test('DEV 派遣 → 轮询到 failed：行内 Result 文案 + toast + latest=failed', async ({ page }) => {
    await login(page, DEV)
    const headers = await authHeaders(page)
    const repos = await page.request.get('/api/repos', { headers }).then(unwrap)
    const repo = repos.find((r: any) => r.name === 'core-banking')
    expect(repo).toBeTruthy()

    await page.goto('/materials/repos')
    const row = page.locator('table tbody tr', { hasText: 'core-banking' }).first()
    await expect(row).toBeVisible()

    // More v -> AI perception design (one-shot dispatch of the full enum/database/redis_key set)
    await row.getByRole('button', { name: '更多操作' }).click()
    await row.getByRole('button', { name: 'AI 感知设计' }).click()

    // terminal state: e2e has no LLM; the consumer claims in ~1s and fails, so the first 2s poll must see the failure
    // (inline Result copy + error toast; toast assertion scoped to .toast-item; inline
    // the failure copy also uses role=alert, otherwise strict mode matches two)
    await expect(row.getByText('LLM not configured')).toBeVisible()
    await expect(page.locator('.toast-item').filter({ hasText: '感知失败' })).toBeVisible()

    // backend truth: latest.status=failed, result is an explicit error message
    const latest = await page.request
      .get(`/api/repos/${repo.id}/perception/latest`, { headers })
      .then(unwrap)
    expect(latest.status).toBe('failed')
    expect(latest.result).toContain('LLM not configured')
  })

  test('QA（无 entity:write）：POST /perceive 403（UI 入口被设置分区门禁挡住）', async ({ page }) => {
    // get the repo id as DEV (QA may not have read access to /repos list; do not depend on it)
    await login(page, DEV)
    const devHeaders = await authHeaders(page)
    const repos = await page.request.get('/api/repos', { headers: devHeaders }).then(unwrap)
    const repo = repos.find((r: any) => r.name === 'core-banking')
    expect(repo).toBeTruthy()

    await login(page, QA)
    const qaHeaders = await authHeaders(page)
    const resp = await page.request.post(`/api/repos/${repo.id}/perceive`, {
      headers: qaHeaders,
      data: { kinds: ['enum'] },
    })
    expect(resp.status()).toBe(403)
  })

  // unmount race regression (review Important): leave /materials/repos inside the SPA while a polling GET is in flight
  // (component unmounted, JS context alive); after the response returns, no timer may be re-armed to revive the polling chain.
  // deterministic technique: page.route holds the first GET -> click a sidebar link (SPA route, not page.goto
  // (a full page navigation would kill the JS context and hide the bug) -> release the response (status=running) ->
  // unfixed code sends another GET after 2s (PERCEIVE_POLL_MS); assert there is no follow-up request.
  test('卸载竞态：在途轮询 GET 响应返回后不复活轮询链', async ({ page }) => {
    await login(page, DEV)
    await page.goto('/materials/repos')
    const row = page.locator('table tbody tr', { hasText: 'core-banking' }).first()
    await expect(row).toBeVisible()

    let hold = false // 扣留模式开关（挂载期恢复路径的 GET 直接放行，不扣）
    let navDone = false
    let held = 0
    let afterNav = 0
    let release: (() => void) | undefined
    await page.route('**/api/repos/*/perception/latest', async (route) => {
      if (!hold) {
        await route.fulfill({ json: wrapped({ status: 'failed', result: 'stub' }) })
        return
      }
      held++
      if (navDone) afterNav++
      await new Promise<void>((resolve) => (release = resolve))
      release = undefined
      try {
        await route.fulfill({ json: wrapped({ status: 'running', kinds: 'enum' }) })
      } catch { /* 卸载竞态下请求可能已被中止，忽略 */ }
    })

    hold = true
    await row.getByRole('button', { name: '更多操作' }).click()
    await row.getByRole('button', { name: 'AI 感知设计' }).click()
    await expect
      .poll(() => held, { timeout: 10_000 })
      .toBe(1) // 首轮轮询 GET 已发出且被扣住在途

    // Unmount the component inside the SPA (sidebar -> version planning; dashboard menu retired so the nav has no a[href="/"]), then release the in-flight response
    await page.locator('aside nav a[href="/sprints"]').click()
    await expect(page).toHaveURL(/\/sprints$/)
    navDone = true
    release!()

    // not fixed: running -> schedulePerceivePoll -> a new GET after 2s (afterNav=1)
    await page.waitForTimeout(2500)
    expect(afterNav).toBe(0)
  })
})
