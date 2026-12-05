import { beforeEach, describe, expect, it, vi } from 'vitest'

const mocks = vi.hoisted(() => ({ get: vi.fn(), put: vi.fn() }))
vi.mock('./http', () => ({ api: mocks }))

import { getParserConfig, putParserConfig, type ParserConfigPayload } from './parserConfig'

beforeEach(() => {
  vi.clearAllMocks()
  mocks.get.mockResolvedValue({ data: {} })
  mocks.put.mockResolvedValue({ data: { ok: true } })
})

describe('parser config api client', () => {
  it('gets the policy, provider catalog and engines from one endpoint', async () => {
    await getParserConfig()
    expect(mocks.get.mock.calls[0]).toEqual(['/parser-config'])
  })

  it('puts only the config object with vision provider ids', async () => {
    const payload: ParserConfigPayload = {
      config: {
        version: 1,
        formats: { pdf: { engine: 'go-builtin', image_read: true, vision_provider_id: 'p1' } },
        fallback: ['go-builtin'],
        vision_models: { p1: true },
      },
      models: [{
        id: 'p1', name: 'OpenAI / gpt-4o', provider_name: 'OpenAI', model_name: 'gpt-4o',
        vision: true, vision_detected: true, vision_override: false,
      }],
      engines: [],
    }
    await putParserConfig(payload)
    expect(mocks.put.mock.calls[0]).toEqual(['/parser-config', payload.config])
  })
})
