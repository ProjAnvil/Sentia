// design-auto-perception P0 (Task 16): batch AI-perception UX over the three design
// pages + the locked DataDir card. The batch endpoints (dispatch / poll / confirm-batch)
// are stubbed with page.route so the LLM is NEVER invoked (binding constraint: no real
// network beyond localhost stubs); everything else rides the real demo backend.
// Precedents: perception.spec.ts:82 page.route stub shape; page.request never shares the
// localStorage Bearer token, so every direct API call carries authHeaders (helpers.ts).
// Selectors are aria/role/text only (repo convention: no data-testid in e2e). Buttons with
// dynamic counts (Confirm all (n)) are matched by regex per the T15 note in the strip.
import { test, expect, type Page } from '@playwright/test'
import { login, DEV, ADMIN, authHeaders } from './helpers'

// Real repo rows from the demo seed (the toolbar dropdown lists these verbatim).
async function firstRepos(page: Page, n: number) {
  const repos = await page.request.get('/api/repos', { headers: await authHeaders(page) }).then((r) => r.json())
  expect(repos.length).toBeGreaterThanOrEqual(n)
  return repos.slice(0, n).map((r: any) => ({ id: r.id as number, name: r.name as string }))
}

// One GET /api/perception/batch/:id member (contract: useDesignPerceive.PerceptionBatchRepoDTO).
function batchRepo(repo: { id: number; name: string }, status: string, kind: string, drafts: number, draftIds: number[], error: string | null = null) {
  return {
    repo_id: repo.id,
    name: repo.name,
    status,
    task_id: 9000 + repo.id,
    drafts: { [kind]: drafts },
    draft_ids: { [kind]: draftIds },
    started_at: '2026-11-16T00:00:00Z',
    finished_at: status === 'queued' || status === 'running' ? undefined : '2026-11-16T00:01:00Z',
    error,
  }
}

function batchView(state: string, repos: any[]) {
  const byState: Record<string, number> = {}
  for (const r of repos) byState[r.status] = (byState[r.status] || 0) + 1
  return { state, total: repos.length, by_state: byState, repos }
}

