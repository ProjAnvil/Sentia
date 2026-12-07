// Repos page UI (registration form). repo-scan.spec only seeded data through
// page.request, so field validation and row creation were never asserted in the UI.
//
// Fixtures follow repo-scan.spec: a non-git local directory (HEAD is always empty,
// auto-perception runs the native chain and reaches a terminal state). Wait for the
// progress endpoint to reach terminal, then DELETE /repos to clean up the shared server.
//
// 2026-12-07: f20b13b replaced the per-row More menu with selection -> bulk bar.
// Edit/delete row buttons no longer exist; write permission is expressed by the
// bulk bar DeniedButton; a new row needs the server-pagination search box to be
// located because the new repo id is the highest and is not on page 1.
import { test, expect, type Page } from '@playwright/test'
import fs from 'node:fs'
import { login, ADMIN, DEV, PM, QA, QA2, authHeaders, unwrap } from './helpers'

const FIXTURE_ROOT = '/tmp/sentia-repos-crud-e2e'

// registerViaUi opens the registration dialog, fills it and saves, returning the
// created repo JSON. Inputs have no label binding; locate them by legend text ->
// the fieldset input (daisyUI rule: no style classes).
async function registerViaUi(page: Page, name: string, url: string) {
  await page.getByRole('button', { name: '接入代码库' }).click()
  const dlg = page.getByRole('dialog')
  await expect(dlg).toBeVisible()
  await dlg.locator('fieldset').filter({ hasText: '名称' }).locator('input').first().fill(name)
  await dlg.locator('input[placeholder="git 地址或本地目录路径"]').fill(url)
  const respP = page.waitForResponse(
    (r) => r.request().method() === 'POST' && new URL(r.url()).pathname === '/api/repos',
  )
  await dlg.getByRole('button', { name: '保存' }).click()
  const resp = await respP
  expect(resp.status(), '注册 POST /api/repos 应为 200').toBe(200)
  return unwrap(resp)
}

// Wait for the background auto-perception triggered by registration to reach a
// terminal state (done/skipped).
async function waitAutoPerception(page: Page, headers: Record<string, string>, repoId: number) {
  await expect
    .poll(async () => {
      const p = await page.request.get(`/api/repos/${repoId}/scan/progress`, { headers }).then(unwrap)
      return p.state
    }, { timeout: 30_000, message: '注册后的 auto-perception 应到达 terminal' })
    .toMatch(/done|skipped/)
}

