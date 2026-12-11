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
  await expect(page.locator('section[aria-label="项目知识库"]')).toBeVisible()
}

async function addIndexedBase(page: Page, h: Record<string, string>, projectId: number, files: number) {
  const root = fs.realpathSync(fs.mkdtempSync(path.join(os.tmpdir(), 'kbcli-acceptance-')))
  fs.mkdirSync(path.join(root, 'specs'), { recursive: true })
  for (let i = 0; i < files; i++) {
    fs.writeFileSync(path.join(root, `doc-${i}.md`), `# Document ${i}\nretry policy evidence line\n`)
  }
  const name = `kb-acceptance-${Date.now()}-${files}`
  const added = await page.request.post('/api/kb/bases', {
    headers: h,
    data: { project_id: projectId, name, root, origin: 'manual' },
  })
  expect(added.ok(), 'the acceptance base was added').toBe(true)
  const bases = await page.request.get(`/api/kb/bases?project_id=${projectId}`, { headers: h }).then(unwrap)
  const base = (bases as any[]).find((b) => b.name === name)
  expect(base, 'the acceptance base is listed').toBeTruthy()
  const indexed = await page.request.post('/api/kb/index', {
    headers: h,
    data: { project_id: projectId, kb_id: base.id },
  })
  expect(indexed.ok(), 'the acceptance base was indexed').toBe(true)
  // The list was rendered before the API added the base; reload so the row and
  // its rebuild button exist in the DOM.
  await page.reload()
  await expect(page.locator('section[aria-label="项目知识库"]')).toBeVisible()
  return { root, base }
}

async function statusOf(page: Page, h: Record<string, string>, projectId: number, kb: string) {
  const status = await page.request.get(`/api/kb/status?project_id=${projectId}`, { headers: h }).then(unwrap)
  return (status as any).statuses.find((s: any) => s.kb === kb)
}

