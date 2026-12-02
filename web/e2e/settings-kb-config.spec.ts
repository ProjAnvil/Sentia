// S4.8 — the settings page renders the engine catalog with three value columns
// and the host's typed lock reasons. English names/assertions; Chinese strings
// are UI copy.
import { expect, test } from '@playwright/test'
import { ADMIN, authHeaders, login, unwrap } from './helpers'

test.describe('kbcli settings page', () => {
  test('shows the catalog columns, locked reasons and kbcli attribution', async ({ page }) => {
    await login(page, ADMIN)
    await page.goto('/settings/kb-config?project=P0001')

    const nav = page.getByRole('navigation', { name: '设置分区' })
    await expect(nav.getByRole('link', { name: '知识库设置' })).toBeVisible()

    const table = page.locator('table')
    await expect(table.getByRole('columnheader', { name: '设置项' })).toBeVisible()
    await expect(table.getByRole('columnheader', { name: '系统默认值' })).toBeVisible()
    await expect(table.getByRole('columnheader', { name: '项目覆盖值' })).toBeVisible()
    await expect(table.getByRole('columnheader', { name: '生效值' })).toBeVisible()

    const h = await authHeaders(page)
    const projects = await page.request.get('/api/projects', { headers: h }).then(unwrap)
    const projectId = Number((projects as any[]).find((p) => p.key === 'P0001')?.id)
    const schema = await page.request.get(`/api/kb/config/schema?project_id=${projectId}`, { headers: h }).then(unwrap)
    await expect(table.locator('tbody tr')).toHaveCount((schema as any).settings.length + 1) // + host-owned session memory row
    await expect(table).toContainText('top_k')
    await expect(table).toContainText('深度 RAG 意图由引擎管理')
    await expect(table).toContainText('会话记忆由 Sentia 管理')
    await expect(table).toContainText('已锁定')
    await expect(page.getByText('powered by kbcli')).toBeVisible()
  })
})
