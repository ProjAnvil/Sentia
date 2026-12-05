// @vitest-environment jsdom
// Plugin API contract: async writes use 202 status shapes and list/catalog reads
// must carry page/size/q so very large markets and inventories stay paginated.
import { describe, expect, it, vi } from 'vitest'

vi.mock('../http', () => ({ api: { get: vi.fn(), post: vi.fn(), delete: vi.fn(), patch: vi.fn() } }))

import { api } from '../http'
import {
  addRegistry, getCatalog, installPlugin, listPluginSummaries, listPlugins, refreshRegistry,
} from '../plugins'

describe('plugin async API', () => {
  it('adds a registry without fetching its catalog', async () => {
    vi.mocked(api.post).mockResolvedValueOnce({ data: { id: 7, status: 'pending' } } as any)
    await addRegistry('market', 'https://example.test/market.git')
    expect(api.post).toHaveBeenCalledWith('/plugin-registries', {
      name: 'market', git_url: 'https://example.test/market.git',
    })
  })

  it('refreshes a registry asynchronously', async () => {
    vi.mocked(api.post).mockResolvedValueOnce({ data: { id: 7, status: 'pending' } } as any)
    await refreshRegistry(7)
    expect(api.post).toHaveBeenCalledWith('/plugin-registries/7/refresh')
  })

  it('installs a plugin asynchronously', async () => {
    vi.mocked(api.post).mockResolvedValueOnce({ data: { id: 9, status: 'pending' } } as any)
    await installPlugin({ name: 'alpha', registry_id: 7, source_type: 'market', rev: 'HEAD' })
    expect(api.post).toHaveBeenCalledWith('/plugins', {
      name: 'alpha', registry_id: 7, source_type: 'market', rev: 'HEAD',
    })
  })

  it('sends pagination and search params for installed plugins', async () => {
    vi.mocked(api.get).mockResolvedValueOnce({ data: { items: [], total: 0, page: 2, size: 20 } } as any)
    await listPlugins({ page: 2, size: 20, q: 'alpha', silent: true })
    expect(api.get).toHaveBeenCalledWith('/plugins', {
      params: { page: 2, size: 20, q: 'alpha' },
      _silent: true,
    })
  })

  it('sends pagination and search params for the marketplace catalog', async () => {
    vi.mocked(api.get).mockResolvedValueOnce({ data: { items: [], total: 0, page: 1, size: 50 } } as any)
    await getCatalog(7, { page: 1, size: 50, q: 'doc' })
    expect(api.get).toHaveBeenCalledWith('/plugin-registries/7/catalog', {
      params: { page: 1, size: 50, q: 'doc' },
    })
  })

  it('loads compact plugin summaries for marketplace badges', async () => {
    vi.mocked(api.get).mockResolvedValueOnce({ data: [] } as any)
    await listPluginSummaries()
    expect(api.get).toHaveBeenCalledWith('/plugin-summaries')
  })
})
