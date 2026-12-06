// @vitest-environment jsdom
// EmbeddingCard.download.spec.ts: Settings → Knowledge Base Embedding card download slot (design-auto-
// perception D9, Task 9) — the background rembed model fetch is polled via GET
// /settings/embed-model (modeldownload.go: ALWAYS 200, idle synthesized): mount adopts a
// running download and keeps polling (a page revisit must show it); a save of the embed keys
// adopts the slot immediately and polls on the 2s cadence; downloading renders role=status
// aria-live=polite with a determinate percent bar when the server reports a total and an
// indeterminate bar + bytes-so-far when not; done toasts success and renders the ready state;
// a genuine failure renders the raw slot error + a Retry button whose re-PUT of the same
// embed keys restarts the download (the failed target is never the active embedder, so the
// settings path re-triggers); the provider-switch-away discard ("loaded but discarded",
// T8 review) renders a benign info notice with no error styling and no retry. Polling stops
// at terminal states and on unmount (disposed sentinel, useRepoScan precedent), survives
// transient GET failures, and a settled failed slot gets exactly one verification follow-up
// (the server-side runner may chain to a newer target milliseconds after settling).
import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import zh from '../../../i18n/zh-CN'

vi.mock('../../../api/http', async () => {
  const { createI18n: create } = await import('vue-i18n')
  const dict = (await import('../../../i18n/zh-CN')).default
  // Same shape as the real errText: err.<CODE> dictionary hit wins, else backend error, else message
  const i18n = create({ legacy: false, locale: 'zh-CN', messages: { 'zh-CN': dict } })
  return {
    api: { get: vi.fn(), put: vi.fn(), post: vi.fn() },
    errMsg: (e: any) => {
      const code = e?.response?.data?.code || e?.code
      if (code) {
        const s = i18n.global.t(`err.${code}`)
        if (s !== `err.${code}`) return s
      }
      return e?.response?.data?.error || e?.message || 'api error'
    },
  }
})

import EmbeddingCard from '../EmbeddingCard.vue'
import { api } from '../../../api/http'
import { toasts } from '../../../ui/feedback'

const i18n = createI18n({ legacy: false, locale: 'zh-CN', messages: { 'zh-CN': zh } })

// GET /api/settings rows (sibling cards keep rendering; the embed slot has its own endpoint)
const SETTINGS_ROWS = [
  { key: 'llm.embed_provider', value: '' },
  { key: 'llm.embed_model', value: '' },
]

// The mutable embed-model slot served by GET /settings/embed-model; the test flips it between
// poll ticks the way the background download would (modeldownload.go serves slot copies).
let slot: Record<string, any>

function mountGeneral() {
  return mount(EmbeddingCard, { global: { plugins: [i18n] } })
}

function apiGetMock() {
  ;(api.get as ReturnType<typeof vi.fn>).mockImplementation((url: string) => {
    if (url === '/settings/embed-model') return Promise.resolve({ data: slot })
    return Promise.resolve({ data: SETTINGS_ROWS })
  })
}

const embedGets = () =>
  (api.get as ReturnType<typeof vi.fn>).mock.calls.filter((c: any[]) => c[0] === '/settings/embed-model')

beforeEach(() => {
  vi.clearAllMocks()
  toasts.splice(0, toasts.length)
  localStorage.clear()
  slot = { state: 'idle', model: '', bytes: 0 }
  apiGetMock()
  ;(api.put as ReturnType<typeof vi.fn>).mockResolvedValue({ data: {} })
})

