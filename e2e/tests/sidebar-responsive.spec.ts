// Sidebar responsive forms (2026-11-20 app-shell fix): the ≥lg sidebar is a
// self-contained 100dvh column and the content column owns its scroll, so the
// two h-14 headers stay aligned and the document itself never scrolls. Short
// viewports scroll the nav internally with the footer pinned; the <lg overlay
// drawer stretches the aside to full height; the rail keeps icon-only nav with
// the footer reachable.
import { test, expect } from '@playwright/test'
import { login, PM, watchConsole, expectNoErrors } from './helpers'

const NAV = 'aside nav.menu'

test.describe('sidebar responsive forms', () => {
  test('desktop app shell: document never scrolls, headers stay aligned', async ({ page }) => {
    const errors = watchConsole(page)
    await login(page, PM)
    // The shell fits the dynamic viewport — the document is not a scroll container
    const fits = await page.evaluate(
      () => document.documentElement.scrollHeight <= window.innerHeight + 1,
    )
    expect(fits).toBe(true)
    // Sidebar top area and page header share the top edge (the old bug: the
    // min-h-screen column scrolled the document and drifted against the sticky side)
    const headerY = (await page.getByRole('banner').boundingBox())?.y
    const asideY = (await page.locator('aside').boundingBox())?.y
    expect(Math.abs((headerY ?? -1) - (asideY ?? -2))).toBeLessThanOrEqual(1)
    await expectNoErrors(errors)
  })

  test('short viewport: nav scrolls internally, footer stays pinned, no document scroll', async ({ page }) => {
    const errors = watchConsole(page)
    await page.setViewportSize({ width: 1280, height: 420 })
    await login(page, PM)
    // The demo menu (flagship + five modules + meta) overflows 420px: the nav is the scroller
    const state = await page.evaluate(
      (sel) => {
        const nav = document.querySelector(sel)
        return nav ? { vertical: nav.scrollHeight > nav.clientHeight, spillX: nav.scrollWidth - nav.clientWidth } : null
      },
      NAV,
    )
    expect(state.vertical).toBe(true)
    // daisyUI 5 .menu defaults to flex-flow:column wrap — a capped-height menu wraps
    // into columns to the RIGHT instead of scrolling (the 2026-11-20 regression)
    expect(state.spillX).toBeLessThanOrEqual(1)
    await expect(page.getByRole('button', { name: '退出', exact: true })).toBeVisible()
    // Scrolling the nav to its end must not leak into the document
    await page.locator(NAV).evaluate((el) => {
      el.scrollTop = el.scrollHeight
    })
    const doc = await page.evaluate(() => ({
      top: window.scrollY,
      scrollH: document.documentElement.scrollHeight,
      clientH: document.documentElement.clientHeight,
    }))
    expect(doc.top).toBe(0)
    expect(doc.scrollH).toBeLessThanOrEqual(doc.clientH + 1)
    await expectNoErrors(errors)
  })

  test('route change resets the main pane scroll (single scroll owner)', async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 480 })
    await login(page, PM)
    // Simulate a taller-than-pane page, scroll main down, then navigate in-app
    await page.evaluate(() => {
      const main = document.getElementById('main')
      if (!main) return
      const spacer = document.createElement('div')
      spacer.style.height = '3000px'
      main.appendChild(spacer)
      main.scrollTop = 800
    })
    await page.locator(`${NAV} a[href="/defects"]`).first().click()
    await expect(page).toHaveURL(/defects/)
    const top = await page.evaluate(() => document.getElementById('main')?.scrollTop ?? -1)
    expect(top).toBe(0)
  })

  test('rail mode: aside collapses to the icon rail and back, footer stays', async ({ page }) => {
    const errors = watchConsole(page)
    await login(page, PM)
    const aside = page.locator('aside')
    expect((await aside.boundingBox())!.width).toBeGreaterThan(180)
    await page.getByRole('button', { name: '收起侧栏' }).click()
    await expect(page.getByRole('button', { name: '展开侧栏' })).toBeVisible()
    // the aside animates width over 200ms — wait out the transition before measuring
    await page.waitForFunction(() => document.querySelector('aside')!.getBoundingClientRect().width < 80)
    await expect(page.getByRole('button', { name: '退出', exact: true })).toBeVisible()
    await page.getByRole('button', { name: '展开侧栏' }).click()
    await page.waitForFunction(() => document.querySelector('aside')!.getBoundingClientRect().width > 180)
    await expectNoErrors(errors)
  })

  test('<lg overlay drawer: full-height aside, footer reachable, closes on navigation', async ({ page }) => {
    const errors = watchConsole(page)
    await page.setViewportSize({ width: 800, height: 700 })
    // The login helper asserts a visible sidebar, which stays hidden below lg
    await page.goto('/login')
    await page.getByPlaceholder('邮箱').fill(PM.email)
    await page.getByPlaceholder('密码').fill(PM.password)
    await page.getByRole('button', { name: '登录' }).click()
    await expect(page).toHaveURL(/\/$/)
    await expect(page.locator('aside')).toBeHidden()
    // the ☰ toggle is a <label for="nav-drawer"> (daisyUI drawer pattern) — role is
    // generic, not button; address it structurally
    await page.getByRole('banner').locator('label[for="nav-drawer"]').click()
    await expect(page.locator('aside')).toBeVisible()
    // self-stretch: the aside fills the overlay (≈ the 700px viewport), footer pinned
    const asideBox = (await page.locator('aside').boundingBox())!
    expect(asideBox.height).toBeGreaterThanOrEqual(690)
    await expect(page.getByRole('button', { name: '退出', exact: true })).toBeVisible()
    // Navigating from the drawer closes it
    await page.locator(`${NAV} a[href="/defects"]`).first().click()
    await expect(page).toHaveURL(/defects/)
    await expect(page.locator('aside')).toBeHidden()
    await expectNoErrors(errors)
  })
})
