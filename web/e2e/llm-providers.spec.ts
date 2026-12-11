// Provider registry settings (2026-12-05 spec): admin creates one provider,
// selects it as global, binds one product function to it, and verifies that
// both choices survive a reload. The API readback checks persisted state, and
// the finally block restores the shared demo server to its pre-test state.
import { test, expect, type Page } from '@playwright/test'
import { login, ADMIN, authHeaders, unwrap } from './helpers'

interface ProviderState {
  providers: Array<{ id: string; name: string }>
  global_id: string
  bindings: Record<string, string>
}

async function providerState(page: Page): Promise<ProviderState> {
  return page.request.get('/api/llm-providers', { headers: await authHeaders(page) }).then(unwrap)
}

async function providerIdByName(page: Page, name: string): Promise<string | undefined> {
  const data = await providerState(page)
  return data.providers.find((p) => p.name === name)?.id
}

// The UI save is async: clicking Save returns before the POST, and the
// component's reload finish, so poll the API instead of reading once.
async function waitForProviderId(page: Page, name: string, timeout = 5000): Promise<string> {
  await expect.poll(async () => (await providerIdByName(page, name)) ?? '', { timeout }).not.toBe('')
  return (await providerIdByName(page, name)) as string
}

async function restoreProviderState(
  page: Page,
  name: string,
  initialGlobalId: string,
  initialSpecBinding: string,
  knownProviderId?: string,
) {
  const headers = await authHeaders(page)
  const providerId = knownProviderId ?? (await waitForProviderId(page, name).catch(() => undefined))

  // Delete/unbind before deleting the provider: the backend refuses to delete
  // a provider that is global or still has a feature binding.
  if (initialSpecBinding) {
    await page.request.put('/api/llm-providers/bindings/spec', {
      headers,
      data: { provider_id: initialSpecBinding },
    })
  } else {
    await page.request.delete('/api/llm-providers/bindings/spec', { headers })
  }
  if (initialGlobalId) {
    await page.request.put(`/api/llm-providers/${initialGlobalId}/global`, { headers })
  } else if (providerId) {
    // A fresh demo DB has no global provider; the test made this one global,
    // so clear that flag before deletion when the backend supports it.
    const cleared = await page.request.delete(`/api/llm-providers/${providerId}/global`, { headers })
    if (!cleared.ok()) {
      throw new Error(
        `cannot clear global provider (${cleared.status()}); ` +
        'DELETE /api/llm-providers/:id/global is required to restore an initially empty global',
      )
    }
  }
  if (providerId) {
    const deleted = await page.request.delete(`/api/llm-providers/${providerId}`, { headers })
    if (!deleted.ok()) throw new Error(`cannot delete provider ${providerId}: HTTP ${deleted.status()}`)
  }
}

test('admin manages providers, global selection, and feature binding', async ({ page }) => {
  await login(page, ADMIN)
  const name = `e2e-provider-${Date.now()}`
  const initial = await providerState(page)
  const initialGlobalId = initial.global_id || ''
  const initialSpecBinding = initial.bindings.spec || ''
  let providerId: string | undefined

  try {
    await page.goto('/settings/integrations')
    await expect(page.getByTestId('provider-manager')).toBeVisible()
    await page.getByTestId('provider-add').click()

    const form = page.getByTestId('provider-form')
    await form.getByLabel('名称').fill(name)
    // Stub endpoint: no accidental outbound call from this test.
    await form.getByLabel('端点地址').fill('http://127.0.0.1:1/v1')
    await form.getByLabel('API Key').fill('sk-e2e-provider')
    await form.getByLabel('模型').fill('gpt-4o-mini')
    await form.getByRole('button', { name: '保存' }).click()

    // The provider name can also appear in binding rows, so never locate its
    // row by visible text. Read the API id back and use the stable testid.
    providerId = await waitForProviderId(page, name)
    await expect(page.getByTestId(`provider-row-${providerId}`)).toBeVisible()
    await page.getByLabel('全局服务').selectOption(providerId!)
    await page.getByLabel('Spec 生成的服务').selectOption(providerId!)

    await expect(page.getByTestId('binding-row-spec')).toContainText('独立绑定')

    const data = await providerState(page)
    const provider = data.providers.find((p: { id: string }) => p.id === providerId)
    expect(provider).toBeTruthy()
    expect(data.global_id).toBe(providerId)
    expect(data.bindings.spec).toBe(providerId)

    await page.reload()
    await expect(page.getByLabel('全局服务')).toHaveValue(providerId!)
    await expect(page.getByLabel('Spec 生成的服务')).toHaveValue(providerId!)
  } finally {
    await restoreProviderState(page, name, initialGlobalId, initialSpecBinding, providerId)
  }
})