describe('EmbeddingCard embed model download slot (D9)', () => {
  beforeEach(() => {
    vi.useFakeTimers()
  })
  afterEach(() => {
    vi.useRealTimers()
  })
  const tick = (ms: number) => vi.advanceTimersByTimeAsync(ms)

  it('mount adopts a running download: determinate bar (total known) shows percent + human bytes and role=status aria-live=polite; the 2s cadence keeps updating', async () => {
    slot = { state: 'downloading', model: 'BAAI/bge-m3', bytes: 2048, total: 5120, percent: 40 }
    const w = mountGeneral()
    await tick(0)
    expect(embedGets()).toHaveLength(1) // mount-time adopt GET

    const prog = w.find('[data-testid="embed-model-progress"]')
    expect(prog.exists()).toBe(true)
    expect(prog.attributes('role')).toBe('status')
    expect(prog.attributes('aria-live')).toBe('polite')
    expect(prog.text()).toContain('BAAI/bge-m3')
    expect(prog.text()).toContain('40%')
    expect(prog.text()).toContain('2.0 KB')
    expect(prog.text()).toContain('5.0 KB')
    const bar = prog.find('progress')
    expect(bar.attributes('value')).toBe('2048') // determinate: value + max bound
    expect(bar.attributes('max')).toBe('5120')

    slot = { state: 'downloading', model: 'BAAI/bge-m3', bytes: 4096, total: 5120, percent: 80 }
    await tick(2000)
    expect(embedGets()).toHaveLength(2) // cadence poll
    expect(w.find('[data-testid="embed-model-progress"]').text()).toContain('80%')
  })

  it('downloading without a total: indeterminate bar (no value) + bytes-so-far', async () => {
    slot = { state: 'downloading', model: 'BAAI/bge-m3', bytes: 4096 }
    const w = mountGeneral()
    await tick(0)

    const prog = w.find('[data-testid="embed-model-progress"]')
    expect(prog.exists()).toBe(true)
    expect(prog.text()).toContain('4.0 KB')
    expect(prog.text()).not.toContain('%') // no percent without a total
    const bar = prog.find('progress')
    expect(bar.attributes('value')).toBeUndefined() // indeterminate
    expect(bar.attributes('max')).toBeUndefined()
  })

  it('done reached via polling: success toast + ready state, polling stops; a done slot adopted at mount renders the state without a toast', async () => {
    slot = { state: 'downloading', model: 'BAAI/bge-m3', bytes: 5120, total: 5120, percent: 100 }
    const w = mountGeneral()
    await tick(0)

    slot = { state: 'done', model: 'BAAI/bge-m3', bytes: 5120, total: 5120 }
    await tick(2000)
    expect(embedGets()).toHaveLength(2) // terminal reached: polling stopped
    expect(toasts.some((x) => x.type === 'success' && x.msg === zh.settings.embedModel.doneToast)).toBe(true)
    const done = w.find('[data-testid="embed-model-done"]')
    expect(done.exists()).toBe(true)
    expect(done.attributes('role')).toBe('status')
    expect(done.text()).toContain(zh.settings.embedModel.done.replace('{model}', 'BAAI/bge-m3'))

    await tick(6000)
    expect(embedGets()).toHaveLength(2) // still terminal: no revival

    // Mount-adopt of an already-done slot: the ready state shows, but nothing just completed
    // for THIS page view — no toast
    toasts.splice(0, toasts.length)
    const w2 = mountGeneral()
    await tick(0)
    expect(w2.find('[data-testid="embed-model-done"]').exists()).toBe(true)
    expect(toasts).toHaveLength(0)
    await tick(6000)
    expect(embedGets()).toHaveLength(3) // only the adopt GET; no polling for a done slot
  })

  it('genuine failure: role=alert error block carries the raw slot error + Retry; retry re-PUTs both embed keys in order and resumes polling', async () => {
    // The card reflects the failed attempt's intent: settings rows carry rembed + the model,
    // so the retry re-PUTs exactly those values
    ;(api.get as ReturnType<typeof vi.fn>).mockImplementation((url: string) => {
      if (url === '/settings/embed-model') return Promise.resolve({ data: slot })
      return Promise.resolve({
        data: [
          { key: 'llm.embed_provider', value: 'rembed' },
          { key: 'llm.embed_model', value: 'BAAI/bge-m3' },
        ],
      })
    })
    slot = {
      state: 'failed', model: 'BAAI/bge-m3', bytes: 1024,
      error: { code: 'EMBED_MODEL_DOWNLOAD_FAILED', message: 'download "BAAI/bge-m3": dial tcp: network unreachable' },
    }
    const w = mountGeneral()
    await tick(0)

    const failed = w.find('[data-testid="embed-model-failed"]')
    expect(failed.exists()).toBe(true)
    expect(failed.attributes('role')).toBe('alert')
    expect(failed.classes()).toContain('alert-error')
    expect(failed.text()).toContain(zh.settings.embedModel.failedTitle)
    expect(failed.text()).toContain('dial tcp: network unreachable')
    const retry = failed.find('[data-testid="embed-model-retry"]')
    expect(retry.exists()).toBe(true)
    expect(retry.text()).toBe(zh.settings.embedModel.retry)
    expect(toasts.some((x) => x.type === 'error')).toBe(false) // async outcome, no interceptor toast

    // Retry re-triggers through the settings path: the failed target never became the active
    // embedder, so maybeStartEmbedModelDownload starts it again on the embed-key PUTs
    slot = { state: 'downloading', model: 'BAAI/bge-m3', bytes: 0, total: 5120 }
    await retry.trigger('click')
    await tick(0)
    expect(api.put).toHaveBeenCalledTimes(2)
    expect(api.put).toHaveBeenNthCalledWith(1, '/settings', { key: 'llm.embed_provider', value: 'rembed' })
    expect(api.put).toHaveBeenNthCalledWith(2, '/settings', { key: 'llm.embed_model', value: 'BAAI/bge-m3' })
    expect(embedGets()).toHaveLength(2) // immediate adopt after the retry PUTs
    expect(w.find('[data-testid="embed-model-progress"]').exists()).toBe(true)
    expect(w.find('[data-testid="embed-model-failed"]').exists()).toBe(false)

    slot = { state: 'done', model: 'BAAI/bge-m3', bytes: 5120, total: 5120 }
    await tick(2000)
    expect(embedGets()).toHaveLength(3) // cadence poll after the retry
    expect(toasts.some((x) => x.type === 'success' && x.msg === zh.settings.embedModel.doneToast)).toBe(true)
  })

  it('discarded-style failure (provider switched away mid-download): benign info notice, no error styling, no retry, no error toast', async () => {
    slot = {
      state: 'failed', model: 'BAAI/bge-m3', bytes: 4096, total: 5120,
      error: {
        code: 'EMBED_MODEL_DOWNLOAD_FAILED',
        message: 'model "BAAI/bge-m3" loaded but discarded: the embed settings changed (llm.embed_provider left rembed or the model ref moved) while the download was running',
      },
    }
    const w = mountGeneral()
    await tick(0)

    expect(w.find('[data-testid="embed-model-failed"]').exists()).toBe(false)
    const notice = w.find('[data-testid="embed-model-discarded"]')
    expect(notice.exists()).toBe(true)
    expect(notice.classes()).toContain('alert-info')
    expect(notice.classes()).not.toContain('alert-error')
    expect(notice.text()).toBe(zh.settings.embedModel.discarded)
    expect(w.find('[data-testid="embed-model-retry"]').exists()).toBe(false)
    expect(toasts.some((x) => x.type === 'error')).toBe(false)

    // One verification follow-up fires (a chained runner may have replaced the slot), then the
    // unchanged settled slot rests for good
    await tick(2000)
    expect(embedGets()).toHaveLength(2)
    await tick(6000)
    expect(embedGets()).toHaveLength(2)
  })

  it('saving the embed keys adopts the slot immediately and polls while it runs; an idle answer (nothing to download) rests silently', async () => {
    slot = { state: 'idle', model: '' }
    const w = mountGeneral()
    await tick(0)

    await w.find('select[data-testid="embed-provider"]').setValue('rembed')
    await w.find('input[data-testid="embed-model"]').setValue('BAAI/bge-m3')
    slot = { state: 'downloading', model: 'BAAI/bge-m3', bytes: 0 }
    await w.find('[data-testid="embedding-save"]').trigger('click')
    await tick(0)

    expect(api.put).toHaveBeenCalledTimes(2)
    expect(embedGets()).toHaveLength(2) // mount adopt + the immediate post-save adopt
    expect(w.find('[data-testid="embed-model-progress"]').text()).toContain('BAAI/bge-m3')

    slot = { state: 'downloading', model: 'BAAI/bge-m3', bytes: 1024, total: 2048 }
    await tick(2000)
    expect(embedGets()).toHaveLength(3)
    expect(w.find('[data-testid="embed-model-progress"]').text()).toContain('50%')

    // Settle w1's poller terminally before the second page view, so only w2's GETs count below
    slot = { state: 'done', model: 'BAAI/bge-m3', bytes: 2048, total: 2048 }
    await tick(2000)
    expect(embedGets()).toHaveLength(4)

    // Nothing to download (provider stays local on a fresh page): the adopt GET answers idle,
    // shows no UI and schedules nothing
    slot = { state: 'idle', model: '' }
    const w2 = mountGeneral()
    await tick(0)
    await w2.find('[data-testid="embedding-save"]').trigger('click')
    await tick(0)
    expect(embedGets()).toHaveLength(6) // w2 mount adopt + post-save adopt, both idle
    expect(w2.find('[data-testid="embed-model-progress"]').exists()).toBe(false)
    await tick(6000)
    expect(embedGets()).toHaveLength(6)
  })

  it('transient poll GET failures keep the cadence silently until the terminal state', async () => {
    slot = { state: 'downloading', model: 'BAAI/bge-m3', bytes: 10 }
    const w = mountGeneral()
    await tick(0)

    ;(api.get as ReturnType<typeof vi.fn>).mockImplementation((url: string) => {
      if (url === '/settings/embed-model') {
        // The first cadence poll (2nd GET overall) flakes; the next one lands done
        if (embedGets().length === 2) return Promise.reject(new Error('network flake'))
        slot = { state: 'done', model: 'BAAI/bge-m3', bytes: 5120, total: 5120 }
        return Promise.resolve({ data: slot })
      }
      return Promise.resolve({ data: SETTINGS_ROWS })
    })
    await tick(2000) // first cadence poll fails
    expect(w.find('[data-testid="embed-model-progress"]').exists()).toBe(true) // still running, no error UI
    await tick(2000) // second cadence poll lands done
    expect(embedGets()).toHaveLength(3)
    expect(toasts.some((x) => x.type === 'success' && x.msg === zh.settings.embedModel.doneToast)).toBe(true)
  })

  it('unmounting the page stops the poller (disposed sentinel)', async () => {
    slot = { state: 'downloading', model: 'BAAI/bge-m3', bytes: 0, total: 5120 }
    const w = mountGeneral()
    await tick(0)
    slot = { state: 'downloading', model: 'BAAI/bge-m3', bytes: 2048, total: 5120 }
    await tick(2000)
    expect(embedGets()).toHaveLength(2)

    w.unmount()
    await tick(10000)
    expect(embedGets()).toHaveLength(2) // no further polls after the sentinel flipped
  })
})
