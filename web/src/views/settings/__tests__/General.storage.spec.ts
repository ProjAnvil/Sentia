// @vitest-environment jsdom
// General.storage.spec.ts: Settings → General Data directory card (design-auto-perception D7,
// Task 6) — the current path renders read-only with the stored storage.dataDir value (empty →
// follow-the-startup-root copy); storage.dataDirLocked=true (startup --data/SENTIA_DATA override)
// drops the Modify button and shows the explanation copy instead; otherwise the Modify ("xiugai")
// button opens the
// wizard modal (AppModal) whose confirm POSTs /settings/storage/migrate _silent — 400
// STORAGE_DATADIR_INVALID and 409 CONFLICT surface inline via errMsg (the real errText
// data-code channel, same mock shape as General.embedding.spec) — then polls
// GET /settings/storage/migration every 2s until terminal: running renders the determinate
// moved/total + human bytes line, done toasts + closes the modal + reloads the card from a
// fresh GET /settings, failed keeps the modal open with the raw error + fresh-target hint,
// and idle-after-accept (server restart) degrades to the lost-state copy. Polling stops on
// unmount (disposed sentinel, useRepoScan precedent) and survives transient GET failures.
import { describe, expect, it, vi, beforeEach, afterEach, beforeAll } from 'vitest'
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

import General from '../General.vue'
import AppModal from '../../../ui/AppModal.vue'
import { api } from '../../../api/http'
import { toasts } from '../../../ui/feedback'

const i18n = createI18n({ legacy: false, locale: 'zh-CN', messages: { 'zh-CN': zh } })

// jsdom does not implement the modal methods; keep the REAL AppModal running (ReposModal.spec pattern)
beforeAll(() => {
  HTMLDialogElement.prototype.showModal = function (this: HTMLDialogElement) {
    this.setAttribute('open', '')
  }
  HTMLDialogElement.prototype.close = function (this: HTMLDialogElement) {
    this.removeAttribute('open')
  }
})

// GET /api/settings rows: embedding keys (sibling card) + the D7 storage pair. The locked row
// is the derived flag appended by handleListSettings; older mocks without it must still work.
function settingsRows(opts: { dataDir?: string; locked?: string } = {}) {
  return [
    { key: 'llm.embed_provider', value: '' },
    { key: 'llm.embed_model', value: '' },
    { key: 'storage.dataDir', value: opts.dataDir ?? '' },
    { key: 'storage.dataDirLocked', value: opts.locked ?? 'false' },
  ]
}

// The mutable migration slot served by GET /settings/storage/migration (server keeps one per
// process; the test flips it between poll ticks the way the background move would).
let mig: Record<string, any>
let settings: Record<string, string>

function mountGeneral() {
  return mount(General, { global: { plugins: [i18n] } })
}

function apiGetMock() {
  ;(api.get as ReturnType<typeof vi.fn>).mockImplementation((url: string) => {
    if (url === '/settings/storage/migration') return Promise.resolve({ data: mig })
    return Promise.resolve({ data: settingsRows(settings) })
  })
}

beforeEach(() => {
  vi.clearAllMocks()
  toasts.splice(0, toasts.length)
  localStorage.clear()
  mig = { state: 'idle', moved: 0, total: 0, bytes: 0 }
  settings = {}
  apiGetMock()
  ;(api.post as ReturnType<typeof vi.fn>).mockResolvedValue({ data: {} })
  ;(api.put as ReturnType<typeof vi.fn>).mockResolvedValue({ data: {} })
})

describe('General.vue Data directory card (render states)', () => {
  it('unlocked: shows the stored absolute path read-only plus the Modify button, no locked note', async () => {
    settings = { dataDir: '/srv/sentia-data' }
    const w = mountGeneral()
    // Wait on the loaded value itself: the path slot renders (with the placeholder) before GET settles
    await vi.waitFor(() => expect(w.find('[data-testid="datadir-path"]').text()).toBe('/srv/sentia-data'))

    expect(w.find('[data-testid="datadir-modify"]').exists()).toBe(true)
    expect(w.find('[data-testid="datadir-locked-note"]').exists()).toBe(false)
    // The card carries its legend + hint copy from the dictionary
    expect(w.text()).toContain(zh.settings.storage.legend)
    expect(w.text()).toContain(zh.settings.storage.hint)
  })

  it('empty setting shows the follow-the-startup-root copy; missing locked row still allows Modify', async () => {
    // Old GET /settings payloads (no derived row yet) must render the editable card
    ;(api.get as ReturnType<typeof vi.fn>).mockResolvedValue({
      data: [
        { key: 'llm.embed_provider', value: '' },
        { key: 'llm.embed_model', value: '' },
        { key: 'storage.dataDir', value: '' },
      ],
    })
    const w = mountGeneral()
    await vi.waitFor(() =>
      expect((api.get as ReturnType<typeof vi.fn>).mock.calls.some((c: any[]) => c[0] === '/settings')).toBe(true),
    )

    expect(w.find('[data-testid="datadir-path"]').text()).toBe(zh.settings.storage.followStartup)
    expect(w.find('[data-testid="datadir-modify"]').exists()).toBe(true)
  })

  it('locked (startup --data/SENTIA_DATA override): no Modify button, explanation copy shown instead', async () => {
    settings = { dataDir: '', locked: 'true' }
    const w = mountGeneral()
    await vi.waitFor(() => expect(w.find('[data-testid="datadir-locked-note"]').exists()).toBe(true))

    expect(w.find('[data-testid="datadir-modify"]').exists()).toBe(false)
    expect(w.find('[data-testid="datadir-locked-note"]').text()).toBe(zh.settings.storage.lockedNote)
  })
})

