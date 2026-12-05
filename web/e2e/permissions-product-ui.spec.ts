import { test, expect } from '@playwright/test'
import { login, ADMIN, authHeaders, unwrap } from './helpers'
import { setMatrixPermission } from './support/api'
import { permissionGroups } from '../src/ui/permissionCatalog'

const ACTION_CODES = permissionGroups.flatMap((group) => group.permissions.map((permission) => permission.action))

async function expectNoActionCodes(page: import('@playwright/test').Page): Promise<void> {
  const text = await page.getByRole('tabpanel').innerText()
  for (const code of ACTION_CODES) {
    expect(text, `permission page should not display ${code}`).not.toContain(code)
  }
}

test('permissions page uses product functions and persists toggles without exposing codes', async ({ page }) => {
  await login(page, ADMIN)
  const headers = await authHeaders(page)
  const matrix: any[] = await page.request.get('/api/matrix', { headers }).then(unwrap)
  const original = matrix.find((row) => row.role === 'product' && row.action === 'audit:read')?.allowed ?? false
  const desired = !original

  try {
    await page.goto('/settings/permissions')
    await expect(page.getByRole('tab', { name: '角色权限' })).toBeVisible()
    await page.getByLabel('选择要配置的角色').selectOption('product')
    await expect(page.getByText('需求与流程')).toBeVisible()
    await expect(page.getByText('查看审计日志')).toBeVisible()
    await expectNoActionCodes(page)

    const row = page.locator('[data-testid="permission-row"]').filter({ hasText: '查看审计日志' })
    await row.locator('input[type="checkbox"]').setChecked(desired)
    await expect
      .poll(async () => {
        const current: any[] = await page.request.get('/api/matrix', { headers }).then(unwrap)
        return current.find((entry) => entry.role === 'product' && entry.action === 'audit:read')?.allowed
      })
      .toBe(desired)

    await page.reload()
    await page.getByLabel('选择要配置的角色').selectOption('product')
    await expect(row.locator('input[type="checkbox"]')).toBeChecked({ checked: desired })
    await expectNoActionCodes(page)

    await page.getByRole('tab', { name: '菜单可见性' }).click()
    await expectNoActionCodes(page)
    const menuText = await page.getByRole('tabpanel').innerText()
    expect(menuText).not.toContain('llm')
  } finally {
    await setMatrixPermission(page, headers, 'product', 'audit:read', original)
  }
})
