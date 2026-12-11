import { test, expect } from '@playwright/test'
import { login, PM, ARCH, tableRows } from './helpers'

test.describe('DataTable 分页', () => {
  test('审计列表翻页断言行变化；页大小切换生效', async ({ page, context }) => {
    // data prep: demo audit starts with only a few login rows; top up to >20 (each 2 rows guarantee a second page)
    // use the real backend: log in as existing user pm with a wrong password -> each attempt writes an auth.login.failed audit
    for (let i = 0; i < 25; i++) {
      const resp = await context.request.post('/api/auth/login', {
        data: { email: PM.email, password: `wrong-${i}` },
      })
      expect(resp.status()).toBe(401)
    }

    // audit page needs audit:read: the product group is false (RBAC matrix), so a deep link is redirected to
    // first visible section; log in as architect (audit:read allowed) to view the audit list. Fixtures are still created with the PM account.
    await login(page, ARCH)
    await page.goto('/settings/audit')
    const rows = tableRows(page)
    await expect(rows.first()).toBeVisible()
    const total = await rows.count()
    expect(total).toBeGreaterThan(20) // 数据准备后必然跨页

    // default 50 per page: the count copy gives the total; one page holds all (<=50), so pagination buttons are not rendered.
    // audit row count on the shared backend accumulates across the suite (every UI login writes an auth.login); above 50
    // take the paginated branch; both branches assert the same DataTable contract and do not depend on suite-level row count boundaries.
    const pager = page.getByRole('navigation', { name: '分页' })
    const stat = page.getByText(/第 1–\d+ 条 \/ 共 \d+ 条/)
    await expect(stat).toBeVisible()
    const statText = (await stat.textContent()) || ''
    const totalCount = Number((statText.match(/共 (\d+) 条/) || [])[1])
    expect(totalCount).toBeGreaterThanOrEqual(total)
    if (totalCount > 50) {
      await expect(pager).toBeVisible()
      await expect(stat).toHaveText(`第 1–50 条 / 共 ${totalCount} 条`)
    } else {
      await expect(pager).toHaveCount(0)
      await expect(stat).toHaveText(`第 1–${totalCount} 条 / 共 ${totalCount} 条`)
    }

    // switch to 20 per page -> pagination appears; after page 2 the first row ID changes
    await page.getByLabel('每页条数').selectOption('20')
    await expect(pager).toBeVisible()
    const firstRowIdPage1 = await rows.first().locator('td:nth-child(1)').textContent()

    await page.getByRole('button', { name: '下一页' }).click()
    await expect(page.getByText(/第 21–\d+ 条 \/ 共 \d+ 条/)).toBeVisible()
    const firstRowIdPage2 = await rows.first().locator('td:nth-child(1)').textContent()
    expect(firstRowIdPage2, '翻页后首行应为更早的记录（ID 更小）').not.toEqual(firstRowIdPage1)

    // previous page returns to page 1, first row ID is restored
    await page.getByRole('button', { name: '上一页' }).click()
    await expect(rows.first().locator('td:nth-child(1)')).toHaveText(firstRowIdPage1!)
  })
})