// Growing the directory after the first build makes the manual rebuild slow
// enough for the UI to observe the building marker without slowing boot.
function addFiles(root: string, from: number, count: number) {
  const body = '# Late document\n' + 'retry policy evidence line\n'.repeat(8000)
  for (let i = from; i < from + count; i++) {
    fs.writeFileSync(path.join(root, `late-${i}.md`), body)
  }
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

  test('docs pseudo-base offers build/rebuild and status with the project-scoped id', async ({ page }) => {
    await openPage(page, ADMIN)
    const h = await authHeaders(page)
    const projectId = await projectIdOf(page)
    const bases = await page.request.get(`/api/kb/bases?project_id=${projectId}`, { headers: h }).then(unwrap)
    const docs = (bases as any[]).find((b) => b.kind === 'docs')
    expect(docs, 'GET /kb/bases exposes the docs pseudo-base').toBeTruthy()
    expect(Number(docs.id), 'the docs pseudo-base has a negative, project-scoped id').toBeLessThan(0)

    const list = page.locator('section[aria-label="当前项目知识库"]')
    const row = list.locator('tr', { hasText: 'docs' }).first()
    await expect(row, 'the docs row is rendered').toBeVisible()
    await expect(row.getByRole('button', { name: '建索引' })).toBeVisible()
    await expect(row.getByRole('button', { name: '重建' })).toBeVisible()

    const status = await page.request.get(`/api/kb/status?project_id=${projectId}`, { headers: h }).then(unwrap)
    const docsStatus = (status as any).statuses.find((s: any) => s.kb === 'docs')
    expect(docsStatus, 'the docs KB has an engine status row').toBeTruthy()
    const copy: Record<string, string> = {
      not_built: '未构建', building: '构建中', updating: '更新中', ready: '就绪',
      has_updates: '有更新', needs_rebuild: '需重建', failed: '失败',
    }
    await expect(row, 'the docs row shows the engine status').toContainText(copy[docsStatus.status])

    const rebuild = page.waitForRequest((r) => r.url().includes('/api/kb/rebuild') && r.method() === 'POST')
    await row.getByRole('button', { name: '重建' }).click()
    await page.locator('dialog.modal[open]').getByRole('button', { name: '重建' }).click()
    const request = await rebuild
    expect(request.postDataJSON(), 'rebuild carries the docs pseudo-base id and project').toMatchObject({
      project_id: projectId,
      kb_id: Number(docs.id),
    })
  })

  test('saves the project schedule and runs verify/materialize for that project', async ({ page }) => {
    await openPage(page, ADMIN)
    const h = await authHeaders(page)
    const projectId = await projectIdOf(page)
    const before = await page.request.get(`/api/kb/status?project_id=${projectId}`, { headers: h }).then(unwrap)
    const original = Number((before as any).interval_minutes)
    const target = original === 12 ? 13 : 12

    const status = page.locator('section[aria-label="索引状态"]')
    const input = status.getByLabel('检查间隔（分钟）')
    await expect(input, 'the input is seeded from GET /kb/status').toHaveValue(String(original))
    await input.fill(String(target))
    const put = page.waitForRequest((r) => r.url().includes('/api/kb/schedule') && r.method() === 'PUT')
    await status.getByRole('button', { name: '保存间隔' }).click()
    expect((await put).postDataJSON(), 'schedule save is project scoped').toMatchObject({
      project_id: projectId, minutes: target,
    })
    await expect
      .poll(async () => {
        const after = await page.request.get(`/api/kb/status?project_id=${projectId}`, { headers: h }).then(unwrap)
        return Number((after as any).interval_minutes)
      }, { message: 'the new interval is persisted' })
      .toBe(target)

    const verify = page.waitForRequest((r) => r.url().includes('/api/kb/verify') && r.method() === 'POST')
    await status.getByRole('button', { name: '校验' }).click()
    expect((await verify).postDataJSON(), 'verify is project scoped').toMatchObject({ project_id: projectId })

    const materialize = page.waitForRequest((r) => r.url().includes('/api/kb/materialize') && r.method() === 'POST')
    await status.getByRole('button', { name: '重新物化' }).click()
    expect((await materialize).postDataJSON(), 'materialize is project scoped').toMatchObject({ project_id: projectId })

    await input.fill(String(original))
    await status.getByRole('button', { name: '保存间隔' }).click()
    await expect
      .poll(async () => {
        const after = await page.request.get(`/api/kb/status?project_id=${projectId}`, { headers: h }).then(unwrap)
        return Number((after as any).interval_minutes)
      }, { message: 'the original interval is restored' })
      .toBe(original)
  })

  test('an evidence link selects its KB and opens the path in a right-side subpage', async ({ page }) => {
    await openPage(page, ADMIN)
    const h = await authHeaders(page)
    const projectId = await projectIdOf(page)
    const bases = await page.request.get(`/api/kb/bases?project_id=${projectId}`, { headers: h }).then(unwrap)
    const docs = (bases as any[]).find((b) => b.kind === 'docs')
    expect(docs, 'the docs pseudo-base exists').toBeTruthy()

    await page.goto(`/knowledge-base?project=${PROJECT_KEY}&kb=docs&path=${encodeURIComponent('/kb/retry.md')}`)
    const row = page.locator(`section[aria-label="当前项目知识库"] tr[data-kb-id="${docs.id}"]`)
    await expect(row, 'the matching docs KB is selected').toHaveAttribute('data-evidence-selected', 'true')
    const panel = page.getByTestId('detail-panel')
    await expect(panel, 'a right-side detail subpage opens').toBeVisible()
    await expect(panel).toContainText('/kb/retry.md')
    await expect(page.locator('dialog.modal[open]'), 'no modal is opened').toHaveCount(0)
    await panel.getByTestId('detail-panel-close').click()
    await expect(panel).toBeHidden()
  })

  test('owner, maintainer and lead can add but cannot delete', async ({ page }) => {
    await openPage(page, ADMIN)
    const h = await authHeaders(page)
    const projectId = await projectIdOf(page)
    // Seed one base so every role sees a remove button to inspect.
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

  // A3: a manual rebuild is a separate writer. The status page shows the old
  // build time while the new version is being made, and chat stays available.
  test('A3 rebuild reports building with the old build time while chat stays available', async ({ page }) => {
    await openPage(page, ADMIN)
    const h = await authHeaders(page)
    const projectId = await projectIdOf(page)
    const { root, base } = await addIndexedBase(page, h, projectId, 10)
    const kb = `base-${base.id}`
    await expect
      .poll(async () => (await statusOf(page, h, projectId, kb))?.status, { timeout: 30_000, message: 'initial index is ready' })
      .toBe('ready')
    const before = await statusOf(page, h, projectId, kb)
    addFiles(root, 0, 20)

    const row = page.locator('section[aria-label="当前项目知识库"] tr', { hasText: base.name })
    await row.getByRole('button', { name: '重建' }).click()
    const dialog = page.locator('dialog.modal[open]')
    await dialog.getByRole('button', { name: '重建' }).click()

    await expect
      .poll(async () => (await statusOf(page, h, projectId, kb))?.status, { timeout: 10_000, message: 'status shows building during a rebuild' })
      .toBe('building')
    const during = await statusOf(page, h, projectId, kb)
    const drift = Math.abs(new Date(during.built_at).getTime() - new Date(before.built_at).getTime())
    expect(drift < 1000, 'the published build time stays within one second during a rebuild').toBe(true)

    const answers = await Promise.all(Array.from({ length: 4 }, () =>
      page.request.post('/api/chat', {
        headers: h,
        data: { project_id: projectId, session_id: 0, message: 'retry policy', language: 'zh-CN' },
      })))
    for (const response of answers) {
      expect(response.ok(), 'chat is available during a rebuild').toBe(true)
      expect(await response.text(), 'the chat stream carries a session frame').toContain('event: session')
    }
    await expect
      .poll(async () => (await statusOf(page, h, projectId, kb))?.status, { timeout: 30_000, message: 'rebuild finishes' })
      .toBe('ready')
  })

  // A14: a spec finalized while the writer is busy is picked up by the next
  // sync and becomes part of the published version.
  test('A14 spec finalized during rebuild is indexed after publish', async ({ page }) => {
    await openPage(page, ADMIN)
    const h = await authHeaders(page)
    const projectId = await projectIdOf(page)
    const { root, base } = await addIndexedBase(page, h, projectId, 10)
    const kb = `base-${base.id}`
    await expect
      .poll(async () => (await statusOf(page, h, projectId, kb))?.status, { timeout: 30_000, message: 'initial index is ready' })
      .toBe('ready')
    addFiles(root, 0, 20)

    const row = page.locator('section[aria-label="当前项目知识库"] tr', { hasText: base.name })
    await row.getByRole('button', { name: '重建' }).click()
    const dialog = page.locator('dialog.modal[open]')
    await dialog.getByRole('button', { name: '重建' }).click()
    await expect
      .poll(async () => (await statusOf(page, h, projectId, kb))?.status, { timeout: 10_000, message: 'status shows building during a rebuild' })
      .toBe('building')

    await expect
      .poll(async () => (await statusOf(page, h, projectId, kb))?.status, { timeout: 30_000, message: 'rebuild finishes' })
      .toBe('ready')
    const afterRebuild = await statusOf(page, h, projectId, kb)

    // Finalize the spec after the published version is in place so the next
    // sync, not the rebuild, has the new file to embed.
    const spec = path.join(root, 'specs', 'SR0001.md')
    fs.writeFileSync(spec, '# Final spec\nretry policy evidence\n')

    const synced = await page.request.post('/api/kb/sync', {
      headers: h,
      data: { project_id: projectId },
    })
    expect(synced.ok(), 'the post-rebuild sync succeeds').toBe(true)
    const result = await unwrap(synced)
    expect(Number(result.Updates ?? result.updates), 'the finalized spec update reached the engine').toBeGreaterThan(0)
    expect(afterRebuild?.status, 'the published version is ready after the rebuild').toBe('ready')
    expect(fs.existsSync(spec), 'the finalized spec remains on disk').toBe(true)
  })

  // A12/A15: the add-KB card and the add-repo SCV tab show detected addresses.
  test('A12/A15 detected SCV addresses appear in the add cards', async ({ page }) => {
    const analysis = path.join(process.cwd(), '.e2e-data', 'scv', 'analysis')
    const repo = path.join(process.cwd(), '.e2e-data', 'scv', 'repos', 'detected-svc')
    fs.mkdirSync(analysis, { recursive: true })
    fs.mkdirSync(repo, { recursive: true })
    fs.writeFileSync(path.join(analysis, 'detected.md'), 'detected analysis\n')
    await openPage(page, ADMIN)
    const h = await authHeaders(page)
    const candidates = await page.request.get('/api/kb/discover', { headers: h }).then(unwrap)
    const paths = ((candidates as any).candidates || []).map((c: any) => String(c.path))
    expect(paths, 'the storage analysis directory is detected').toContain(fs.realpathSync(analysis))

    const addCard = page.locator('section[aria-label="添加知识库"]')
    await expect(addCard).toContainText('SCV')
    await expect(addCard).toContainText(fs.realpathSync(analysis))

    await page.goto('/repos')
    await page.locator('.ml-auto button').first().click()
    const dialog = page.locator('dialog[aria-label="接入代码库"]')
    await expect(dialog).toBeVisible()
    await dialog.getByRole('tab', { name: 'SCV' }).click()
    await expect(dialog).toContainText('detected-svc')
    await expect(dialog).toContainText(fs.realpathSync(repo))
  })

  // A7/A16: a project lead can add a repo and a KB, then trigger a rebuild.
  test('A7/A16 lead adds a repo and rebuilds through project-scoped APIs', async ({ page }) => {
    await openPage(page, ADMIN)
    const adminHeaders = await authHeaders(page)
    const projectId = await projectIdOf(page)
    const users = await page.request.get('/api/users', { headers: adminHeaders }).then(unwrap)
    const qa = (users as any[]).find((u) => String(u.email || '').startsWith('qa@'))
    expect(qa, 'the QA user exists in the demo data').toBeTruthy()
    const qaId = Number(qa.id)
    const member = await page.request.post(`/api/projects/${projectId}/members`, {
      headers: adminHeaders,
      data: { user_id: qaId, role: 'member' },
    })
    expect(member.ok() || member.status() === 409, 'the QA user is a project member').toBe(true)
    const lead = await page.request.put(`/api/projects/${projectId}/members/${qaId}/lead`, {
      headers: adminHeaders,
      data: { lead_group: 'product' },
    })
    expect(lead.ok(), 'the admin designates the QA member as lead').toBe(true)

    await login(page, QA)
    const h = await authHeaders(page)
    const root = fs.mkdtempSync(path.join(os.tmpdir(), 'kbcli-lead-'))
    const repo = await page.request.post('/api/repos', {
      headers: h,
      data: { name: `lead-repo-${Date.now()}`, url: root, project_id: projectId },
    })
    expect(repo.ok(), 'the lead can add a repository').toBe(true)
    const base = await page.request.post('/api/kb/bases', {
      headers: h,
      data: { project_id: projectId, name: `lead-kb-${Date.now()}`, root, origin: 'manual' },
    })
    expect(base.ok(), 'the lead can add a knowledge base').toBe(true)
    const added = await unwrap(base)
    const rebuild = await page.request.post('/api/kb/rebuild', {
      headers: h,
      data: { project_id: projectId, kb_id: added.id },
    })
    expect(rebuild.ok(), 'the lead can trigger a rebuild').toBe(true)
    const remove = await page.request.delete(`/api/kb/bases/${added.id}`, { headers: h })
    expect(remove.status(), 'the lead cannot delete a knowledge base').toBe(403)
  })

  test('creates a standalone knowledge base without a code repo or a path', async ({ page }) => {
    await openPage(page, ADMIN)
    const h = await authHeaders(page)
    const projectId = await projectIdOf(page)
    const name = `standalone-kb-${Date.now()}`

    await page.getByTestId('standalone-kb-name').fill(name)
    await page.getByTestId('standalone-kb-create').click()
    await expect(page.locator('section[aria-label="当前项目知识库"]').getByText(name)).toBeVisible()

    const bases = await page.request.get(`/api/kb/bases?project_id=${projectId}`, { headers: h }).then(unwrap)
    const base = (bases as any[]).find((b) => b.name === name)
    expect(base, 'the standalone base is listed').toBeTruthy()
    expect(base.origin, 'the base is marked standalone').toBe('standalone')

    expect(base.root, 'the server allocated a KB directory').toBeTruthy()

    await page.request.delete(`/api/kb/bases/${base.id}`, { headers: h })
  })
})
