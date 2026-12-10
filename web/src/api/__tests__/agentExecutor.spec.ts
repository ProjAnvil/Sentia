import { beforeEach, describe, expect, it, vi } from 'vitest'

const mocks = vi.hoisted(() => ({ get: vi.fn(), put: vi.fn() }))
vi.mock('../http', () => ({ api: mocks }))

import {
  getAgentExecutor,
  putAgentExecutor,
  getProjectAgentExecutor,
  putProjectAgentExecutor,
  type AgentExecutorView,
} from '../agentExecutor'

const view: AgentExecutorView = {
  value: 'woca',
  default: 'woca',
  options: ['woca', 'claude'],
  can_edit: true,
}

beforeEach(() => {
  vi.clearAllMocks()
  mocks.get.mockResolvedValue({ data: view })
  mocks.put.mockResolvedValue({ data: { ok: true } })
})

describe('agent executor api client', () => {
  it('reads and writes the system default', async () => {
    const got = await getAgentExecutor()
    expect(mocks.get.mock.calls[0]).toEqual(['/agent/executor'])
    expect(got.value).toBe('woca')

    await putAgentExecutor('claude')
    expect(mocks.put.mock.calls[0]).toEqual(['/agent/executor', { value: 'claude' }])
  })

  it('reads and writes a project override', async () => {
    await getProjectAgentExecutor(7)
    expect(mocks.get.mock.calls[0]).toEqual(['/projects/7/agent-executor'])

    await putProjectAgentExecutor(7, '')
    expect(mocks.put.mock.calls[0]).toEqual(['/projects/7/agent-executor', { value: '' }])
  })

  it('propagates the server view including can_edit', async () => {
    const got = await getAgentExecutor()
    expect(got.can_edit).toBe(true)
    expect(got.options).toEqual(['woca', 'claude'])
  })
})
