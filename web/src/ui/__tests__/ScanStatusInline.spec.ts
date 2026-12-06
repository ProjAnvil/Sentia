// @vitest-environment jsdom
// ScanStatusInline.spec.ts (SCV P1a Task 5 R1/M3): the retry-matrix and terminal-presentation
// rules of the inline scan status, pinned by mounting with fabricated RepoScanState values.
// Assertions ride the spec §5 selectors (repo-scan-* testids, data-state, data-code) — copy is
// only asserted where it is itself load-bearing (partialNote / badge lines / lockedWait).
import { describe, expect, it, vi, beforeEach } from 'vitest'
import { mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import zh from '../../i18n/zh-CN'
import type { RepoScanState } from '../useRepoScan'

vi.mock('../../api/http', () => ({ api: { get: vi.fn(), post: vi.fn() } }))

import ScanStatusInline from '../ScanStatusInline.vue'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })
const ID = 42

function mk(partial: Partial<RepoScanState>): RepoScanState {
  return {
    phase: 'done',
    force: false,
    own: true,
    hasProgress: false,
    stage: '',
    stages: [],
    degraded: [],
    result: null,
    errorCode: '',
    errorMessage: '',
    gaveUpPoll: false,
    waitCap: false,
    ...partial,
  }
}

function mountWith(state: RepoScanState) {
  return mount(ScanStatusInline, {
    props: { repoId: ID, state },
    global: { plugins: [i18n] },
  })
}

beforeEach(() => {
  vi.clearAllMocks()
})

describe('retry matrix (scv.error.code)', () => {
  it('SCV_ENV_INCOMPLETE: env link only, never a retry button', () => {
    const w = mountWith(mk({ errorCode: 'SCV_ENV_INCOMPLETE', errorMessage: 'uv missing' }))
    expect(w.find(`[data-testid="repo-scan-retry-env-${ID}"]`).exists()).toBe(true)
    expect(w.find(`[data-testid="repo-scan-retry-${ID}"]`).exists()).toBe(false)
    expect(w.find(`[data-testid="repo-scan-error-${ID}"]`).attributes('data-code')).toBe('SCV_ENV_INCOMPLETE')
    expect(w.text()).toContain(zh.scv.partialNote) // every scv.error presentation carries the note
  })

  it('SCV_VERSION_INCOMPATIBLE: env link plus a downweighted (btn-ghost) retry', () => {
    const w = mountWith(mk({ errorCode: 'SCV_VERSION_INCOMPATIBLE' }))
    expect(w.find(`[data-testid="repo-scan-retry-env-${ID}"]`).exists()).toBe(true)
    const retry = w.find(`[data-testid="repo-scan-retry-${ID}"]`)
    expect(retry.exists()).toBe(true)
    expect(retry.classes()).toContain('btn-ghost')
    expect(w.text()).toContain(zh.scv.partialNote)
  })

  it('SCV_RUN_LOCKED: lockedWait copy with no buttons at all', () => {
    const w = mountWith(mk({ phase: 'locked' }))
    expect(w.find(`[data-testid="repo-scan-status-${ID}"]`).attributes('data-state')).toBe('locked')
    expect(w.text()).toContain(zh.scv.lockedWait)
    expect(w.find(`[data-testid="repo-scan-retry-${ID}"]`).exists()).toBe(false)
    expect(w.find(`[data-testid="repo-scan-retry-force-${ID}"]`).exists()).toBe(false)
    expect(w.find(`[data-testid="repo-scan-retry-env-${ID}"]`).exists()).toBe(false)
    expect(w.find('[role="alert"]').exists()).toBe(false)
  })

  it('SCV_CANCELLED: info-level rerun — neutral color, cancelRerun label, partialNote', () => {
    const w = mountWith(mk({ errorCode: 'SCV_CANCELLED', errorMessage: 'service restarted' }))
    const line = w.find(`[data-testid="repo-scan-error-${ID}"] p`)
    expect(line.classes()).not.toContain('text-error') // info-level, not an error affordance
    const rerun = w.find(`[data-testid="repo-scan-retry-${ID}"]`)
    expect(rerun.text()).toBe(zh.scv.cancelRerun)
    expect(w.find(`[data-testid="repo-scan-retry-force-${ID}"]`).exists()).toBe(false)
    expect(w.text()).toContain(zh.scv.partialNote)
  })

  it('SCV_RUN_FAILED: primary retry on a role=alert text-error line', () => {
    const w = mountWith(mk({ errorCode: 'SCV_RUN_FAILED', errorMessage: 'engine crashed' }))
    const line = w.find(`[data-testid="repo-scan-error-${ID}"] p`)
    expect(line.classes()).toContain('text-error')
    expect(w.find(`[data-testid="repo-scan-error-${ID}"]`).attributes('role')).toBe('alert')
    const retry = w.find(`[data-testid="repo-scan-retry-${ID}"]`)
    expect(retry.exists()).toBe(true)
    expect(retry.classes()).toContain('btn-primary')
    expect(w.find(`[data-testid="repo-scan-retry-force-${ID}"]`).exists()).toBe(false)
  })

  it('SCV_TIMED_OUT: retry plus force rebuild', () => {
    const w = mountWith(mk({ errorCode: 'SCV_TIMED_OUT' }))
    expect(w.find(`[data-testid="repo-scan-retry-${ID}"]`).exists()).toBe(true)
    expect(w.find(`[data-testid="repo-scan-retry-force-${ID}"]`).exists()).toBe(true)
  })

  it('emits retry(force) / goEnv from the matrix buttons', async () => {
    const w = mountWith(mk({ errorCode: 'SCV_TIMED_OUT' }))
    await w.find(`[data-testid="repo-scan-retry-${ID}"]`).trigger('click')
    await w.find(`[data-testid="repo-scan-retry-force-${ID}"]`).trigger('click')
    expect(w.emitted('retry')).toEqual([[false], [true]])
    const w2 = mountWith(mk({ errorCode: 'SCV_ENV_INCOMPLETE' }))
    await w2.find(`[data-testid="repo-scan-retry-env-${ID}"]`).trigger('click')
    expect(w2.emitted('goEnv')).toHaveLength(1)
  })
})

