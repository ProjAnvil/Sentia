// @vitest-environment jsdom
// useDesignRegistry.spec.ts — the additive read plane that merges DS keys and the five-state
// lifecycle enum into the four list pages. Registry status wins; a failed read degrades to the
// row's legacy literal so no row ever disappears because of an auxiliary request.
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { defineComponent } from 'vue'

vi.mock('../../../api/http', () => ({ api: { get: vi.fn() } }))

import { api } from '../../../api/http'
import { useDesignRegistry } from '../useDesignRegistry'

const apiGet = api.get as unknown as ReturnType<typeof vi.fn>

function makeRegistry(kind: 'api' | 'cache' | 'enum' | 'db') {
  let registry!: ReturnType<typeof useDesignRegistry>
  mount(defineComponent({ setup() { registry = useDesignRegistry(kind); return () => null } }))
  return registry
}

const ROW = {
  id: 1, design_id: 'DS0007', kind: 'db', ref_id: 42,
  status: 'in_review', source: 'ai', created_at: '', updated_at: '',
}

beforeEach(() => {
  vi.clearAllMocks()
  apiGet.mockResolvedValue({ data: [] })
})

describe('useDesignRegistry', () => {
  it('fetches /design/registry?kind= once on setup and indexes rows by source id', async () => {
    apiGet.mockResolvedValue({ data: [ROW] })
    const r = makeRegistry('db')
    await flushPromises()
    expect(apiGet).toHaveBeenCalledWith('/design/registry', { params: { kind: 'db' }, _silent: true })
    expect(r.metaOf(42)?.design_id).toBe('DS0007')
    expect(r.metaOf(42)?.status).toBe('in_review')
    expect(r.metaOf(99)).toBeUndefined()
  })

  it('prefers the registry status over the legacy row literal', async () => {
    apiGet.mockResolvedValue({ data: [ROW] })
    const r = makeRegistry('db')
    await flushPromises()
    expect(r.statusOf(42, 'confirmed')).toBe('in_review')
  })

  it('normalizes the legacy literal when the registry has no row for that id', async () => {
    const r = makeRegistry('cache')
    await flushPromises()
    expect(r.statusOf(42, 'draft')).toBe('draft')
    expect(r.statusOf(42, 'confirmed')).toBe('human_confirmed')
    expect(r.statusOf(42)).toBe('human_confirmed')
  })

  it('a failed read leaves rows empty and keeps the legacy fallback usable', async () => {
    apiGet.mockRejectedValue(new Error('offline'))
    const r = makeRegistry('enum')
    await flushPromises()
    expect(r.rows.value).toEqual([])
    expect(r.error.value).toBe('registry')
    expect(r.metaOf(42)).toBeUndefined()
    expect(r.statusOf(42, 'draft')).toBe('draft')
  })

  it('reload() re-reads and picks up newly issued DS keys', async () => {
    apiGet.mockResolvedValue({ data: [] })
    const r = makeRegistry('api')
    await flushPromises()
    expect(r.metaOf(42)).toBeUndefined()
    apiGet.mockResolvedValue({ data: [{ ...ROW, kind: 'api', ref_id: 42 }] })
    await r.reload()
    expect(r.metaOf(42)?.design_id).toBe('DS0007')
  })
})
