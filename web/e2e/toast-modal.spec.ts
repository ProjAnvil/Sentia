import { test, expect } from '@playwright/test'
import { login, QA } from './helpers'

// Review P1 (2026-11-15): the toast container lived in the normal document flow (z-[100]),
// so toasts fired while a native <dialog> modal was open rendered UNDER the dialog's
// top-layer backdrop — invisible, action button unreachable. The host (position:fixed) is
// now adopted INTO the topmost open dialog when a toast arrives: viewport placement is
// unchanged and it paints above the backdrop as a dialog descendant.
test.describe('toast x modal top-layer', () => {
  test('error toast fired inside an open modal is visible above the dialog', async ({ page }) => {
    await login(page, QA)
    await page.goto('/defects')

    // Fail ONLY the create POST; list GETs pass through to the real server.
    await page.route('**/api/defects', async (route) => {
      if (route.request().method() === 'POST') {
        await route.fulfill({
          status: 500,
          contentType: 'application/json',
          // Registered code (error-code system): renders both data-code and the zh translation.
          body: JSON.stringify({ code: 'VALIDATION_INVALID_PARAM', error: 'mock create failure' }),
        })
      } else {
        await route.fetch()
      }
    })

    // Open the create dialog and submit a valid form.
    await page.getByRole('button', { name: '新建缺陷' }).click()
    const dlg = page.locator('dialog[open]')
    await expect(dlg).toBeVisible()
    await dlg.getByPlaceholder('如：余额查询接口偶发超时').fill('e2e toast-modal probe')
    await dlg.locator('select').nth(0).selectOption({ index: 1 }) // severity
    await dlg.locator('select').nth(1).selectOption({ index: 1 }) // feature
    await dlg.getByRole('button', { name: '创建', exact: true }).click()

    // The modal stays open for retry; the toast must render inside the open dialog
    // (top layer), still pinned to the bottom of the viewport by its fixed positioning.
    await expect(dlg).toBeVisible()
    const host = dlg.locator('div.toast')
    await expect(host).toBeVisible()
    await expect(page.locator('.toast [data-code="VALIDATION_INVALID_PARAM"]')).toBeVisible()
    const box = await host.boundingBox()
    expect(box).toBeTruthy()
    expect(box!.y).toBeGreaterThan(page.viewportSize()!.height * 0.5)
  })
})