describe('terminal presentation measure (spec §2)', () => {
  it('skipped: ghost badge + force ghost link, never an alert', () => {
    const w = mountWith(mk({ phase: 'skipped' }))
    expect(w.find(`[data-testid="repo-scan-status-${ID}"]`).attributes('data-state')).toBe('skipped')
    expect(w.find('[role="alert"]').exists()).toBe(false)
    expect(w.text()).toContain(zh.scv.badgeSkipped)
    expect(w.find(`[data-testid="repo-scan-retry-force-${ID}"]`).exists()).toBe(true)
  })

  it('available:false: muted engine note, zero warning surface', () => {
    const w = mountWith(mk({ result: { scv: { available: false } } }))
    expect(w.text()).toContain(zh.scv.degradedEngineNote)
    expect(w.find(`[data-testid="repo-scan-error-${ID}"]`).exists()).toBe(false)
    expect(w.text()).not.toContain(zh.scv.badgeDegraded)
  })

  it('degraded[] non-empty: warning badge collecting the raw reasons', () => {
    const w = mountWith(mk({ degraded: ['llm-unconfigured', 'graph-readonly'] }))
    expect(w.text()).toContain(zh.scv.badgeDegraded)
    const tip = w.find('.tooltip')
    expect(tip.attributes('data-tip')).toBe('llm-unconfigured；graph-readonly')
    expect(tip.find('.badge-warning').exists()).toBe(true)
  })
})

describe('running / locked inline (C1 presentation side)', () => {
  it('running with progress: data-state, stage pills, determinate i/n bar, no terminal artifacts', () => {
    const w = mountWith(mk({ phase: 'running', hasProgress: true, stages: ['cloning', 'indexing'], stage: 'indexing' }))
    expect(w.find(`[data-testid="repo-scan-status-${ID}"]`).attributes('data-state')).toBe('running')
    expect(w.find(`[data-testid="repo-scan-stage-${ID}-checking"]`).exists()).toBe(true)
    expect(w.find(`[data-testid="repo-scan-stage-${ID}-preparing"]`).exists()).toBe(true)
    expect(w.find('progress').attributes('value')).toBe('2') // determinate once progress data exists
    expect(w.find('progress').attributes('max')).toBe('4')
    // C1's visible symptom must be impossible: no done summary, no error block while running
    expect(w.text()).not.toContain(zh.scv.resultDoneAdopted)
    expect(w.find(`[data-testid="repo-scan-error-${ID}"]`).exists()).toBe(false)
    expect(w.find('[role="alert"]').exists()).toBe(false)
  })

  it('25min sync-await cap: neutral copy, still running, not an alert', () => {
    const w = mountWith(mk({ phase: 'running', waitCap: true }))
    expect(w.text()).toContain(zh.scv.syncWaitCap)
    expect(w.find(`[data-testid="repo-scan-status-${ID}"]`).attributes('data-state')).toBe('running')
    expect(w.find('[role="alert"]').exists()).toBe(false)
    expect(w.find('[data-testid="repo-scan-error-${ID}"]').exists()).toBe(false)
  })
})

// Unified interaction: the Repos list rows are read-only. Retries and force rebuild
// move to the bulk toolbar, so the list passes :actions="false".
describe('read-only mode (actions=false)', () => {
  function mountReadOnly(state: RepoScanState) {
    return mount(ScanStatusInline, {
      props: { repoId: ID, state, actions: false },
      global: { plugins: [i18n] },
    })
  }

  it('hides every retry / go-env / force button but keeps the status text', () => {
    const cases = [
      mk({ phase: 'skipped' }),
      mk({ phase: 'done', errorCode: 'SCV_ENV_INCOMPLETE' }),
      mk({ phase: 'failed', errorCode: 'SCV_RUN_FAILED' }),
    ]
    for (const state of cases) {
      const w = mountReadOnly(state)
      expect(w.find(`[data-testid="repo-scan-status-${ID}"]`).exists(), 'status still renders').toBe(true)
      expect(w.find(`[data-testid="repo-scan-retry-${ID}"]`).exists()).toBe(false)
      expect(w.find(`[data-testid="repo-scan-retry-force-${ID}"]`).exists()).toBe(false)
      expect(w.find(`[data-testid="repo-scan-retry-env-${ID}"]`).exists()).toBe(false)
    }
  })

  it('default actions=true keeps the retry affordances (other consumers unchanged)', () => {
    const w = mountWith(mk({ phase: 'failed', errorCode: 'SCV_RUN_FAILED' }))
    expect(w.find(`[data-testid="repo-scan-retry-${ID}"]`).exists()).toBe(true)
  })
})
