import { beforeEach, describe, expect, it, vi } from 'vitest'

const mocks = vi.hoisted(() => ({ get: vi.fn(), put: vi.fn() }))
vi.mock('../http', () => ({ api: mocks }))

import {
  getExecGovConfig,
  putExecGovConfig,
  listExecGovRuns,
  getExecGovEvents,
  type ExecGovConfig,
} from '../execgov'

beforeEach(() => {
  vi.clearAllMocks()
  mocks.get.mockResolvedValue({ data: { runs: [], total: 0, events: [], status: '', termination_reason: '' } })
  mocks.put.mockResolvedValue({ data: { ok: true } })
})

describe('execution governance api client', () => {
  it('gets policies from the execgov policies endpoint', async () => {
    await getExecGovConfig()
    expect(mocks.get.mock.calls[0]).toEqual(['/execgov/policies'])
  })

  it('puts the full config to the execgov policies endpoint', async () => {
    const config: ExecGovConfig = {
      version: 1,
      policies: {
        'agent.run': { wall_clock_seconds: 14400, idle_timeout_seconds: 900, grace_period_seconds: 30 },
      },
    }
    await putExecGovConfig(config)
    expect(mocks.put.mock.calls[0]).toEqual(['/execgov/policies', config])
  })

  it('lists runs and fetches events with optional filters', async () => {
    const runs = await listExecGovRuns({ kind: 'agent.run', limit: 20 })
    expect(mocks.get.mock.calls[0]).toEqual(['/execgov/runs', { params: { kind: 'agent.run', limit: 20 } }])
    expect(runs.runs).toEqual([])
    expect(runs.total).toBe(0)

    const events = await getExecGovEvents(7, 12, 50)
    expect(mocks.get.mock.calls[1]).toEqual(['/execgov/runs/7/events', { params: { after: 12, limit: 50 } }])
    expect(events.events).toEqual([])
    expect(events.status).toBe('')
    expect(events.termination_reason).toBe('')
  })
})
