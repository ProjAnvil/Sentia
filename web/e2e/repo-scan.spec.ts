// SCV P1a Task 6（e2e 回归）：扫描体验契约 —— 无引擎降级路径、progress 端点 idle 语义、
// 强制重建确认流、增量跳过中性呈现、门控的 SCV partial-success 呈现（E2E_SCV=1，路由 mock）。
//
// 环境事实（task-6 brief + 源码核对）：
// - e2e webServer（playwright.config.ts）从源码构建、独立数据目录，环境里既无 scv 二进制也无
//   <scvHome>/perception/perceive.py —— runScvStructure 恒返回 {"available":false}，即每个扫描轮
//   都是「native 成功 + scv 降级」的 partial-success 形状（server.go runScvStructure / scvrun.Available）。
// - page.request 不共享浏览器 localStorage 的 Bearer token，鉴权头必须 authHeaders 手工附加（项目既有坑）。
// - demo 预置仓库（internal/demo initGit）是各带一次提交的真实 git 仓库；但为了让降级/跳过两条路径对
//   reuseExistingServer（宿主机遗留 8399 实例携带历史扫描状态）免疫，这两条路径都用 POST /repos 现注册的
//   本地目录仓库造数：注册会触发一次后台 auto-perception，先用 progress 端点等它到 terminal 再发起本用例
//   自己的扫描，两轮互不重叠；用例末尾 DELETE /repos 清理，不污染后续用例/后续运行的仓库列表。
//   - 降级路径用非 git 目录（head 恒 ""→ repoSenseSkip 永假，每轮增量都真跑 native 链）；
//   - 跳过路径复制 demo 的 loan 桩仓库（自带 .git 与一次提交，无需依赖 git 二进制），auto-perception
//     已写回 LastHead，随后的增量轮 repoSenseSkip 命中 → skipped:true。
import { test, expect, type Page, type Locator } from '@playwright/test'
import fs from 'node:fs'
import path from 'node:path'
import { login, ADMIN, authHeaders, expectToast, unwrap, wrapped } from './helpers'

// fixture 根目录：刻意用短路径（demo 行的 .e2e-data/... 同量级）。曾用 os.tmpdir() 的
// /var/folders/... 长路径——Repos 行「地址 / 路径」列的截断布局会被撑穿，URL span 反而盖住
// 行尾「感知索引」按钮的点击点（e2e 实测），短路径与既有 demo 行表现一致。
const FIXTURE_ROOT = '/tmp/sentia-scv-e2e'

// 注册一个本地路径仓库（ADMIN 持 material:write + entity:write），并等注册触发的后台
// auto-perception 到 terminal（done/skipped；failed 会一直轮询到超时——fixture 坏了应当响亮失败）。
// 轮询失败时先回收注册残留再原样抛出（清理也不可掩盖原始失败）。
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

// fixture 清理（onboarding.spec cleanupNonAdmins 先例）：在 finally 里执行，断言中途失败也不把
// 注册残留 / 临时目录泄给共享 server 的后续用例或后续运行。DELETE 状态只在用例体已通过时校验
// （2xx；清理失败不得掩盖原始失败），失败路径仅 console.warn。
async function cleanupFixture(page: Page, headers: Record<string, string>, repoId: number, dir: string, passed: boolean) {
  fs.rmSync(dir, { recursive: true, force: true })
  const del = await page.request.delete(`/api/repos/${repoId}`, { headers })
  if (passed) {
    expect(del.ok(), `fixture 清理 DELETE /repos/${repoId} 应为 2xx，实际 ${del.status()}`).toBeTruthy()
  } else if (!del.ok()) {
    console.warn(`repo-scan 清理降级：DELETE /repos/${repoId} -> ${del.status()}（不掩盖上方原始失败）`)
  }
}

