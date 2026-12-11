// SCV P1a Task 6 (e2e regression): scan experience contract; the no-engine degradation path, progress endpoint idle semantics,
// force-rebuild confirm flow, neutral presentation of incremental skip, gated SCV partial-success presentation (E2E_SCV=1, route mock).
//
// environment facts (task-6 brief + source check):
// - the e2e webServer (playwright.config.ts) builds from source with an isolated data dir; the environment has neither the scv binary nor
//   <scvHome>/perception/perceive.py; runScvStructure always returns {"available":false}, so every scan round
//    is a "native success + scv degradation" partial-success shape (server.go runScvStructure / scvrun.Available).
// - page.request does not share the browser localStorage Bearer token, so authHeaders must be attached manually (known project pitfall).
// - demo seeded repos (internal/demo initGit) are real git repos with one commit each; but to make the degraded/skip paths immune to
//   reuseExistingServer (a leftover 8399 instance on the host carries historical scan state); both paths use freshly registered POST /repos
//    local directory repo fixtures: registration triggers one background auto-perception; wait on the progress endpoint until terminal before starting this case
//    its own scan, so the two rounds do not overlap; DELETE /repos cleanup at case end avoids polluting later cases / later runs.
//   - the degraded path uses a non-git directory (head always empty -> repoSenseSkip never true, every incremental round really runs the native chain);
//   - the skip path copies the demo loan stub repo (ships .git and one commit, no git binary dependency); auto-perception
//      LastHead has been written back, so the following incremental round hits repoSenseSkip.
import { test, expect, type Page, type Locator } from '@playwright/test'
import fs from 'node:fs'
import path from 'node:path'
import { login, ADMIN, authHeaders, expectToast, unwrap, wrapped } from './helpers'

// fixture root directory: deliberately short (same order of magnitude as the demo .e2e-data/... path). An earlier os.tmpdir()
// /var/folders/... long path; the Repos row "address / path" column truncation layout gets blown out and the URL span covers
// click point of the "Perception index" button at row end (measured in e2e); short paths behave like existing demo rows.
const FIXTURE_ROOT = '/tmp/sentia-scv-e2e'

// register a local path repo (ADMIN holds material:write + entity:write), and wait for the background
// auto-perception reaches terminal (done/skipped; failed polls until timeout; a broken fixture should fail loudly).
// on polling failure, reclaim registration leftovers first, then rethrow unchanged (cleanup must not hide the original failure).
async function registerRepo(page: Page, headers: Record<string, string>, name: string, url: string) {
  const resp = await page.request.post('/api/repos', { headers, data: { name, url, description: 'SCV P1a e2e fixture' } })
  expect(resp.status()).toBe(200)
  const repo = await unwrap(resp)
  try {
    await expect
      .poll(async () => {
        const p = await page.request.get(`/api/repos/${repo.id}/scan/progress`, { headers }).then(unwrap)
        return p.state
      }, { timeout: 30_000, message: '注册后的 auto-perception 应到达 terminal（done/skipped）' })
      .toMatch(/done|skipped/)
  } catch (e) {
    const del = await page.request.delete(`/api/repos/${repo.id}`, { headers })
    if (!del.ok()) console.warn(`repo-scan 清理降级：DELETE /repos/${repo.id} -> ${del.status()}`)
    throw e
  }
  return repo
}

// fixture cleanup (onboarding.spec cleanupNonAdmins precedent): run in finally, so a mid-assertion failure does not leak
// registration leftovers / temp dirs leaking to later cases or later runs on the shared server. DELETE status is checked only when the case body passed
// (2xx; cleanup failure must not hide the original failure), failure path only console.warn.
async function cleanupFixture(page: Page, headers: Record<string, string>, repoId: number, dir: string, passed: boolean) {
  fs.rmSync(dir, { recursive: true, force: true })
  const del = await page.request.delete(`/api/repos/${repoId}`, { headers })
  if (passed) {
    expect(del.ok(), `fixture 清理 DELETE /repos/${repoId} 应为 2xx，实际 ${del.status()}`).toBeTruthy()
  } else if (!del.ok()) {
    console.warn(`repo-scan 清理降级：DELETE /repos/${repoId} -> ${del.status()}（不掩盖上方原始失败）`)
  }
}

// UI click "Perception index" starts one scan and returns that POST response body (the response is the only source of truth for the terminal state, spec section 4)
async function scanViaUi(page: Page, repoId: number, row: Locator) {
  const respP = page.waitForResponse(
    (r) => r.request().method() === 'POST' && new URL(r.url()).pathname === `/api/repos/${repoId}/scan`,
  )
  await row.getByRole('button', { name: '感知索引' }).click()
  const resp = await respP
  expect(resp.status()).toBe(200)
  return unwrap(resp)
}

