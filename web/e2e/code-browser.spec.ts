import { test, expect } from '@playwright/test'
import fs from 'node:fs'
import path from 'node:path'
import { login, DEV, authHeaders, unwrap } from './helpers'

// Code browsing on RepoDetail's code tab: place a >1MB stub in the demo repo, force a
// real scan, then assert the lazy read-only Monaco editor, the file icon and the
// truncation notice. page.request does not share the localStorage bearer token, so
// authHeaders supplies it explicitly.
test.describe('代码浏览（Monaco）', () => {
  test('代码 tab → 文件树 main.go Monaco 高亮 + file icon；>1MB 截断提示', async ({ page }) => {
    await login(page, DEV)

    const headers = await authHeaders(page)
    const reposResp = await page.request.get('/api/repos', { headers })
    expect(reposResp.ok()).toBeTruthy()
    const repo = (await unwrap(reposResp)).find((r: any) => r.name === 'core-banking')
    expect(repo).toBeTruthy()

    // The demo seed writes repo files under the run-specific data dir. Place the stub
    // in the repo's own local_path; a hard-coded .e2e-data path targets a stale run.
    const repoDir = path.resolve(repo.local_path || repo.url)
    fs.mkdirSync(repoDir, { recursive: true })
    const lines: string[] = ['// e2e-big.ts — truncation test stub (>1MB)', 'const rows: string[] = [']
    let size = lines.join('\n').length
    for (let i = 0; size < 1.2 * 1024 * 1024; i++) {
      const l = `  '${'x'.repeat(80)}-${i}',`
      lines.push(l)
      size += l.length + 1
    }
    lines.push(']', 'export default rows.length')
    fs.writeFileSync(path.join(repoDir, 'e2e-big.ts'), lines.join('\n'))

    const scanResp = await page.request.post(`/api/repos/${repo.id}/scan`, { headers, data: { force: true } })
    expect(scanResp.ok()).toBeTruthy()

    // Deep link to the code tab (human-key route, ?tab=code is shareable).
    await page.goto(`/materials/repos/${repo.key}?tab=code`)
    const panel = page.locator('#panel-code')
    await expect(panel).toBeVisible()

    // File type icons: the file tree renders at least one svg icon.
    const tree = panel.locator('aside[aria-label="文件树"]')
    await expect(tree.locator('svg').first()).toBeVisible()

    // Expand cmd/<svc>/ and open main.go → Monaco renders.
    await panel.getByRole('button', { name: 'cmd', exact: true }).click()
    await panel.getByRole('button', { name: 'core-banking', exact: true }).click()
    await panel.getByRole('button', { name: 'main.go', exact: true }).click()

    const editor = panel.locator('[data-testid="code-editor"]')
    await expect(editor).toBeVisible({ timeout: 30_000 })
    const monaco = editor.locator('.monaco-editor')
    await expect(monaco).toBeVisible({ timeout: 30_000 })
    await expect(monaco).toContainText('package main')

    // Truncation notice: the >1MB root-level stub. The 1.2MB payload can exceed the
    // default 10s assertion window under a loaded suite, so give it 30s.
    await panel.getByRole('button', { name: 'e2e-big.ts', exact: true }).click()
    await expect(panel.getByText('仅显示前 1MB')).toBeVisible({ timeout: 30_000 })
    await expect(editor).toBeVisible({ timeout: 30_000 })
  })
})