// UI 点「感知索引」发起一次扫描，返回该 POST 的响应体（响应是终态的唯一事实源，spec §4）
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
    // 非 git 目录仓库：head 恒 ""，增量轮也走完整 native 链 → done 终态 + scv 降级段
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
      // 成功 toast 只活数秒（role=status）：先于行内 DOM 细节断言抓取（与门控用例同序）
      await expectToast(page, /已感知 \d+ 个文件/)
      // partial-success 契约（spec 1.1）：native 链成功 + scv 段恰好是 {available:false}
      expect(body.skipped).toBe(false)
      expect(body.scv).toEqual({ available: false })

      // 行内 done 呈现：完成摘要 + muted「结构图未生成（SCV 引擎未安装）」行；无 error 段、无重试矩阵
      const status = row.locator(`[data-testid="repo-scan-status-${repo.id}"]`)
      await expect(status).toHaveAttribute('data-state', 'done')
      await expect(row.getByText('结构图未生成（SCV 引擎未安装）；文件索引与代码档案已照常生成')).toBeVisible()
      await expect(row.locator(`[data-testid="repo-scan-error-${repo.id}"]`)).toHaveCount(0)
      // 降级轮不产出结构图 → D-2 徽章（fresh/stale 才渲染）不出现（徽章可访问名复用 graph.state* 文案，D3 去-testid）
      await expect(row.locator('[aria-label="结构图已生成并与最新感知同步"]')).toHaveCount(0)
      await expect(row.locator('[aria-label="结构图落后于最新感知，重新执行感知索引可更新"]')).toHaveCount(0)
      // 页面无任何 [role=alert]（无 error toast，降级不是失败）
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

    // 拦截该行 scan POST（glob 无尾通配，/scan/progress GET 不会命中），放行真实请求并记录请求体
    const bodies: unknown[] = []
    await page.route(`**/api/repos/${repo.id}/scan`, async (route) => {
      bodies.push(route.request().postDataJSON())
      await route.continue()
    })

    const openForceDialog = async () => {
      await row.getByRole('button', { name: '更多操作' }).click()
      // D3 去-testid：菜单项可访问名带行上下文（scv.forceActionAria），与行内 retry-force（裸「强制重建」）区分
      await row.getByRole('button', { name: `强制重建 ${repo.name}` }).click()
      const dialog = page.locator('dialog.modal[open]')
      await expect(dialog).toBeVisible()
      // 危险确认：文案点名「忽略增量跳过」+ 确认键为 danger 色（kb.regenConfirm 先例）
      await expect(dialog).toContainText('忽略增量跳过')
      await expect(dialog.getByRole('button', { name: '强制重建' })).toHaveClass(/btn-error/)
      return dialog
    }

    // 取消路径：弹窗关闭且不发起任何 scan 请求
    const dialog = await openForceDialog()
    await dialog.getByRole('button', { name: '取消' }).click()
    await expect(page.locator('dialog.modal[open]')).toHaveCount(0)
    expect(bodies).toEqual([])

    // 确认路径：POST /repos/:id/scan 体携带 force:true（增量跳过被绕过），扫描真实完成
    const dialog2 = await openForceDialog()
    await dialog2.getByRole('button', { name: '强制重建' }).click()
    await expect.poll(() => bodies.length, { message: '确认后应发出 force 扫描请求' }).toBe(1)
    expect(bodies[0]).toEqual({ force: true })
    await expect(row.locator(`[data-testid="repo-scan-status-${repo.id}"]`)).toHaveAttribute('data-state', 'done')
  })

  test('增量跳过：HEAD 无变化的增量轮 → skipped 中性呈现（绝无 [role=alert]）', async ({ page }) => {
    await login(page, ADMIN)
    // 复制 demo 的 loan 桩仓库（真实 git 仓库 + 一次提交，免去对 git 二进制的依赖）；
    // 注册后的 auto-perception 已把 LastHead 写回为该 HEAD → 随后的增量轮 repoSenseSkip 命中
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
      // 中性 info toast 只活数秒（role=status）：先于行内 DOM 细节断言抓取（与门控用例同序）
      await expectToast(page, '内容无变更，本次感知已跳过')
      // 外层跳过（A2-2）：HEAD 未变 + 已有索引 → native 链跳过；scv 段照跑（无引擎 → available:false）
      expect(body.skipped).toBe(true)
      expect(body.scv).toEqual({ available: false })

      // skipped 属成功家族的中性呈现：ghost 徽章 + 说明 + 强制重建逃生口链接，不用 alert 样式
      const status = row.locator(`[data-testid="repo-scan-status-${repo.id}"]`)
      await expect(status).toHaveAttribute('data-state', 'skipped')
      await expect(row.getByText('内容无变更，文件索引与结构图均为最新')).toBeVisible()
      await expect(row.locator(`[data-testid="repo-scan-retry-force-${repo.id}"]`)).toBeVisible()
      // 行内与页面均无 [role=alert]
      await expect(status.locator('[role="alert"]')).toHaveCount(0)
      await expect(page.locator('[role="alert"]')).toHaveCount(0)
      passed = true
    } finally {
      await cleanupFixture(page, headers, repo.id, dir, passed)
    }
  })

  // 门控用例（brief 第 5 条）：E2E_SCV=1 才跑。webServer env 注入真实引擎不可行（playwright
  // webServer 的 env 传递受限），改为路由拦截把 POST /repos/:id/scan fulfill 成带
  // scv.error.code=SCV_ENV_INCOMPLETE 的 partial-success 体 —— 钉的是 UI 呈现契约
  // （ScanStatusInline 的 retry 矩阵 / env 入口 / partialNote），不是引擎本身。路由只匹配
  // 单个仓库的 scan 端点、且 Playwright 路由随页面销毁，不会泄入其他用例。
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
    // partial success 属成功家族：成功 toast 照发（role=status），done 终态
    await expectToast(page, /已感知 12 个文件/)
    const status = row.locator(`[data-testid="repo-scan-status-${repo.id}"]`)
    await expect(status).toHaveAttribute('data-state', 'done')
    await expect(row.getByText('已完成：12 个文件，HEAD e2escvmo')).toBeVisible()
    // 失败段契约：data-code + code 文案 + partialNote + env 跳转入口；SCV_ENV_INCOMPLETE 的
    // retry 矩阵为「无重试」（环境未修好前重试不可能成功）
    const err = row.locator(`[data-testid="repo-scan-error-${repo.id}"]`)
    await expect(err).toHaveAttribute('data-code', 'SCV_ENV_INCOMPLETE')
    await expect(err).toContainText('SCV 运行环境不完整')
    await expect(err).toContainText('文件索引与感知 KB 已更新，仅结构图未生成')
    await expect(row.locator(`[data-testid="repo-scan-retry-env-${repo.id}"]`)).toBeVisible()
    await expect(row.locator(`[data-testid="repo-scan-retry-${repo.id}"]`)).toHaveCount(0)
    await expect(row.locator(`[data-testid="repo-scan-retry-force-${repo.id}"]`)).toHaveCount(0)
    // 唯一的 [role=alert] 是行内失败段本身——不得再叠加 error toast
    await expect(page.locator('[role="alert"]')).toHaveCount(1)

    // 第二组合（final review）：外层 native skip × 引擎失败 —— 周期轮的 SCV_ENV_INCOMPLETE
    // 稳态。skipped:true 不得吞掉 scv.error：后注册的路由先匹配，同一行再触发一次扫描，
    // 断言仍落 done/partial-success 家族（data-state=done + data-code + env 入口 + 无重试），
    // 而不是中性的「均为最新」跳过呈现。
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
