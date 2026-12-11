import { test, expect } from '@playwright/test'
import { login, ADMIN, PM, authHeaders, expectToast, unwrap } from './helpers'

// Embedding settings card (rembed spec §9 #7-#12 / §10.3 phase-2 E7-E12).
// The card lives on /settings/kb-config under the Models task "Embedding" fieldset. Selector red line:
// role / label / data-testid only — no daisyUI class names. All copy is asserted via the
// zh-CN i18n values (spec-pinned), not hardcoded English.
//
// State safety: PUT /settings is admin-only and persists into the e2e store. E9 writes
// provider=local + a model then restores both keys to "" (delete = default) in a finally
// block, so the shared demo db never restarts with provider=rembed (which would trigger a
// ReindexDomain + model download on webServer boot).

// Read one key from GET /api/settings (SettingView rows: key/name/secret/set/value).
async function getSetting(page: import('@playwright/test').Page, key: string) {
  const rows = await page.request.get('/api/settings', { headers: await authHeaders(page) }).then(unwrap)
  return rows.find((s: { key: string }) => s.key === key) as { key: string; value?: string; set: boolean } | undefined
}

// Product IA 2026-12-06: the embedder runtime moved from General to Knowledge Base settings.
async function openEmbedding(page: import('@playwright/test').Page) {
  await page.goto('/settings/kb-config')
  await page.getByRole('button', { name: /模型.*嵌入与重排/ }).click()
  await expect(page.getByRole('group', { name: 'Embedding' })).toBeVisible()
}

test.describe('Embedding 设置卡', () => {
  test('E7 Embedding 分组渲染 + 常驻重启 hint（§9 #7/#11）', async ({ page }) => {
    await login(page, ADMIN)
    await openEmbedding(page)

    // Fieldset legend "Embedding"; provider select labelled via label[for] (§9 #7)
    const card = page.getByRole('group', { name: 'Embedding' })
    await expect(card).toBeVisible()
    await expect(page.getByLabel('Embedding 提供方')).toBeVisible()
    await expect(page.getByLabel('Embedding 模型')).toBeVisible()

    // Permanent restart hint (M3): rendered while provider is still local, i.e. not tied to rembed
    const hint = page.getByTestId('embedding-restart-hint')
    await expect(hint).toBeVisible()
    await expect(hint).toHaveText(/重启服务后生效/)
  })

  test('E8 rembed 网络提醒条件显隐（§9 #12）', async ({ page }) => {
    await login(page, ADMIN)
    await openEmbedding(page)

    const provider = page.getByLabel('Embedding 提供方')
    // local (default): no network reminder
    await expect(page.getByText(/首次启动需联网/)).toHaveCount(0)

    // select rembed → reminder appears; permanent restart hint stays (both visible)
    await provider.selectOption('rembed')
    await expect(page.getByTestId('rembed-net-hint')).toBeVisible()
    await expect(page.getByText(/首次启动需联网/)).toBeVisible()
    await expect(page.getByText(/重启服务后生效/)).toBeVisible()

    // back to local → reminder disappears (no save involved: purely conditional rendering)
    await provider.selectOption('local')
    await expect(page.getByText(/首次启动需联网/)).toHaveCount(0)
  })

  test('E9 保存合法值：成功 toast 含重启文案 + GET 回读（§9 #9）', async ({ page }) => {
    await login(page, ADMIN)
    await openEmbedding(page)
    const h = await authHeaders(page)
    const model = 'intfloat/multilingual-e5-small'
    try {
      // Legal values only: provider stays local (rembed would download a model on restart)
      await page.getByLabel('Embedding 提供方').selectOption('local')
      await page.getByLabel('Embedding 模型').fill(model)
      // Scoped to the Embedding group: the sense-interval card (D9) added a second save
      // button to the same page, so a page-wide name match is now ambiguous.
      await page.getByRole('group', { name: 'Embedding' }).getByRole('button', { name: '保存' }).click()

      // Success toast carries the restart wording (M2 explicit save)
      await expectToast(page, /重启服务后生效/)

      // Read back through the API: both keys persisted with the saved values
      const providerRow = await getSetting(page, 'llm.embed_provider')
      expect(providerRow?.value).toBe('local')
      const modelRow = await getSetting(page, 'llm.embed_model')
      expect(modelRow?.value).toBe(model)
      expect(modelRow?.set).toBe(true)

      // Reload the page: the card maps the persisted values back into the controls
      await openEmbedding(page)
      await expect(page.getByLabel('Embedding 提供方')).toHaveValue('local')
      await expect(page.getByLabel('Embedding 模型')).toHaveValue(model)
    } finally {
      // Restore the shared e2e db to defaults (empty value = delete the key)
      await page.request.put('/api/settings', { headers: h, data: { key: 'llm.embed_provider', value: '' } })
      await page.request.put('/api/settings', { headers: h, data: { key: 'llm.embed_model', value: '' } })
    }
  })

  test('E10 API 直发非法 provider → 400 EMBED_PROVIDER_INVALID（§9 #10）', async ({ page }) => {
    await login(page, ADMIN) // PUT /settings is admin-gated; validation runs after that check
    const resp = await page.request.put('/api/settings', {
      headers: await authHeaders(page),
      data: { key: 'llm.embed_provider', value: 'foo' },
    })
    expect(resp.status()).toBe(400)
    const body = await resp.json()
    expect(body.code).toBe('EMBED_PROVIDER_INVALID')

    // Rejected write left no trace: provider is not "foo" (unset or local)
    const row = await getSetting(page, 'llm.embed_provider')
    expect(row?.value ?? 'local').not.toBe('foo')
  })

  test('E11 非 admin 保存 → PERM_DENIED toast', async ({ page }) => {
    await login(page, PM) // pm has feature:read → settings.general visible, but is not admin
    await openEmbedding(page)
    await expect(page.getByRole('group', { name: 'Embedding' })).toBeVisible()

    await page.getByRole('group', { name: 'Embedding' }).getByRole('button', { name: '保存' }).click()

    // 403 PERM_DENIED funnels through the coded-toast channel (err.PERM_DENIED copy + data-code)
    await expectToast(page, /无权限/)
    await expect(page.locator('[data-code="PERM_DENIED"]')).toBeVisible()
  })
})
