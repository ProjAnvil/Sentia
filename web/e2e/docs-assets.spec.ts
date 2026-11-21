// Doc assets + mermaid (2026-11-20 append batch): the document editor uploads images into
// the doc's own folder and inserts RELATIVE refs (assets/<file>); mermaid fences render in
// the comment thread (the .md-body pipeline shared by every markdown surface).
import { test, expect } from '@playwright/test'
import { login, PM, authHeaders, unwrap } from './helpers'

test.describe('文档资产与 mermaid', () => {
  test('spec 编辑器：工具栏上传图片 → 插入相对引用 → 保存持久化 + 资产可回读', async ({ page }) => {
    await login(page, PM)
    const h = await authHeaders(page)
    // Own SR + one spec version (uploading adds a version — must not pollute the demo docs
    // the later docs.spec assertions pin).
    const feats = await page.request.get('/api/features', { headers: h }).then(unwrap)
    const feature = feats.find((f: any) => f.title === '对公账户余额查询')
    const repos = await page.request.get('/api/repos', { headers: h }).then(unwrap)
    const repo = repos.find((r: any) => r.name === 'core-banking')
    const title = `e2e 资产流 ${Date.now()}`
    const sr = await page.request
      .post(`/api/features/${feature.id}/system-requirements`, {
        headers: h, data: { repo_id: repo.id, title },
      })
      .then(unwrap)
    await page.request
      .put(`/api/features/${feature.id}/spec`, {
        headers: h, data: { system_requirement_id: sr.id, content: '# e2e 资产流基线' },
      })
      .then(unwrap)

    await page.goto('/system-requirements')
    const row = page.locator('table tbody tr', { hasText: title })
    await row.click()
    await page.getByTestId('shard-edit-btn').click()

    // Toolbar upload button (Vditor's upload item, only wired with a doc identity)
    const editor = page.getByTestId('md-editor')
    await editor.locator('.vditor-toolbar').waitFor({ state: 'visible' })
    const uploadBtn = editor.locator('.vditor-toolbar button', { hasText: /^Choose File$|^选择文件$/ }).or(editor.locator('.vditor-toolbar input[type="file"]'))
    await expect(uploadBtn).toBeVisible()
    const chooser = page.waitForEvent('filechooser')
    await uploadBtn.click()
    const fc = await chooser
    // a genuinely decodable 1x1 PNG
    const png = Buffer.from(
      'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==',
      'base64',
    )
    await fc.setFiles({ name: 'shot.png', mimeType: 'image/png', buffer: png })

    // The relative ref lands in the doc (WYSIWYG default since 2026-11-21): the surface
    // renders ![](assets/x) as an img whose src the hydrator swaps for an authed blob,
    // keeping the relative ref on data-asset-src (mode-agnostic contract).
    await expect(editor.locator('img[data-asset-src^="assets/"]')).toBeVisible({ timeout: 15000 })

    // Save → the ref persists into the stored version content
    await page.getByTestId('shard-edit-save').click()
    await expect(page.getByTestId('shard-content')).toContainText('![](assets/', { timeout: 15000 })

    // The stored asset is servable through the API path
    const specs = await page.request
      .get(`/api/features/${feature.id}/specs?system_requirement_id=${sr.id}`, { headers: h })
      .then(unwrap)
    const latest = (specs || []).sort((a: any, b: any) => b.version - a.version)[0]
    const m = /!\[\]\((assets\/[^)]+)\)/.exec(latest?.content || '')
    expect(m).toBeTruthy()
    const file = m![1].split('/')[1]
    const served = await page.request.get(`/api/docs/spec/${sr.id}/assets/${file}`, { headers: h })
    expect(served.status()).toBe(200)
    expect(served.headers()['content-type']).toBe('image/png')

    await page.request.delete(`/api/system-requirements/${sr.id}`, { headers: h })
  })

  test('评论区 mermaid 围栏渲染为图（.md-body 管线）', async ({ page }) => {
    await login(page, PM)
    const h = await authHeaders(page)
    const feats = await page.request.get('/api/features', { headers: h }).then(unwrap)
    const feature = feats.find((f: any) => f.title === '对公账户余额查询')
    await page.request
      .post(`/api/comments/feature/${feature.id}`, {
        headers: h,
        multipart: { body: '架构图：\n\n```mermaid\ngraph TD;A-->B;\n```\n' },
      })
      .then(unwrap)

    await page.goto('/features')
    await page.getByRole('row', { name: /对公账户余额查询/ }).click()
    const thread = page.getByTestId('comment-thread')
    await thread.scrollIntoViewIfNeeded()
    const item = thread.locator('[data-testid^="comment-item-"]').last()
    await expect(item).toContainText('架构图')
    // mermaid turns the fence into an svg (strict mode, self-hosted assets)
    await expect(item.locator('.md-body svg')).toBeVisible({ timeout: 15000 })
  })
})
