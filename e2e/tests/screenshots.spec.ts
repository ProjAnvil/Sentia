import { test, expect } from '@playwright/test'
import { login, PM } from './helpers'
import * as path from 'path'
import * as fs from 'fs'

const SHOTS = path.resolve(__dirname, '../screenshots')
const PAGES: Array<{ path: string; file: string }> = [
  { path: '/login', file: '01-login' },
  { path: '/', file: '02-dashboard' },
  { path: '/features', file: '03-features' },
  { path: '/projects', file: '04-projects' },
  { path: '/repos', file: '05-repos' },
  { path: '/apis', file: '06-apis' },
  { path: '/databases', file: '07-databases' },
  { path: '/design/cache', file: '08-redis-keys' },
  { path: '/test-cases', file: '09-test-cases' },
  { path: '/templates', file: '10-templates' },
  { path: '/sprints', file: '11-sprints' },
  { path: '/releases', file: '12-releases' },
  { path: '/probes', file: '13-probes' },
  { path: '/org', file: '14-org' },
  { path: '/audit', file: '15-audit' },
  { path: '/chat', file: '16-chat' },
]

test.describe('页面截图', () => {
  test('登录页截图', async ({ page }) => {
    fs.mkdirSync(SHOTS, { recursive: true })
    await page.goto('/login')
    await page.waitForTimeout(500)
    await page.screenshot({ path: path.join(SHOTS, '01-login.png'), fullPage: true })
  })

  test('全部内页截图（登录后）', async ({ page }) => {
    fs.mkdirSync(SHOTS, { recursive: true })
    await login(page, PM)
    for (const pg of PAGES.slice(1)) {
      await page.goto(pg.path)
      await page.waitForTimeout(600)
      await page.screenshot({ path: path.join(SHOTS, `${pg.file}.png`), fullPage: true })
    }
    // feature detail page
    await page.goto('/features')
    await page.locator('tbody tr').first().click()
    await expect(page).toHaveURL(/\/features\/F\d+$/)
    await page.waitForTimeout(600)
    await page.screenshot({ path: path.join(SHOTS, '17-feature-detail.png'), fullPage: true })
    const files = fs.readdirSync(SHOTS).filter((f) => f.endsWith('.png'))
    expect(files.length).toBeGreaterThanOrEqual(17)
  })
})