test.describe('设计页批量 AI 探查（mock 批次端点）', () => {
  test('① 枚举页：单仓派遣 → running → done → 摘要 → 全部确认 → 确认行', async ({ page }) => {
    await login(page, DEV)
    const [repo] = await firstRepos(page, 1)

    // ---- Stub state machine (fulfilled client-side; the backend never sees these) ----
    const BATCH_ID = 4242
    const DRAFT_ID = 88001
    const stamp = Date.now()
    const draftRow = (status: string) => ({
      id: DRAFT_ID,
      repo_id: repo.id,
      project_id: 1,
      name: `感知枚举草稿-${stamp}`,
      code: `E2EPerceiveEnum${stamp}`,
      description: 'e2e stubbed batch draft',
      values_json: '{"ACTIVE": 1}',
      status,
      source: 'ai',
    })
    let doneServed = false // before the terminal view the list is empty; the batch "creates" the draft
    let confirmed = false
    let confirmBody: any = null

    await page.route('**/api/perception/batch/*', async (route) => {
      // Sequence: 1st poll running, then the terminal done carrying the enum draft id.
      const done = doneServed
      doneServed = true
      await route.fulfill({
        json: done
          ? batchView('done', [batchRepo(repo, 'done', 'enum', 1, [DRAFT_ID])])
          : batchView('running', [batchRepo(repo, 'running', 'enum', 0, [])]),
      })
    })
    await page.route('**/api/perceive-batch', async (route) => {
      await route.fulfill({ status: 202, json: { batch_id: BATCH_ID, accepted: [repo.id], skipped: [] } })
    })
    await page.route('**/api/designs/confirm-batch', async (route) => {
      confirmBody = route.request().postDataJSON()
      confirmed = true
      await route.fulfill({ json: { confirmed: 1, skipped: 0, forbidden: [] } })
    })
    await page.route('**/api/design/enum', async (route) => {
      if (route.request().method() !== 'GET') return route.fallback()
      await route.fulfill({ json: confirmed ? [draftRow('confirmed')] : doneServed ? [draftRow('draft')] : [] })
    })

    await page.goto('/design/enum')

    // Dispatch via the toolbar dropdown (daisyUI focus-within, same shape as the Repos
    // "more" menu): trigger, then the single-repo menu item.
    const menu = page.locator('main .dropdown-content')
    await page.getByRole('button', { name: /AI 探查/ }).click()
    await menu.getByRole('button', { name: repo.name, exact: true }).click()

    // Running strip announces (role=status), the repo badge rides along.
    const strip = page.getByRole('status', { name: 'AI 探查状态' })
    await expect(strip).toBeVisible()
    await expect(strip).toContainText('正在探查')
    await expect(strip).toContainText(repo.name)

    // Terminal summary: done + the clickable drafts badge (its accessible name is the
    // "查看草稿" aria-label override, so the count is matched on the rendered text).
    await expect(strip).toContainText('探查完成')
    await expect(strip.locator('button', { hasText: '新草稿 1' })).toBeVisible()

    // The settle-triggered list reload surfaces the draft row (still unconfirmed).
    const row = page.locator('table tbody tr', { hasText: `E2EPerceiveEnum${stamp}` })
    await expect(row).toBeVisible()
    await expect(row.locator('.badge', { hasText: '草稿' })).toBeVisible()

    // Confirm-all → default-tone confirmDialog enumerating per-repo counts.
    await strip.getByRole('button', { name: /全部确认 \(1\)/ }).click()
    const dlg = page.locator('dialog.modal[open]')
    await expect(dlg).toBeVisible()
    await expect(dlg.getByRole('heading', { name: '确认本次探查的全部草稿？' })).toBeVisible()
    await expect(dlg).toContainText('将确认本次探查产生的 1 条')
    await expect(dlg).toContainText(`${repo.name}×1`)
    const dlgConfirm = dlg.getByRole('button', { name: /全部确认 \(1\)/ })
    await expect(dlgConfirm).toHaveClass(/btn-primary/) // default tone, not the danger expression

    await dlgConfirm.click()
    await expect(dlg).toHaveCount(0)

    // The confirm POST carries the exact kind + draft ids from the terminal view
    // (polled: the POST fires just after the dialog promise resolves).
    await expect.poll(() => confirmBody).toEqual({ items: [{ kind: 'enum', ids: [DRAFT_ID] }] })

    // Success toast (skipped reported too) + the reloaded list shows the confirmed row.
    await expect(page.locator('.toast-item').filter({ hasText: '已确认 1 条，跳过 0 条' })).toBeVisible()
    await expect(row.locator('.badge', { hasText: '已确认' })).toBeVisible()
    await expect(row.getByRole('button', { name: '确认', exact: true })).toHaveCount(0)
  })

  test('② 库表页：partial_failed → 告警条 + 重试失败仓库（携带 repo_ids+batch_id）→ done', async ({ page }) => {
    await login(page, DEV)
    const [ok, bad] = await firstRepos(page, 2)

    const BATCH_ID = 5150
    const dispatchBodies: any[] = []
    let retrySeen = false
    let getViewCount = 0

    await page.route('**/api/perceive-batch', async (route) => {
      const body = route.request().postDataJSON()
      dispatchBodies.push(body)
      if (body.batch_id) retrySeen = true
      // The accepted repo mirrors the request: ok.id on the first dispatch, bad.id on the retry.
      await route.fulfill({ status: 202, json: { batch_id: BATCH_ID, accepted: [body.batch_id ? bad.id : ok.id], skipped: [] } })
    })
    await page.route('**/api/perception/batch/*', async (route) => {
      // Before the retry: 1st poll running, then partial_failed (one done, one failed).
      // After the retry POST: the append lands and the aggregate settles to done.
      getViewCount++
      const view = retrySeen
        ? batchView('done', [batchRepo(ok, 'done', 'database', 0, []), batchRepo(bad, 'done', 'database', 0, [])])
        : getViewCount === 1
          ? batchView('running', [batchRepo(ok, 'running', 'database', 0, []), batchRepo(bad, 'queued', 'database', 0, [])])
          : batchView('partial_failed', [batchRepo(ok, 'done', 'database', 0, []), batchRepo(bad, 'failed', 'database', 0, [], 'clone failed')])
      await route.fulfill({ json: view })
    })

    await page.goto('/design/db')

    const menu = page.locator('main .dropdown-content')
    await page.getByRole('button', { name: /AI 探查/ }).click()
    await menu.getByRole('button', { name: ok.name, exact: true }).click()

    // partial_failed terminal: warning-toned strip + failure copy + the failed repo badge.
    const warning = page.locator('main .alert-warning')
    await expect(warning).toBeVisible()
    await expect(warning).toContainText('1 个仓库探查失败')
    await expect(warning).toContainText('失败 1')
    await expect(warning).toContainText(bad.name)

    // Retry re-dispatches ONLY the failed repos, appended into the SAME batch (batch_id).
    await warning.getByRole('button', { name: '重试失败仓库' }).click()
    await expect.poll(() => dispatchBodies.length, { message: 'retry should POST /perceive-batch again' }).toBe(2)
    expect(dispatchBodies[1]).toEqual({ repo_ids: [bad.id], kinds: ['database'], batch_id: BATCH_ID })

    // The continued batch settles: success-toned summary, no drafts to confirm.
    const done = page.locator('main .alert-success')
    await expect(done).toBeVisible()
    await expect(done).toContainText('探查完成')
    await expect(done.getByRole('button', { name: /全部确认/ })).toHaveCount(0)
  })

  test('③ 缓存设计页：草稿行单条确认 → 已确认；另一草稿拒绝 → 行消失', async ({ page }) => {
    await login(page, DEV)
    const headers = await authHeaders(page)
    const [repo] = await firstRepos(page, 1)
    const stamp = Date.now()

    // Two real AI drafts via the API (manual creates default to confirmed, so be explicit).
    // Creation rides the canonical /api/design/cache (platform hardening §3).
    const make = (suffix: string) =>
      page.request.post('/api/design/cache', {
        headers,
        data: {
          repo_id: repo.id,
          key_pattern: `e2e:perceive:${stamp}:${suffix}`,
          ttl: '300s',
          value_struct: 'string',
          serialization: 'json',
          scenario: `e2e perceive draft ${suffix}`,
          status: 'draft',
          source: 'ai',
        },
      })
    const [a, b] = await Promise.all([make('a'), make('b')])
    expect(a.ok()).toBeTruthy()
    expect(b.ok()).toBeTruthy()

    await page.goto('/design/cache')
    const rowA = page.locator('table tbody tr', { hasText: `e2e:perceive:${stamp}:a` })
    const rowB = page.locator('table tbody tr', { hasText: `e2e:perceive:${stamp}:b` })
    await expect(rowA).toBeVisible()
    await expect(rowB).toBeVisible()
    await expect(rowA.locator('.badge', { hasText: '草稿' })).toBeVisible()

    // Single confirm: draft badge flips to confirmed, the draft actions disappear.
    await rowA.getByRole('button', { name: '确认', exact: true }).click()
    await expect(rowA.locator('.badge', { hasText: '已确认' })).toBeVisible()
    await expect(rowA.locator('.badge', { hasText: '草稿' })).toHaveCount(0)

    // Single reject: danger confirmDialog naming the key, then the row is gone.
    await rowB.getByRole('button', { name: '拒绝', exact: true }).click()
    const dlg = page.locator('dialog.modal[open]')
    await expect(dlg).toBeVisible()
    await expect(dlg.getByRole('heading', { name: '拒绝设计' })).toBeVisible()
    await expect(dlg).toContainText(`e2e:perceive:${stamp}:b`)
    await expect(dlg.getByRole('button', { name: '拒绝', exact: true })).toHaveClass(/btn-error/)
    await dlg.getByRole('button', { name: '拒绝', exact: true }).click()
    await expect(dlg).toHaveCount(0)
    await expect(rowB).toHaveCount(0)

    // Backend truth: A confirmed, B deleted.
    const after = await page.request.get('/api/design/cache', { headers }).then((r) => r.json())
    expect(after.find((k: any) => k.key_pattern === `e2e:perceive:${stamp}:a`)?.status).toBe('confirmed')
    expect(after.find((k: any) => k.key_pattern === `e2e:perceive:${stamp}:b`)).toBeUndefined()

    // Legacy dual-mount smoke (platform hardening §3, one-release window): the old
    // /api/redis-keys surface answers 200 on the real server with the same data.
    const legacy = await page.request.get('/api/redis-keys', { headers })
    expect(legacy.ok()).toBeTruthy()
    const legacyRows = await legacy.json()
    expect(legacyRows.find((k: any) => k.key_pattern === `e2e:perceive:${stamp}:a`)?.status).toBe('confirmed')
  })

  test('④ 设置·通用：DataDir 卡只读展示；locked 时无修改入口 + 说明文案', async ({ page }) => {
    await login(page, ADMIN)
    const PATH = '/srv/sentia-e2e-data'

    // The e2e server always boots with --data (locked=true in real responses), so both
    // halves ride a stubbed GET /api/settings: unlocked first, then the locked row.
    let locked = false
    await page.route('**/api/settings', async (route) => {
      if (route.request().method() !== 'GET') return route.fallback()
      await route.fulfill({
        json: [
          { key: 'storage.dataDir', name: 'Storage Data Directory', set: true, value: PATH },
          { key: 'storage.dataDirLocked', name: 'Storage Data Directory Locked', set: locked, value: String(locked) },
        ],
      })
    })

    await page.goto('/settings/general')

    // Unlocked: the current path renders read-only (<code>, never an input) + the modify entry.
    await expect(page.locator('main code', { hasText: PATH })).toBeVisible()
    const modify = page.locator('main').getByRole('button', { name: '修改', exact: true })
    await expect(modify).toBeVisible()

    // Locked (startup --data/SENTIA_DATA override): read-only state explains itself,
    // the modify entry is not rendered at all.
    locked = true
    await page.reload()
    await expect(page.locator('main code', { hasText: PATH })).toBeVisible()
    await expect(page.locator('main').getByRole('button', { name: '修改', exact: true })).toHaveCount(0)
    await expect(page.getByText('数据目录已由启动参数（--data 或环境变量 SENTIA_DATA）指定', { exact: false })).toBeVisible()
  })
})
