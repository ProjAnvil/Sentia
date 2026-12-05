// plugins-async.spec.ts: browser coverage for async plugin management.
// The local git marketplace avoids network dependencies. Tests seed rows through
// the API, then use the real UI to verify queued catalog/install state, paging,
// search, and the final ready state.
import { execFileSync } from 'node:child_process'
import { mkdtempSync, mkdirSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { expect, type Page, test } from '@playwright/test'
import { ADMIN, authHeaders, expectToast, login, unwrap } from './helpers'

interface Registry {
  id: number
  name: string
  status: string
}

interface Plugin {
  id: number
  name: string
  status: string
  enabled: boolean
}

interface PageResult<T> {
  items: T[]
  total: number
  page: number
  size: number
}

interface CatalogPage {
  items: { name: string; version: string; description: string }[]
  total: number
}

function marketplaceRepo(count: number): string {
  const dir = mkdtempSync(join(tmpdir(), 'sentia-plugin-e2e-'))
  execFileSync('git', ['init', '-q', dir])
  mkdirSync(join(dir, '.claude-plugin'), { recursive: true })
  const plugins = Array.from({ length: count }, (_, i) => ({
    name: `e2e-market-${String(i + 1).padStart(3, '0')}`,
    version: '1.0.0',
    description: `catalog entry ${i + 1}`,
  }))
  writeFileSync(join(dir, '.claude-plugin', 'marketplace.json'), JSON.stringify({ plugins }))
  execFileSync('git', ['-C', dir, 'add', '.claude-plugin/marketplace.json'])
  execFileSync('git', [
    '-C', dir, '-c', 'user.name=e2e', '-c', 'user.email=e2e@sentia.local',
    'commit', '-q', '-m', 'fixture marketplace',
  ])
  return dir
}

const API_TIMEOUT_MS = 10_000

async function apiGet<T>(page: Page, path: string, headers: Record<string, string>): Promise<T> {
  const response = await page.request.get(path, { headers, timeout: API_TIMEOUT_MS })
  expect(response.ok(), `GET ${path} should succeed`).toBeTruthy()
  return (await unwrap(response)) as T
}

async function waitForRegistryReady(page: Page, headers: Record<string, string>, id: number): Promise<void> {
  await expect.poll(
    async () => (await apiGet<Registry[]>(page, '/api/plugin-registries', headers)).find((r) => r.id === id)?.status,
    { timeout: 30_000, message: `registry ${id} should finish background sync` },
  ).toBe('ready')
}

async function waitForPluginReady(page: Page, headers: Record<string, string>, name: string): Promise<Plugin> {
  let found: Plugin | undefined
  await expect.poll(
    async () => {
      const env = await apiGet<PageResult<Plugin>>(
        page, `/api/plugins?page=1&size=20&q=${encodeURIComponent(name)}`, headers,
      )
      found = env.items.find((p) => p.name === name)
      return found?.status
    },
    { timeout: 30_000, message: `plugin ${name} should finish background install` },
  ).toBe('ready')
  if (!found) throw new Error(`plugin ${name} not found`)
  return found
}

async function deletePluginsByNames(page: Page, headers: Record<string, string>, names: string[]): Promise<void> {
  if (!names.length) return
  const env = await apiGet<PageResult<Plugin>>(page, '/api/plugins?page=1&size=200', headers)
  const targets = new Set(names)
  for (const plugin of env.items) {
    if (targets.has(plugin.name)) {
      await page.request.delete(`/api/plugins/${plugin.id}`, { headers, timeout: API_TIMEOUT_MS })
    }
  }
}

test.describe('plugin async management', () => {
  test.setTimeout(120_000)

  test('adds a marketplace in the background and browses it with paging and search', async ({ page }) => {
    await login(page, ADMIN)
    const headers = await authHeaders(page)
    const dir = marketplaceRepo(250)
    const name = `e2e-market-${Date.now()}`
    let registryId = 0
    let installedName = ''

    try {
      const create = await page.request.post('/api/plugin-registries', {
        headers,
        data: { name, git_url: dir },
      })
      expect(create.status()).toBe(201)
      const created = (await unwrap(create)) as Registry
      registryId = created.id
      expect(created.status).toBe('pending')

      await waitForRegistryReady(page, headers, registryId)
      const catalog = await apiGet<CatalogPage>(
        page, `/api/plugin-registries/${registryId}/catalog?page=2&size=100`, headers,
      )
      expect(catalog.total).toBe(250)
      expect(catalog.items).toHaveLength(100)
      expect(catalog.items[0].name).toBe('e2e-market-101')

      await page.goto('/settings/plugins')
      await page.getByRole('tab', { name: '市场' }).click()
      await page.getByRole('combobox', { name: '插件来源' }).selectOption({ label: name })
      await expect(page.getByText('e2e-market-001')).toBeVisible()
      await expect(page.getByText(/共 250 条/)).toBeVisible()
      await page.getByRole('button', { name: '下一页' }).click()
      await expect(page.getByText('e2e-market-021')).toBeVisible()

      const search = page.getByRole('textbox', { name: '搜索当前市场' })
      await search.fill('e2e-market-02')
      await page.getByRole('button', { name: '搜索' }).click()
      await expect(page.getByText(/共 10 条/)).toBeVisible()

      await search.fill('')
      await page.getByRole('button', { name: '搜索' }).click()
      const card = page.locator('.card', { hasText: 'e2e-market-001' })
      await card.getByRole('button', { name: '安装', exact: true }).click()
      installedName = 'e2e-market-001'
      await page.getByRole('button', { name: '确认安装' }).click()
      await expectToast(page, /已在后台开始安装/)

      await page.getByRole('tab', { name: '已安装' }).click()
      const installedSearch = page.getByRole('textbox', { name: '搜索已安装插件' })
      await installedSearch.fill(installedName)
      await page.getByRole('button', { name: '搜索' }).click()
      const row = page.locator('table tbody tr', { hasText: installedName })
      await expect(row).toBeVisible()
      await expect(row).toContainText('就绪', { timeout: 30_000 })
      await waitForPluginReady(page, headers, installedName)
    } finally {
      if (installedName) await deletePluginsByNames(page, headers, [installedName])
      if (registryId) {
        await page.request.delete(`/api/plugin-registries/${registryId}`, { headers, timeout: API_TIMEOUT_MS })
      }
      rmSync(dir, { recursive: true, force: true })
    }
  })

  test('paginates and searches installed plugins', async ({ page }) => {
    await login(page, ADMIN)
    const headers = await authHeaders(page)
    const seeded: string[] = []
    const before = await apiGet<PageResult<Plugin>>(page, '/api/plugins?page=1&size=1', headers)

    try {
      for (let i = 1; i <= 45; i++) {
        const name = `e2e-installed-${String(i).padStart(3, '0')}`
        const response = await page.request.post('/api/plugins', {
          headers,
          data: {
            name, source_type: 'local', version: '1.0.0', rev: '',
          },
        })
        expect(response.status(), `queue ${name}`).toBe(202)
        seeded.push(name)
      }
      await expect.poll(
        async () => {
          const env = await apiGet<PageResult<Plugin>>(
            page, '/api/plugins?page=1&size=200&q=e2e-installed-', headers,
          )
          return env.items.filter((p) => p.status === 'ready').length
        },
        { timeout: 30_000, message: 'seeded plugins should finish install' },
      ).toBe(45)

      await page.goto('/settings/plugins')
      await expect(page.getByText(new RegExp(`共 ${before.total + 45} 条`))).toBeVisible()
      await expect(page.locator('table tbody tr')).toHaveCount(20)
      await page.getByRole('button', { name: '下一页' }).click()
      await expect(page.getByText('e2e-installed-025')).toBeVisible()

      const search = page.getByRole('textbox', { name: '搜索已安装插件' })
      await search.fill('e2e-installed-001')
      await page.getByRole('button', { name: '搜索' }).click()
      await expect(page.getByText(/共 1 条/)).toBeVisible()
      await expect(page.locator('table tbody tr')).toHaveCount(1)
      await expect(page.locator('table tbody tr')).toContainText('e2e-installed-001')
    } finally {
      await deletePluginsByNames(page, headers, seeded)
    }
  })
})