test.describe('代码库注册（Repos 页本体）', () => {
  test('project roles can create by kb:add; write actions live in the selection bar', async ({ page }) => {
    const roles = [
      { user: PM, label: 'owner' },
      { user: DEV, label: 'maintainer' },
      { user: QA, label: 'lead' },
      { user: QA2, label: 'viewer' },
    ]
    for (const { user, label } of roles) {
      await login(page, user)
      await page.goto('/repos')
      const add = page.locator('.ml-auto').getByRole('button', { name: '接入代码库' })
      if (label === 'viewer') await expect(add, `${label} cannot create`).toHaveAttribute('aria-disabled', 'true')
      else await expect(add, `${label} can create`).not.toHaveAttribute('aria-disabled', 'true')

      // No per-row WRITE buttons. Read-only group badges are buttons that jump
      // to /apis, so assert by action name instead of counting every button.
      const row = page.getByRole('row', { name: /core-banking/ })
      await expect(row).toBeVisible()
      expect(await row.getByRole('button', { name: /编辑|删除|更多操作|文件|KB/ }).count()).toBe(0)

      // Selecting opens the bulk bar; material:write is still denied for these roles.
      await page.locator('thead input[type="checkbox"]').click()
      const bar = page.getByTestId('bulk-action-bar')
      await expect(bar).toBeVisible()
      await expect(bar.getByRole('button', { name: '感知索引' })).toHaveAttribute('aria-disabled', 'true')
      await expect(bar.getByRole('button', { name: '强制重建' })).toHaveAttribute('aria-disabled', 'true')
      await page.keyboard.press('Escape')
      await expect(bar).toHaveCount(0)

      if (label !== 'viewer') {
        await add.click()
        const dlg = page.getByRole('dialog')
        await dlg.getByRole('tab', { name: 'SCV' }).click()
        await expect(dlg.getByRole('button', { name: '接入' }).first(), `${label} can add an SCV repo`).not.toHaveAttribute('aria-disabled', 'true')
      }
    }
  })

  test('空提交：名称/地址字段级错误出现且不发请求', async ({ page }) => {
    await login(page, ADMIN)
    await page.goto('/repos')
    await page.getByRole('button', { name: '接入代码库' }).click()
    const dlg = page.getByRole('dialog')
    await expect(dlg).toBeVisible()

    let posted = false
    page.on('request', (r) => {
      if (r.method() === 'POST' && new URL(r.url()).pathname === '/api/repos') posted = true
    })
    await dlg.getByRole('button', { name: '保存' }).click()

    await expect(dlg.getByRole('alert').filter({ hasText: '请输入名称' })).toBeVisible()
    await expect(dlg.getByRole('alert').filter({ hasText: '请输入地址或本地路径' })).toBeVisible()
    expect(posted, '校验失败不得发出 POST /api/repos').toBe(false)
  })

  test('填写名称+本地路径保存：搜索后行出现并可见地址', async ({ page }) => {
    await login(page, ADMIN)
    await page.goto('/repos')
    const headers = await authHeaders(page)

    const dir = `${FIXTURE_ROOT}-${Date.now()}`
    fs.mkdirSync(dir, { recursive: true })
    fs.writeFileSync(`${dir}/main.go`, 'package main\n')
    const name = `repos-crud-e2e-${Date.now() % 100000}`

    let repoId = 0
    let passed = false
    try {
      const repo = await registerViaUi(page, name, dir)
      repoId = repo.id
      // Server pagination: the new row is not on page 1. Search by name (q) to land on it.
      await page.getByRole('searchbox', { name: '搜索代码库' }).fill(name)
      // The name cell accessible name comes from the detail link aria-label,
      // not from raw text. Assert on the row and its visible path instead.
      const row = page.getByRole('row', { name: new RegExp(name) })
      await expect(row).toBeVisible()
      await expect(row).toContainText(dir)
      await waitAutoPerception(page, headers, repo.id)
      passed = true
    } finally {
      if (repoId) {
        const del = await page.request.delete(`/api/repos/${repoId}`, { headers })
        if (passed && !del.ok()) throw new Error(`清理 DELETE /repos/${repoId} -> ${del.status()}`)
      }
      fs.rmSync(dir, { recursive: true, force: true })
    }
  })

  // Replaces the retired "More menu KB busy state" test: that menu no longer
  // exists. The new interaction contract is selection -> bulk bar -> clear.
  test('批量选择：行内无按钮，选中出现批量栏，Esc 清选后可再次全选', async ({ page }) => {
    await login(page, ADMIN)
    await page.goto('/repos')
    const row = page.getByRole('row', { name: /core-banking/ })
    await expect(row).toBeVisible()
    expect(await row.getByRole('button', { name: /编辑|删除|更多操作|文件|KB/ }).count()).toBe(0)

    const bar = page.getByTestId('bulk-action-bar')
    const selectAll = page.locator('thead input[type="checkbox"]')
    await expect(bar).toHaveCount(0)
    await selectAll.click()
    await expect(bar).toBeVisible()
    await expect(bar).toContainText('选择仅对当前页有效')
    await expect(selectAll).toHaveAttribute('aria-checked', 'true')

    await page.keyboard.press('Escape')
    await expect(bar).toHaveCount(0)
    await expect(selectAll).toHaveAttribute('aria-checked', 'false')

    await selectAll.click()
    await expect(bar).toBeVisible()
    await expect(selectAll).toHaveAttribute('aria-checked', 'true')
  })
})
