// S4.8 — kbcli management surface e2e: discovery is read-only, adding a base
// and building/rebuilding an index are explicit actions, and the project roles
// that may add may not delete. English names/assertions; Chinese strings below
// are UI copy.
import { expect, test, type Page } from '@playwright/test'
import * as fs from 'node:fs'
import * as os from 'node:os'
import * as path from 'node:path'
import { ADMIN, authHeaders, DEV, login, PM, QA, unwrap } from './helpers'

const PROJECT_KEY = 'P0001'

async function projectIdOf(page: Page): Promise<number> {
  const h = await authHeaders(page)
  const projects = await page.request.get('/api/projects', { headers: h }).then(unwrap)
  const project = projects.find((p: any) => p.key === PROJECT_KEY)
  if (!project) throw new Error(`e2e project ${PROJECT_KEY} is missing`)
  return Number(project.id)
}

async function openPage(page: Page, user: { email: string; password: string }) {
  await login(page, user)
  await page.goto(`/knowledge-base?project=${PROJECT_KEY}`)
  await expect(page.locator('section[aria-label="知识库管理"]')).toBeVisible()
}

test.describe('kbcli knowledge base management', () => {
  test('discovery lists candidates without adding a base or creating .kbvec', async ({ page }) => {
    await openPage(page, ADMIN)
    const h = await authHeaders(page)
    const projectId = await projectIdOf(page)
    const before = await page.request.get(`/api/kb/bases?project_id=${projectId}`, { headers: h }).then(unwrap)
    const candidates = await page.request.get('/api/kb/discover', { headers: h }).then(unwrap)
    // A developer's home may already hold a .kbvec; discovery must not create
    // one. Snapshot presence before the first click, then compare after it.
    const paths = ((candidates?.candidates || []) as { path: string }[]).map((c) => c.path)
    const beforeMarkers = paths.map((p) => fs.existsSync(path.join(p, '.kbvec')))
    const writes: string[] = []
    page.on('request', (r) => {
      if (r.method() !== 'GET' && r.url().includes('/api/kb')) writes.push(r.url())
    })

    const discovery = page.locator('section[aria-label="发现的知识库"]')
    await discovery.getByRole('button', { name: '刷新' }).click()
    await page.waitForTimeout(200)
    const after = await page.request.get(`/api/kb/bases?project_id=${projectId}`, { headers: h }).then(unwrap)

    expect((after as any[]).length, 'discovery did not add a base').toBe((before as any[]).length)
    expect(writes, 'discovery sent no kb write').toEqual([])
    paths.forEach((p, i) => {
      expect(fs.existsSync(path.join(p, '.kbvec')), `discovery created no .kbvec under ${p}`).toBe(beforeMarkers[i])
    })
  })

  test('add, build, status and rebuild a directory base', async ({ page }) => {
    await openPage(page, ADMIN)
    const h = await authHeaders(page)
    const projectId = await projectIdOf(page)
    const root = fs.realpathSync(fs.mkdtempSync(path.join(os.tmpdir(), 'kbcli-e2e-')))
    fs.writeFileSync(path.join(root, 'README.md'), 'retry policy evidence line\nsecond line\n')
    const name = `kb-e2e-${Date.now()}`

    const add = page.locator('section[aria-label="添加知识库"]')
    await add.getByLabel('目录路径').fill(root)
    await add.getByLabel('名称').fill(name)
    await add.getByRole('button', { name: '添加知识库' }).click()

    const row = page.locator('section[aria-label="当前项目知识库"] tr', { hasText: name })
    await expect(row, 'the new base row appears after the POST and reload').toBeVisible()
    const bases = await page.request.get(`/api/kb/bases?project_id=${projectId}`, { headers: h }).then(unwrap)
    const base = (bases as any[]).find((b) => b.name === name)
    expect(base, 'base was added').toBeTruthy()
    expect(base.root, 'base carries its root path for the detail subpage').toBe(root)
    await row.getByRole('button', { name: '详情' }).click()
    const panel = page.getByTestId('detail-panel')
    await expect(panel).toBeVisible()
    await expect(panel).toContainText(root)
    await panel.getByTestId('detail-panel-close').click()

    const indexRequest = page.waitForResponse((r) => r.url().includes('/api/kb/index'), { timeout: 10_000 })
    await row.getByRole('button', { name: '建索引' }).click()
    expect((await indexRequest).ok(), 'index build request succeeds').toBe(true)
    await expect
      .poll(async () => {
        const status = await page.request.get(`/api/kb/status?project_id=${projectId}`, { headers: h }).then(unwrap)
        return (status as any).statuses.find((s: any) => s.kb === `base-${base.id}`)?.status
      }, { timeout: 30_000, message: 'index build reaches ready' })
      .toBe('ready')

    await row.getByRole('button', { name: '重建' }).click()
    const dialog = page.locator('dialog.modal[open]')
    await expect(dialog).toBeVisible()
    await dialog.getByRole('button', { name: '重建' }).click()
    await expect(page.locator('.toast-item').filter({ hasText: '已重建' })).toBeVisible()
  })

  test('owner, maintainer and lead can add but cannot delete', async ({ page }) => {
    await openPage(page, ADMIN)
    const h = await authHeaders(page)
    const projectId = await projectIdOf(page)
    // Seed one base so every role sees a 移除 button to inspect.
    await page.request.post('/api/kb/bases', {
      headers: h,
      data: { project_id: projectId, name: `kb-e2e-roles-${Date.now()}`, root: fs.mkdtempSync(path.join(os.tmpdir(), 'kbcli-roles-')), origin: 'manual' },
    })

    for (const user of [PM, DEV, QA]) {
      await openPage(page, user)
      const add = page.locator('section[aria-label="添加知识库"]').getByRole('button', { name: '添加知识库' })
      await expect(add, `${user.email} can add`).not.toHaveAttribute('aria-disabled', 'true')
      const remove = page.locator('section[aria-label="当前项目知识库"]').getByRole('button', { name: '移除' }).first()
      await expect(remove, `${user.email} sees a base row`).toBeVisible()
      await expect(remove, `${user.email} cannot delete`).toHaveAttribute('aria-disabled', 'true')
    }
  })
})
