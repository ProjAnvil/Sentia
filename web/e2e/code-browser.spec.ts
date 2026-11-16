import { test, expect } from '@playwright/test'
import fs from 'node:fs'
import path from 'node:path'
import { login, DEV, authHeaders, unwrap } from './helpers'

// 代码浏览 drawer（Task 4A）：登录 → Repos → 浏览代码 → 文件树点 main.go →
// 断言 Shiki 渲染（.shiki 容器 + 带 --shiki-light/--shiki-dark 变量的 token 节点
// + 解析出的实际 color）；>1MB 桩文件显示截断提示。
test.describe('代码浏览 drawer（Shiki）', () => {
  test('浏览代码 → 文件树 main.go Shiki 高亮；>1MB 截断提示', async ({ page }) => {
    await login(page, DEV)
    await page.goto('/settings/repos')

    // ---- 数据准备：demo 只落盘桩代码、不建 repo_files 索引——先放一个 >1MB 的
    // 截断用桩文件，再走真实后端扫描建索引。
    // 既有坑：page.request 不共享 localStorage 的 Bearer token，须 authHeaders 手工附加。----
    const repoDir = path.resolve('.e2e-data/demo-repos/core-banking')
    fs.mkdirSync(repoDir, { recursive: true })
    const lines: string[] = ['// e2e-big.ts — 截断提示测试桩（>1MB）', 'const rows: string[] = [']
    let size = lines.join('\n').length
    for (let i = 0; size < 1.2 * 1024 * 1024; i++) {
      const l = `  '${'x'.repeat(80)}-${i}',`
      lines.push(l)
      size += l.length + 1
    }
    lines.push(']', 'export default rows.length')
    fs.writeFileSync(path.join(repoDir, 'e2e-big.ts'), lines.join('\n'))

    const headers = await authHeaders(page)
    const reposResp = await page.request.get('/api/repos', { headers })
    expect(reposResp.ok()).toBeTruthy()
    const repo = (await unwrap(reposResp)).find((r: any) => r.name === 'core-banking')
    expect(repo).toBeTruthy()
    const scanResp = await page.request.post(`/api/repos/${repo.id}/scan`, { headers, data: { force: true } })
    expect(scanResp.ok()).toBeTruthy()

    // ---- 行操作「浏览代码」打开 drawer ----
    const row = page.locator('table tbody tr', { hasText: 'core-banking' }).first()
    await expect(row).toBeVisible()
    await row.getByRole('button', { name: '更多操作' }).click()
    await row.getByRole('button', { name: '浏览代码' }).click()

    const drawer = page.locator('dialog.modal-end[open]')
    await expect(drawer).toBeVisible()
    // 文件树：根级文件直见；目录默认折叠
    await expect(drawer.getByRole('button', { name: 'cmd', exact: true })).toBeVisible()

    // ---- 展开 cmd/<svc>/ 点 main.go → Shiki 渲染 ----
    await drawer.getByRole('button', { name: 'cmd', exact: true }).click()
    await drawer.getByRole('button', { name: 'core-banking', exact: true }).click()
    await drawer.getByRole('button', { name: 'main.go', exact: true }).click()

    const shiki = drawer.locator('.shiki')
    await expect(shiki).toBeVisible()
    await expect(shiki).toContainText('package main')
    // token 节点：defaultColor:false → span 的 style 携带 --shiki-light/--shiki-dark 变量
    await expect
      .poll(async () => shiki.locator('span[style*="--shiki-light"]').count())
      .toBeGreaterThan(0)
    // CSS 变量经 style.css 的 .shiki-wrap 规则解析为实际 color（浅色下 = github-light 前景）
    const color = await shiki
      .locator('span[style*="--shiki-light"]')
      .first()
      .evaluate((el) => getComputedStyle(el).color)
    expect(color).toMatch(/^rgb\(/)

    // ---- 截断提示：>1MB 桩文件（根级） ----
    // 1.2MB 载荷在全量套件负载下偶发超默认 10s 断言窗口（S5 全量跑观察到 1/5 次），放宽至 30s
    await drawer.getByRole('button', { name: 'e2e-big.ts', exact: true }).click()
    await expect(drawer.getByText('仅显示前 1MB')).toBeVisible({ timeout: 30_000 })
    await expect(drawer.locator('.shiki')).toBeVisible({ timeout: 30_000 })
  })
})