test.describe('SCV P1a 扫描体验（无引擎环境）', () => {
  test('默认降级路径：扫描成功 → scv.available:false + 行内 muted 引擎未安装行 + 无 error toast', async ({ page }) => {
    await login(page, ADMIN)
    // non-git directory repo: head is always empty, so the incremental round also runs the full native chain -> done terminal + scv degradation segment
    const dir = `${FIXTURE_ROOT}/degrade-${Date.now()}`
    fs.mkdirSync(dir, { recursive: true })
    fs.writeFileSync(path.join(dir, 'README.md'), '# scv e2e degrade fixture\n')
    fs.writeFileSync(path.join(dir, 'a.go'), 'package fixture\n')
    const headers = await authHeaders(page)
    const repo = await registerRepo(page, headers, `scv-e2e-degrade-${Date.now()}`, dir)

    await page.goto('/settings/repos')
    const row = page.locator('table tbody tr', { hasText: repo.name }).first()
    await expect(row).toBeVisible()

    let passed = false
    try {
      const body = await scanViaUi(page, repo.id, row)
      // The success toast lives only a few seconds (role=status): capture it before inline DOM assertions (same order as the gated case)
      await expectToast(page, /已感知 \d+ 个文件/)
      // partial-success contract (spec 1.1): the native chain succeeds + the scv segment is exactly {available:false}
      expect(body.skipped).toBe(false)
      expect(body.scv).toEqual({ available: false })

      // Inline done presentation: completion summary + muted "structure graph not generated (SCV engine not installed)" line; no error section, no retry matrix
      const status = row.locator(`[data-testid="repo-scan-status-${repo.id}"]`)
      await expect(status).toHaveAttribute('data-state', 'done')
      await expect(row.getByText('结构图未生成（SCV 引擎未安装）；文件索引与代码档案已照常生成')).toBeVisible()
      await expect(row.locator(`[data-testid="repo-scan-error-${repo.id}"]`)).toHaveCount(0)
      // The degraded round produces no structure graph, so the D-2 badge does not appear (only fresh/stale render; the badge accessible name reuses graph.state* copy, D3 removed testids)
      await expect(row.locator('[aria-label="结构图已生成并与最新感知同步"]')).toHaveCount(0)
      await expect(row.locator('[aria-label="结构图落后于最新感知，重新执行感知索引可更新"]')).toHaveCount(0)
      // The page has no [role=alert] (no error toast; degradation is not failure)
      await expect(page.locator('[role="alert"]')).toHaveCount(0)
      passed = true
    } finally {
      await cleanupFixture(page, headers, repo.id, dir, passed)
    }
  })

  test('progress endpoint: a real repo with no scan returns 200 with state idle', async ({ browser }) => {
    // The shared e2e server's periodic sense loop eventually scans every
    // repo, so idle cannot be observed there. The KB e2e instance is a
    // separate server with its own data dir and demo repos; none of those
    // repos has a scan in this process.
    const context = await browser.newContext({ baseURL: 'http://127.0.0.1:8402' })
    try {
      const idlePage = await context.newPage()
      await login(idlePage, ADMIN)
      const headers = await authHeaders(idlePage)
      const repos = await idlePage.request.get('/api/repos', { headers }).then(unwrap)
      expect((repos as any[]).length, 'the isolated server has real demo repos').toBeGreaterThan(0)
      for (const repo of (repos as any[]).slice(0, 3)) {
        const resp = await idlePage.request.get(`/api/repos/${repo.id}/scan/progress`, { headers })
        expect(resp.status(), `progress for real repo ${repo.id}`).toBe(200)
        expect(await unwrap(resp), `real repo ${repo.id} has no scan in this process`).toEqual({
          repo_id: repo.id, state: 'idle',
        })
      }
    } finally {
      await context.close()
    }
  })

  test('强制重建：dropdown 危险项 → confirm 弹窗；取消不发请求，确认后请求体 {force:true}', async ({ page }) => {
    await login(page, ADMIN)
    await page.goto('/settings/repos')
    const headers = await authHeaders(page)
    const repos = await page.request.get('/api/repos', { headers }).then(unwrap)
    const repo = repos.find((r: any) => r.name === 'risk')
    expect(repo).toBeTruthy()
    const row = page.locator('table tbody tr', { hasText: 'risk' }).first()
    await expect(row).toBeVisible()

    // intercept that row scan POST (glob without trailing wildcard, so /scan/progress GET does not match), pass the real request and record its body
    const bodies: unknown[] = []
    await page.route(`**/api/repos/${repo.id}/scan`, async (route) => {
      bodies.push(route.request().postDataJSON())
      await route.continue()
    })

    const openForceDialog = async () => {
      await row.getByRole('button', { name: '更多操作' }).click()
      // D3 removed testids: the menu item accessible name carries row context (scv.forceActionAria), distinct from the inline retry-force label
      await row.getByRole('button', { name: `强制重建 ${repo.name}` }).click()
      const dialog = page.locator('dialog.modal[open]')
      await expect(dialog).toBeVisible()
      // Danger confirmation: the copy names the bypass of incremental skip + the confirm key uses the danger tone (kb.regenConfirm precedent)
      await expect(dialog).toContainText('忽略增量跳过')
      await expect(dialog.getByRole('button', { name: '强制重建' })).toHaveClass(/btn-error/)
      return dialog
    }

    // cancel path: dialog closes and no scan request is sent
    const dialog = await openForceDialog()
    await dialog.getByRole('button', { name: '取消' }).click()
    await expect(page.locator('dialog.modal[open]')).toHaveCount(0)
    expect(bodies).toEqual([])

    // confirm path: POST /repos/:id/scan body carries force:true (incremental skip bypassed), scan actually completes
    const dialog2 = await openForceDialog()
    await dialog2.getByRole('button', { name: '强制重建' }).click()
    await expect.poll(() => bodies.length, { message: '确认后应发出 force 扫描请求' }).toBe(1)
    expect(bodies[0]).toEqual({ force: true })
    await expect(row.locator(`[data-testid="repo-scan-status-${repo.id}"]`)).toHaveAttribute('data-state', 'done')
  })

  test('增量跳过：HEAD 无变化的增量轮 → skipped 中性呈现（绝无 [role=alert]）', async ({ page }) => {
    await login(page, ADMIN)
    // copy the demo loan stub repo (a real git repo + one commit, so no dependency on the git binary);
    // the auto-perception after registration wrote LastHead back to that HEAD, so the following incremental round hits repoSenseSkip
    const src = path.resolve('.e2e-data/demo-repos/loan')
    const dir = `${FIXTURE_ROOT}/skip-${Date.now()}`
    fs.cpSync(src, dir, { recursive: true })
    const headers = await authHeaders(page)
    const repo = await registerRepo(page, headers, `scv-e2e-skip-${Date.now()}`, dir)

    await page.goto('/settings/repos')
    const row = page.locator('table tbody tr', { hasText: repo.name }).first()
    await expect(row).toBeVisible()

    let passed = false
    try {
      const body = await scanViaUi(page, repo.id, row)
      // The neutral info toast lives only a few seconds (role=status): capture it before inline DOM assertions (same order as the gated case)
      await expectToast(page, '内容无变更，本次感知已跳过')
      // Outer skip (A2-2): HEAD unchanged + existing index -> the native chain is skipped; the scv segment still runs (no engine -> available:false)
      expect(body.skipped).toBe(true)
      expect(body.scv).toEqual({ available: false })

      // skipped is a neutral presentation in the success family: ghost badge + explanation + force-rebuild escape link, no alert styling
      const status = row.locator(`[data-testid="repo-scan-status-${repo.id}"]`)
      await expect(status).toHaveAttribute('data-state', 'skipped')
      await expect(row.getByText('内容无变更，文件索引与结构图均为最新')).toBeVisible()
      await expect(row.locator(`[data-testid="repo-scan-retry-force-${repo.id}"]`)).toBeVisible()
      // Neither the row nor the page has [role=alert]
      await expect(status.locator('[role="alert"]')).toHaveCount(0)
      await expect(page.locator('[role="alert"]')).toHaveCount(0)
      passed = true
    } finally {
      await cleanupFixture(page, headers, repo.id, dir, passed)
    }
  })

  // gated case (brief item 5): runs only with E2E_SCV=1. Injecting a real engine into the webServer env is not feasible (playwright
  // webServer env injection is limited), so use route interception to fulfill POST /repos/:id/scan with a
  // scv.error.code=SCV_ENV_INCOMPLETE partial-success body; this pins the UI presentation contract
  // (ScanStatusInline retry matrix / env entry / partialNote), not the engine itself. The route matches only
  // the scan endpoint of a single repo, and Playwright routes die with the page, so they do not leak into other cases.
  test('SCV_ENV_INCOMPLETE partial-success：成功 toast 家族 + data-code + env 入口 + 无重试', async ({ page }) => {
    test.skip(!process.env.E2E_SCV, '门控：设 E2E_SCV=1 运行（路由 mock 的 SCV-present 呈现契约）')
    await login(page, ADMIN)
    await page.goto('/settings/repos')
    const headers = await authHeaders(page)
    const repos = await page.request.get('/api/repos', { headers }).then(unwrap)
    const repo = repos.find((r: any) => r.name === 'loan')
    expect(repo).toBeTruthy()
    const row = page.locator('table tbody tr', { hasText: 'loan' }).first()
    await expect(row).toBeVisible()

    const mockBody = {
      files: 12,
      head: 'e2escvmockhead0000000000000000',
      incremental: false,
      skipped: false,
      scv: {
        available: true,
        state: 'failed',
        graph: false,
        error: { code: 'SCV_ENV_INCOMPLETE', message: '缺少 uv/python3（e2e 路由桩）' },
      },
    }
    await page.route(`**/api/repos/${repo.id}/scan`, (route) => route.fulfill({ json: wrapped(mockBody) }))

    await row.getByRole('button', { name: '感知索引' }).click()
    // partial success belongs to the success family: a success toast is still sent (role=status), done is terminal
    await expectToast(page, /已感知 12 个文件/)
    const status = row.locator(`[data-testid="repo-scan-status-${repo.id}"]`)
    await expect(status).toHaveAttribute('data-state', 'done')
    await expect(row.getByText('已完成：12 个文件，HEAD e2escvmo')).toBeVisible()
    // failure-section contract: data-code + code copy + partialNote + env jump entry; for SCV_ENV_INCOMPLETE the
    // the retry matrix is "no retry" (retry cannot succeed before the environment is fixed)
    const err = row.locator(`[data-testid="repo-scan-error-${repo.id}"]`)
    await expect(err).toHaveAttribute('data-code', 'SCV_ENV_INCOMPLETE')
    await expect(err).toContainText('SCV 运行环境不完整')
    await expect(err).toContainText('文件索引与感知 KB 已更新，仅结构图未生成')
    await expect(row.locator(`[data-testid="repo-scan-retry-env-${repo.id}"]`)).toBeVisible()
    await expect(row.locator(`[data-testid="repo-scan-retry-${repo.id}"]`)).toHaveCount(0)
    await expect(row.locator(`[data-testid="repo-scan-retry-force-${repo.id}"]`)).toHaveCount(0)
    // the only [role=alert] is the inline failure section itself; no error toast may be added
    await expect(page.locator('[role="alert"]')).toHaveCount(1)

    // second combination (final review): outer native skip x engine failure; SCV_ENV_INCOMPLETE for the periodic round
    // steady state. skipped:true must not swallow scv.error: the later-registered route matches first, then trigger one more scan on the same row,
    // assertions still land in the done/partial-success family (data-state=done + data-code + env entry + no retry),
    // rather than the neutral "all up to date" skip presentation.
    const skipErrBody = {
      files: 7,
      head: 'e2escvmockhead0000000000000000',
      incremental: true,
      skipped: true,
      scv: {
        available: true,
        state: 'failed',
        graph: false,
        error: { code: 'SCV_ENV_INCOMPLETE', message: '缺少 uv/python3（e2e 路由桩）' },
      },
    }
    await page.route(`**/api/repos/${repo.id}/scan`, (route) => route.fulfill({ json: wrapped(skipErrBody) }))
    await row.getByRole('button', { name: '感知索引' }).click()
    await expectToast(page, /已感知 7 个文件/) // partial success 仍是成功家族：成功 toast 照发
    await expect(status).toHaveAttribute('data-state', 'done') // 不是 skipped
    await expect(err).toHaveAttribute('data-code', 'SCV_ENV_INCOMPLETE')
    await expect(err).toContainText('SCV 运行环境不完整')
    await expect(err).toContainText('文件索引与感知 KB 已更新，仅结构图未生成')
    await expect(row.locator(`[data-testid="repo-scan-retry-env-${repo.id}"]`)).toBeVisible()
    await expect(row.locator(`[data-testid="repo-scan-retry-${repo.id}"]`)).toHaveCount(0)
    await expect(row.locator(`[data-testid="repo-scan-retry-force-${repo.id}"]`)).toHaveCount(0)
    await expect(page.locator('[role="alert"]')).toHaveCount(1)
  })
})
