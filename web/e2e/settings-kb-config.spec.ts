// S4.8 — kbcli settings are task-oriented: users pick a configuration task,
// then edit only the relevant fields. Advanced keeps raw keys and lock reasons.
import { expect, test } from '@playwright/test'
import { ADMIN, authHeaders, login, QA2, unwrap, wrapped } from './helpers'

test.describe('kbcli settings page', () => {
  test('shows task cards, recommended columns and advanced lock reasons', async ({ page }) => {
    await login(page, ADMIN)
    await page.goto('/settings/kb-config?project=P0001')

    const nav = page.getByRole('navigation', { name: '设置分区' })
    await expect(nav.getByRole('link', { name: '知识库设置' })).toBeVisible()

    for (const label of ['索引构建', '检索质量', '查询改写', '模型', '高级']) {
      await expect(page.getByRole('button', { name: new RegExp(label) })).toBeVisible()
    }
    await expect(page.getByRole('paragraph').filter({ hasText: '分块与文件过滤' })).toBeVisible()

    const table = page.locator('table')
    await expect(table.getByRole('columnheader', { name: '设置项' })).toBeVisible()
    await expect(table.getByRole('columnheader', { name: '推荐值' })).toBeVisible()
    await expect(table.getByRole('columnheader', { name: '项目设置' })).toBeVisible()
    await expect(table.getByRole('columnheader', { name: '生效值' })).toBeVisible()

    await page.getByRole('button', { name: /检索质量/ }).click()
    await expect(table.getByText('返回条数')).toBeVisible()
    await expect(table.getByText('top_k')).toHaveCount(0)

    await page.getByRole('button', { name: /高级/ }).click()
    await expect(table).toContainText('top_k')
    await expect(table).toContainText('深度 RAG 意图由引擎管理')
    await expect(table).toContainText('会话记忆由 Sentia 管理')
    await expect(table).toContainText('已锁定')
  })

  test('polls reranker download progress in the Models task', async ({ page }) => {
    await login(page, ADMIN)
    let phase: 'idle' | 'downloading' | 'done' = 'idle'
    await page.route('**/api/kb/models**', async (route) => {
      const request = route.request()
      if (request.method() === 'POST') {
        phase = 'downloading'
        return route.fulfill({
          json: wrapped({ accepted: true, kind: 'reranker', model: 'ms-marco-MiniLM-L-6-v2', dir: '/tmp/rerank' }),
        })
      }
      const kind = new URL(request.url()).searchParams.get('kind')
      const data = kind === 'reranker'
        ? {
            kind: 'reranker', state: phase, model: 'ms-marco-MiniLM-L-6-v2',
            bytes: phase === 'done' ? 10 : 4, total: 10,
            percent: phase === 'done' ? 100 : 40, phase: 'downloading', file: 'model.onnx',
            files_done: 1, files_total: 2,
          }
        : { kind: 'embedder', state: 'idle', model: 'BAAI/bge-m3', bytes: 0 }
      return route.fulfill({ json: wrapped(data) })
    })

    await page.goto('/settings/kb-config?project=P0001')
    await page.getByRole('button', { name: /模型.*嵌入与重排/ }).click()
    await expect(page.getByTestId('kb-rerank-ref')).toBeVisible()
    await page.getByTestId('kb-rerank-ref').fill('ms-marco-MiniLM-L-6-v2')
    await page.getByTestId('kb-rerank-download').click()
    await expect(page.getByTestId('kb-rerank-progress')).toContainText('ms-marco-MiniLM-L-6-v2')
    await expect(page.getByTestId('kb-rerank-progress')).toContainText('model.onnx')
    phase = 'done'
    await expect(page.getByTestId('kb-rerank-done')).toBeVisible()
  })

  test('saves a project override for admins and denies the save control to viewers', async ({ page }) => {
    await login(page, ADMIN)
    await page.goto('/settings/kb-config?project=P0001')
    const h = await authHeaders(page)
    const projects = await page.request.get('/api/projects', { headers: h }).then(unwrap)
    const projectId = Number((projects as any[]).find((p) => p.key === 'P0001')?.id)
    const schemaBefore = await page.request.get(`/api/kb/config/schema?project_id=${projectId}`, { headers: h }).then(unwrap)
    const original = (schemaBefore as any).settings.find((s: any) => s.key === 'top_k')?.project_override || ''
    const target = original === '13' ? '14' : '13'

    await page.getByRole('button', { name: /检索质量/ }).click()
    const editor = page.getByRole('spinbutton', { name: '返回条数 的项目覆盖值', exact: true })
    await editor.fill(target)
    await page.getByRole('button', { name: '保存' }).click()
    await expect(page.locator('.toast-item').filter({ hasText: '设置已保存' })).toBeVisible()
    const schemaAfter = await page.request.get(`/api/kb/config/schema?project_id=${projectId}`, { headers: h }).then(unwrap)
    expect(
      (schemaAfter as any).settings.find((s: any) => s.key === 'top_k')?.project_override,
      'the PUT persists the project override',
    ).toBe(target)

    await editor.fill(original)
    await page.getByRole('button', { name: '保存' }).click()
    await expect
      .poll(async () => {
        const schema = await page.request.get(`/api/kb/config/schema?project_id=${projectId}`, { headers: h }).then(unwrap)
        return (schema as any).settings.find((s: any) => s.key === 'top_k')?.project_override || ''
      }, { message: 'the original override is restored' })
      .toBe(original)

    await login(page, QA2)
    await page.goto('/settings/kb-config?project=P0001')
    await expect(page.getByRole('button', { name: '保存' }), 'a viewer cannot save overrides').toHaveAttribute('aria-disabled', 'true')
  })
})
