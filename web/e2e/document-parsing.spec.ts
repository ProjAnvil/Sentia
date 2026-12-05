// Document parsing settings (2026-12-05 spec): admin configures per-format
// parser, image reading, and the vision provider selected from the registry.
// The test seeds one provider through the provider API, drives the real UI,
// reads back the saved policy, then restores all state to avoid cross-test
// pollution on the shared demo server.
import { test, expect, type Page } from '@playwright/test'
import { login, ADMIN, authHeaders, expectToast, unwrap } from './helpers'

async function getParserConfig(page: Page) {
  return page.request.get('/api/parser-config', { headers: await authHeaders(page) }).then(unwrap)
}

async function createProvider(page: Page, name: string) {
  return page.request.post('/api/llm-providers', {
    headers: await authHeaders(page),
    data: {
      name,
      base_url: 'https://api.openai.com/v1',
      key: 'sk-e2e-document-parsing',
      model: 'gpt-4o-mini',
    },
  }).then(unwrap)
}

test.describe('设置 · 文档解析', () => {
  test('管理员配置 PDF 解析器、图片阅读与视觉模型并回读', async ({ page }) => {
    await login(page, ADMIN)
    const suffix = Date.now()
    const provider = await createProvider(page, `doc-parsing-${suffix}`)
    const providerId = provider.id as string
    try {
      await page.goto('/settings/document-parsing')
      await expect(page.getByRole('heading', { name: '文档解析' })).toBeVisible()
      await expect(page.getByRole('link', { name: '文档解析' })).toBeVisible()

      await page.getByLabel('pdf 的解析器').selectOption('py-markitdown')
      // Select the provider while image reading is still on. Disabling image
      // reading also disables this select.
      await page.getByLabel('pdf 的视觉模型').selectOption(providerId)
      await page.getByLabel('pdf 的图片阅读').uncheck()
      await page.getByRole('button', { name: '保存' }).click()
      await expectToast(page, /文档解析设置已保存/)

      const cfg = await getParserConfig(page)
      expect(cfg.config.formats.pdf.engine).toBe('py-markitdown')
      expect(cfg.config.formats.pdf.image_read).toBe(false)
      expect(cfg.config.formats.pdf.vision_provider_id).toBe(providerId)
      expect(cfg.config.formats.docx.engine).toBe('go-builtin')
      expect(cfg.models.some((m: { id: string; vision: boolean }) => m.id === providerId && m.vision)).toBe(true)

      // Reload: values persist and the save button is clean again.
      await page.reload()
      await expect(page.getByLabel('pdf 的解析器')).toHaveValue('py-markitdown')
      await expect(page.getByLabel('pdf 的图片阅读')).not.toBeChecked()
    } finally {
      const clean = await getParserConfig(page)
      clean.config.formats = Object.fromEntries(
        Object.keys(clean.config.formats).map((name) => [
          name,
          { engine: 'go-builtin', image_read: !['txt', 'md'].includes(name), vision_provider_id: '' },
        ]),
      )
      clean.config.vision_models = {}
      await page.request.put('/api/parser-config', { headers: await authHeaders(page), data: clean.config })
      await page.request.delete(`/api/llm-providers/${providerId}`, { headers: await authHeaders(page) })
    }
  })

  test('设置页对管理员可见并展示保存按钮', async ({ page }) => {
    await login(page, ADMIN)
    await page.goto('/settings/document-parsing')
    await expect(page.getByRole('heading', { name: '文档解析' })).toBeVisible()
    await expect(page.getByRole('button', { name: '保存' })).toBeVisible()
  })
})