describe('General.vue migration wizard', () => {
  beforeEach(() => {
    vi.useFakeTimers()
  })
  afterEach(() => {
    vi.useRealTimers()
  })
  const tick = (ms: number) => vi.advanceTimersByTimeAsync(ms)

  async function openWizard(w: ReturnType<typeof mountGeneral>) {
    await w.find('[data-testid="datadir-modify"]').trigger('click')
    await tick(0)
    expect(w.find('[data-testid="datadir-new-path"]').exists()).toBe(true)
  }

  async function confirmPath(w: ReturnType<typeof mountGeneral>, path: string) {
    const btn = w.find('[data-testid="datadir-confirm"]')
    expect(btn.attributes('disabled')).toBeDefined() // empty path cannot start a migration
    await w.find('[data-testid="datadir-new-path"]').setValue(path)
    expect(w.find('[data-testid="datadir-confirm"]').attributes('disabled')).toBeUndefined()
    await w.find('[data-testid="datadir-confirm"]').trigger('click')
    await tick(0)
  }

  const migrationGets = () =>
    (api.get as ReturnType<typeof vi.fn>).mock.calls.filter((c: any[]) => c[0] === '/settings/storage/migration')

  it('wizard flow: confirm POSTs migrate (silent) → 2s poll shows moved/total + bytes → done toasts, closes the modal and refreshes the card', async () => {
    const w = mountGeneral()
    await tick(0)
    await openWizard(w)

    await confirmPath(w, '/srv/new-root')
    // POST /settings/storage/migrate is _silent: the wizard surfaces precheck/409 failures inline
    expect(api.post).toHaveBeenCalledWith('/settings/storage/migrate', { path: '/srv/new-root' }, { _silent: true })
    expect(migrationGets()).toHaveLength(0) // no poll before the first cadence elapses

    mig = { state: 'running', moved: 1, total: 3, bytes: 2048, target: '/srv/new-root' }
    await tick(2000)
    expect(migrationGets()).toHaveLength(1)
    const progress = w.find('[data-testid="datadir-progress"]')
    expect(progress.exists()).toBe(true)
    expect(progress.attributes('role')).toBe('status')
    expect(progress.text()).toContain('1/3')
    expect(progress.text()).toContain('2.0 KB')

    // Esc/backdrop close during the move is ignored: the migration is one-way and must stay observable
    w.findComponent(AppModal).vm.$emit('close')
    await tick(0)
    expect(w.find('[data-testid="datadir-progress"]').exists()).toBe(true)
    expect(migrationGets()).toHaveLength(1) // no extra poll scheduled by the ignored close

    settings = { dataDir: '/srv/new-root' }
    mig = { state: 'done', moved: 3, total: 3, bytes: 4096, target: '/srv/new-root' }
    await tick(2000)
    expect(migrationGets()).toHaveLength(2) // terminal reached: polling stopped
    // Assert the done outcome BEFORE advancing further: the success toast self-dismisses after
    // 2.5s and the fake clock below would fire that timer first
    expect(toasts.some((x) => x.type === 'success' && x.msg === zh.settings.storage.doneToast)).toBe(true)
    expect(w.findComponent(AppModal).props('open')).toBe(false)
    // Card refresh: the fresh GET /settings repaints the new current path
    expect(w.find('[data-testid="datadir-path"]').text()).toBe('/srv/new-root')
    expect((api.get as ReturnType<typeof vi.fn>).mock.calls.filter((c: any[]) => c[0] === '/settings')).toHaveLength(2)

    await tick(6000)
    expect(migrationGets()).toHaveLength(2) // still terminal: no revival
  })

  it('failed terminal: alert keeps the modal open with the raw slot error + fresh-target hint, no success toast', async () => {
    const w = mountGeneral()
    await tick(0)
    await openWizard(w)
    await confirmPath(w, '/srv/new-root')

    mig = {
      state: 'failed', moved: 1, total: 3, bytes: 1024, target: '/srv/new-root',
      error: { code: 'STORAGE_MIGRATION_FAILED', message: 'copy repos: no space left on device' },
    }
    await tick(2000)

    const alert = w.find('[data-testid="datadir-failed"]')
    expect(alert.exists()).toBe(true)
    expect(alert.attributes('role')).toBe('alert')
    expect(alert.text()).toContain('copy repos: no space left on device')
    expect(alert.text()).toContain(zh.settings.storage.failedHint)
    expect(w.findComponent(AppModal).props('open')).toBe(true)
    expect(toasts.some((x) => x.type === 'success')).toBe(false)

    await tick(6000)
    expect(migrationGets()).toHaveLength(1) // terminal: polling stopped
  })

  it('idle after an accepted POST (server restart): degrades to the lost-state copy', async () => {
    const w = mountGeneral()
    await tick(0)
    await openWizard(w)
    await confirmPath(w, '/srv/new-root')

    await tick(2000) // slot vanished: GET answers the synthesized idle state
    const alert = w.find('[data-testid="datadir-failed"]')
    expect(alert.exists()).toBe(true)
    expect(alert.text()).toContain(zh.settings.storage.lostCopy)
    expect(migrationGets()).toHaveLength(1) // not treated as running: polling stopped
  })

  it('400 STORAGE_DATADIR_INVALID from the precheck shows inline copy, no poll starts', async () => {
    const w = mountGeneral()
    await tick(0)
    await openWizard(w)
    ;(api.post as ReturnType<typeof vi.fn>).mockRejectedValueOnce({
      response: { status: 400, data: { error: 'target directory is not empty', code: 'STORAGE_DATADIR_INVALID' } },
    })
    await w.find('[data-testid="datadir-new-path"]').setValue('/occupied')
    await w.find('[data-testid="datadir-confirm"]').trigger('click')
    await tick(0)

    const err = w.find('[data-testid="datadir-wizard-error"]')
    expect(err.exists()).toBe(true)
    expect(err.attributes('role')).toBe('alert')
    expect(err.text()).toBe(zh.err.STORAGE_DATADIR_INVALID)
    expect(w.find('[data-testid="datadir-new-path"]').exists()).toBe(true) // still the input phase
    await tick(6000)
    expect(migrationGets()).toHaveLength(0)
  })

  it('409 CONFLICT (another migration running) shows the conflict copy inline', async () => {
    const w = mountGeneral()
    await tick(0)
    await openWizard(w)
    ;(api.post as ReturnType<typeof vi.fn>).mockRejectedValueOnce({
      response: { status: 409, data: { error: 'conflict', code: 'CONFLICT' } },
    })
    await w.find('[data-testid="datadir-new-path"]').setValue('/srv/other')
    await w.find('[data-testid="datadir-confirm"]').trigger('click')
    await tick(0)

    expect(w.find('[data-testid="datadir-wizard-error"]').text()).toBe(zh.err.CONFLICT)
    await tick(6000)
    expect(migrationGets()).toHaveLength(0)
  })

  it('transient poll GET failures keep polling silently until the terminal state', async () => {
    const w = mountGeneral()
    await tick(0)
    await openWizard(w)
    await confirmPath(w, '/srv/new-root')

    ;(api.get as ReturnType<typeof vi.fn>).mockImplementation((url: string) => {
      if (url === '/settings/storage/migration') {
        if (migrationGets().length === 0) return Promise.reject(new Error('network flake'))
        return Promise.resolve({ data: { state: 'done', moved: 3, total: 3, bytes: 4096 } })
      }
      return Promise.resolve({ data: settingsRows(settings) })
    })
    await tick(2000) // first poll fails
    expect(w.find('[data-testid="datadir-progress"]').exists()).toBe(true) // still running, no error UI
    await tick(2000) // second poll lands done
    expect(toasts.some((x) => x.type === 'success' && x.msg === zh.settings.storage.doneToast)).toBe(true)
    expect(w.findComponent(AppModal).props('open')).toBe(false)
  })

  it('unmounting the page stops the poller (disposed sentinel)', async () => {
    const w = mountGeneral()
    await tick(0)
    await openWizard(w)
    await confirmPath(w, '/srv/new-root')

    mig = { state: 'running', moved: 0, total: 3, bytes: 0 }
    await tick(2000)
    expect(migrationGets()).toHaveLength(1)

    w.unmount()
    await tick(10000)
    expect(migrationGets()).toHaveLength(1) // no further polls after the sentinel flipped
  })
})
