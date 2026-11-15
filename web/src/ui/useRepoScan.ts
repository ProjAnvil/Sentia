// useRepoScan (SCV P1a Task 5): the per-repo scan state machine behind the
// Repos row inline status slot. Structural mirror of the AI-perceive polling
// precedent in Repos.vue (PERCEIVE_POLL_MS / disposed sentinel / page-load
// adopt), extended with the scan-frontend spec §4 parameters:
//   - the first progress GET fires only 1.5s after the POST when it is still
//     unresolved (fast scans never pay a poll);
//   - fixed 2000ms cadence; 3 consecutive failures back off 4s→8s capped,
//     reset on the first success; every GET is _silent;
//   - 150-poll cap (~5min) → gaveUpPoll copy, but the POST await continues;
//   - the POST response is the single source of truth: settling it deletes the
//     run, so a racing in-flight poll response is discarded wholesale;
//   - terminal states persist per row until that repo's next scan starts.
// Presentation-free by design (no i18n/toast imports): Repos.vue fires the
// toasts from the state start() resolves with, ScanStatusInline renders it —
// which also keeps this file unit-testable with a bare api mock.
import { onUnmounted, ref } from 'vue'
import { api } from '../api/http'

// ---------- Backend contract shapes (server.go scvStats / scanProgress; read, don't trust paraphrase) ----------
export interface ScvErrorShape {
  code: string
  message: string
}

export interface ScvStats {
  available?: boolean
  job?: string
  state?: 'done' | 'skipped' | 'failed' | 'cancelled' | string
  skipped?: boolean
  skip_reason?: string
  stages?: string[]
  analysis_dir?: string
  graph?: boolean
  graph_path?: string
  degraded?: string[]
  error?: ScvErrorShape
}

// POST /repos/:id/scan 200 body (partial success: scv.error present means the
// native artifacts landed but the structure graph did not).
export interface ScanResult {
  files?: number
  head?: string
  incremental?: boolean
  skipped?: boolean
  scv?: ScvStats
}

// GET /repos/:id/scan/progress 200 body. Terminal states persist server-side
// until the repo's next scan starts; idle is synthesized, never stored.
export interface ScanProgress {
  state: 'idle' | 'running' | 'done' | 'failed' | 'skipped'
  repo_id?: number
  stage?: string
  stages?: string[]
  started_at?: string
  force?: boolean
  head?: string
  job_id?: string
  degraded?: string[]
  error?: ScvErrorShape
  source?: 'engine' | string
}

// data-state vocabulary of repo-scan-status-{id} (locked = POST returned
// scv.error SCV_RUN_LOCKED; polling adopts the run that holds the lock).
export type RepoScanPhase = 'running' | 'locked' | 'done' | 'skipped' | 'failed'

export interface RepoScanState {
  phase: RepoScanPhase
  force: boolean
  // true when this session triggered the run (gates toasts; adopted rows only render inline)
  own: boolean
  // first progress payload arrived → determinate mode (StagePills + i/n) instead of the indeterminate bar
  hasProgress: boolean
  // latest raw stage / all started raw stages (native synthetic + engine pass-through mixed)
  stage: string
  stages: string[]
  degraded: string[]
  // POST body — the terminal source of truth; null for terminals adopted purely from polling
  result: ScanResult | null
  errorCode: string
  errorMessage: string
  // 150-poll cap hit while the POST is still awaited
  gaveUpPoll: boolean
  // 25min sync-await budget exceeded while the POST is still pending (spec §4): neutral
  // "wait timed out, the scan may still be running" copy — never a failure state; polling
  // and the POST await both continue, and the flag clears when the POST settles.
  waitCap: boolean
  // PM-P0-5 (2026-11-15 review wave): this terminal was reached outside the session
  // that triggered the run (page-load adopt sweep, or live polling of an adopted/
  // locked run) — the view mentions it once (Repos.vue toasts done/failed) and calls
  // clearUnseen. Own-session terminals keep their existing toast path in presentScan.
  adoptedUnseen?: boolean
}

// Cross-visit mention dedup (final-review C1): terminal progress entries
// persist server-side until the repo's next scan, and every /repos remount
// reruns the adopt sweep — without a record of which scan was already
// mentioned, each visit would re-toast every repo that ever scanned. The
// latest mentioned started_at per repo lives in localStorage; a terminal is
// "unseen" only when its started_at differs from the recorded one.
const SEEN_KEY = 'sentia_scan_seen'
function seenStartKey(repoId: number, startedAt: string | undefined): boolean {
  if (!startedAt) return false
  try {
    const seen: Record<string, string> = JSON.parse(localStorage.getItem(SEEN_KEY) || '{}')
    return seen[String(repoId)] === startedAt
  } catch {
    return false
  }
}
function markStartSeen(repoId: number, startedAt: string | undefined) {
  if (!startedAt) return
  try {
    const seen: Record<string, string> = JSON.parse(localStorage.getItem(SEEN_KEY) || '{}')
    seen[String(repoId)] = startedAt
    localStorage.setItem(SEEN_KEY, JSON.stringify(seen))
  } catch {
    /* storage unavailable (private mode) — degrade to per-mount mentions */
  }
}

// ---------- Polling parameters (scan-frontend spec §4; perceive precedent) ----------
export const SCAN_FIRST_POLL_MS = 1500
export const SCAN_POLL_MS = 2000
export const SCAN_MAX_POLLS = 150
// Frontend sync-await budget (spec §4): backend Runner.Timeout 20min + clone; past this the
// inline copy turns neutral "wait timed out, scan may still be running" without failing.
export const SCAN_SYNC_CAP_MS = 25 * 60 * 1000

// Stage vocabulary: the five canonical names are the engine's own stage
// names; the native synthetic stages map onto the first three. Engine stages
// arrive verbatim from the event stream (identity), anything else (future
// engine stages) is carried raw.
const NATIVE_STAGE_MAP: Record<string, string> = {
  cloning: 'checking',
  indexing: 'preparing',
  docs: 'perceive',
}
const STAGE_BASE_ORDER = ['checking', 'preparing', 'perceive', 'finalizing'] as const

export function canonicalStage(raw: string): string {
  return NATIVE_STAGE_MAP[raw] || raw
}

export interface StagePill {
  key: string
  known: boolean
  status: 'done' | 'current' | 'pending'
}

export interface StagePillView {
  list: StagePill[]
  // index of the current pill inside list (monotonic: the furthest stage ever reached)
  index: number
  total: number
}

// stagePills folds the raw started-stages list into the pill view: the four
// canonical pills render in fixed order; everything past them (generating
// from docgen, unknown engine stage names) appends raw in first-seen arrival
// order. The current marker is the furthest pill ever reached — monotonic on
// purpose: the engine restarts its own checking/preparing after the native
// chain, and the pills must never visibly move backwards.
export function stagePills(stages: string[], current: string): StagePillView {
  const seen: string[] = []
  for (const s of stages || []) {
    const c = canonicalStage(s)
    if (c && !seen.includes(c)) seen.push(c)
  }
  const cur = canonicalStage(current || '')
  if (cur && !seen.includes(cur)) seen.push(cur)
  const keys: string[] = [...STAGE_BASE_ORDER, ...seen.filter((s) => !STAGE_BASE_ORDER.includes(s as any))]
  let index = -1
  keys.forEach((k, i) => {
    if (seen.includes(k)) index = i
  })
  if (cur) {
    const ci = keys.indexOf(cur)
    if (ci > index) index = ci
  }
  const list: StagePill[] = keys.map((k, i) => ({
    key: k,
    known: STAGE_BASE_ORDER.includes(k as any) || k === 'generating',
    status: i < index ? 'done' : i === index ? 'current' : 'pending',
  }))
  return { list, index: Math.max(index, 0), total: keys.length }
}

// ---------- Per-repo run context (timer + backoff + cap bookkeeping) ----------
interface ScanRun {
  polls: number
  fails: number
  timer: ReturnType<typeof setTimeout> | null
  firstTimer: ReturnType<typeof setTimeout> | null
  capTimer: ReturnType<typeof setTimeout> | null
}

export function useRepoScan(hooks: { onTerminal?: (repoId: number, state: RepoScanState) => void } = {}) {
  const states = ref<Record<number, RepoScanState>>({})
  const runs = new Map<number, ScanRun>()
  // Unmount race sentinel (perceive precedent): once set, every polling entry
  // after each await / before each schedule is a no-op, cutting the revival chain.
  let disposed = false

  function stateOf(repoId: number): RepoScanState | null {
    return states.value[repoId] || null
  }

  function clearTimers(run: ScanRun) {
    if (run.timer) clearTimeout(run.timer)
    if (run.firstTimer) clearTimeout(run.firstTimer)
    if (run.capTimer) clearTimeout(run.capTimer)
    run.timer = null
    run.firstTimer = null
    run.capTimer = null
  }

  function stopRun(repoId: number) {
    const run = runs.get(repoId)
    if (run) {
      clearTimers(run)
      runs.delete(repoId)
    }
  }

  function freshState(force: boolean, own: boolean): RepoScanState {
    return {
      phase: 'running', force, own, hasProgress: false, stage: '', stages: [],
      degraded: [], result: null, errorCode: '', errorMessage: '', gaveUpPoll: false,
      waitCap: false,
    }
  }

  function schedulePoll(repoId: number, run: ScanRun, delay: number, attempt: number) {
    if (disposed || runs.get(repoId) !== run) return
    if (run.timer) clearTimeout(run.timer)
    run.timer = setTimeout(() => pollProgress(repoId, run, attempt), delay)
  }

  // Terminal reached purely from polling (locked adoption, or the POST is
  // still in flight and will override with the authoritative body).
  function applyTerminalFromProgress(repoId: number, data: ScanProgress) {
    const prev = states.value[repoId]
    stopRun(repoId)
    const phase = data.state === 'failed' ? 'failed' : data.state === 'skipped' ? 'skipped' : 'done'
    const st: RepoScanState = {
      ...(prev || freshState(false, false)),
      phase,
      hasProgress: true,
      stage: '',
      stages: data.stages || prev?.stages || [],
      degraded: data.degraded || prev?.degraded || [],
      result: null,
      errorCode: data.error?.code || '',
      errorMessage: data.error?.message || '',
      gaveUpPoll: false,
      waitCap: false,
      // A run this session did not trigger (locked/adopted) just landed its
      // terminal live under our polling — mention-worthy once (PM-P0-5).
      adoptedUnseen: !prev?.own ? true : undefined,
    }
    states.value[repoId] = st
    hooks.onTerminal?.(repoId, st)
  }

  async function pollProgress(repoId: number, run: ScanRun, attempt: number) {
    if (disposed) return
    const st = states.value[repoId]
    if (!st || (st.phase !== 'running' && st.phase !== 'locked') || runs.get(repoId) !== run) return
    // spec §4: pause while the tab is hidden; the cheap recheck means the
    // first tick after returning visible fetches immediately (catch-up poll)
    // without burning the attempt budget while away.
    if (typeof document !== 'undefined' && document.hidden) {
      run.timer = setTimeout(() => pollProgress(repoId, run, attempt), 1000)
      return
    }
    run.polls++
    try {
      const { data } = await api.get<ScanProgress>(`/repos/${repoId}/scan/progress`, { _silent: true })
      if (disposed || runs.get(repoId) !== run) return // unmounted, or the POST settled and invalidated this run
      run.fails = 0
      if (data.state === 'running') {
        states.value[repoId] = {
          ...st,
          hasProgress: true,
          stage: data.stage || st.stage,
          stages: data.stages || st.stages,
          degraded: data.degraded || st.degraded,
        }
        if (run.polls >= SCAN_MAX_POLLS) {
          states.value[repoId].gaveUpPoll = true // pollGiveup copy; the POST await continues
          return
        }
        schedulePoll(repoId, run, SCAN_POLL_MS, attempt + 1)
        return
      }
      if (data.state === 'done' || data.state === 'failed' || data.state === 'skipped') {
        applyTerminalFromProgress(repoId, data)
        return
      }
      // idle: no server-side entry (restart) — not terminal, keep polling to the cap
      if (run.polls >= SCAN_MAX_POLLS) {
        states.value[repoId] = { ...st, gaveUpPoll: true }
        return
      }
      schedulePoll(repoId, run, SCAN_POLL_MS, attempt + 1)
    } catch {
      if (disposed || runs.get(repoId) !== run) return
      if (run.polls >= SCAN_MAX_POLLS) {
        states.value[repoId] = { ...states.value[repoId], gaveUpPoll: true }
        return
      }
      // 3 consecutive failures → backoff 4s→8s capped, reset on success
      run.fails++
      const delay = run.fails >= 3 ? Math.min(4000 * 2 ** (run.fails - 3), 8000) : SCAN_POLL_MS
      schedulePoll(repoId, run, delay, attempt + 1)
    }
  }

  // POST body → terminal state (the single source of truth). SCV_RUN_LOCKED
  // is "in progress, not failed": phase locked + adoption polling continues.
  // Phase precedence (spec §2/§3): a non-locked scv.error outranks the skipped
  // classification — an outer native skip with a FAILED engine (the SCV_ENV_INCOMPLETE
  // steady state of every periodic round) must render the partial-success family
  // (error block + retry matrix + partialNote), never the neutral skipped copy
  // that hides the failing graph. Genuine skips (skipped without scv.error) stay skipped.
  function applyResult(repoId: number, data: ScanResult, force: boolean, prev: RepoScanState): RepoScanState {
    const scv = data.scv
    const phase: RepoScanPhase =
      scv?.error?.code === 'SCV_RUN_LOCKED' ? 'locked'
        : scv?.error ? 'done'
          : data.skipped || scv?.skipped ? 'skipped'
            : 'done'
    const st: RepoScanState = {
      ...prev,
      phase,
      hasProgress: true,
      stage: '',
      stages: scv?.stages || prev.stages,
      degraded: scv?.degraded?.length ? scv.degraded : prev.degraded,
      result: data,
      errorCode: scv?.error?.code || '',
      errorMessage: scv?.error?.message || '',
      gaveUpPoll: false,
      waitCap: false,
    }
    states.value[repoId] = st
    return st
  }

  // Begin/continue adoption polling after a locked terminal (the run that
  // holds the lock belongs to another session/tab; its progress is pollable).
  function adoptRun(repoId: number) {
    const run: ScanRun = { polls: 0, fails: 0, timer: null, firstTimer: null, capTimer: null }
    runs.set(repoId, run)
    // immediate first GET (stage pills arrive without waiting a full cadence), then the fixed 2s
    void pollProgress(repoId, run, 1)
  }

  async function start(repoId: number, force = false): Promise<RepoScanState | null> {
    const prev = states.value[repoId]
    if (prev && (prev.phase === 'running' || prev.phase === 'locked') && runs.get(repoId)) {
      return prev // re-entrancy guard (the scanningId single-flight lock also sits above this)
    }
    stopRun(repoId)
    const run: ScanRun = { polls: 0, fails: 0, timer: null, firstTimer: null, capTimer: null }
    runs.set(repoId, run)
    states.value[repoId] = freshState(force, true)
    // spec §4: only start polling when the POST is still unresolved after 1.5s
    run.firstTimer = setTimeout(() => {
      run.firstTimer = null
      if (disposed || runs.get(repoId) !== run) return
      const st = states.value[repoId]
      if (!st || st.phase !== 'running') return
      void pollProgress(repoId, run, 1)
    }, SCAN_FIRST_POLL_MS)
    // spec §4: 25min sync-await budget — past it the inline copy turns neutral
    // "wait timed out, scan may still be running"; the await and polling continue.
    run.capTimer = setTimeout(() => {
      run.capTimer = null
      if (disposed || runs.get(repoId) !== run) return
      const st = states.value[repoId]
      if (!st || st.phase !== 'running') return
      states.value[repoId] = { ...st, waitCap: true }
    }, SCAN_SYNC_CAP_MS)
    try {
      const { data } = await api.post<ScanResult>(`/repos/${repoId}/scan`, { force })
      // POST settled: deleting the run invalidates any in-flight poll response
      // (single source of truth — the racing last poll is discarded).
      stopRun(repoId)
      const base = states.value[repoId] || freshState(force, true)
      const st = applyResult(repoId, data, force, base)
      if (st.phase === 'locked') adoptRun(repoId)
      hooks.onTerminal?.(repoId, st)
      return st
    } catch (e: any) {
      stopRun(repoId)
      // Native-chain failure / network break → failed:<non-SCV code>; the
      // interceptor already toasted the coded error for non-silent posts.
      const base = states.value[repoId] || freshState(force, true)
      const st: RepoScanState = {
        ...base,
        phase: 'failed',
        stage: '',
        result: null,
        // response-less failures (network break) keep code empty → scv.netUnknown copy
        errorCode: e?.response?.data?.code || '',
        errorMessage: e?.response?.data?.error || e?.message || '',
        gaveUpPoll: false,
        waitCap: false,
      }
      states.value[repoId] = st
      hooks.onTerminal?.(repoId, st)
      return st
    }
  }

  // Page-load adopt sweep over the visible rows (perceive precedent): a
  // running progress entry restores the inline running state + polling across
  // reloads/tabs/other sessions. A TERMINAL entry (PM-P0-5, 2026-11-15 review
  // wave) adopts as the row's inline last outcome — persistently visible, no
  // polling — with adoptedUnseen so the view mentions it once; previously it
  // was dropped as "residue" and a scan finished elsewhere vanished silently.
  // idle (restart / never scanned) still adopts nothing.
  function adopt(rows: { id: number }[]) {
    rows.forEach(async (row) => {
      if (disposed || states.value[row.id]) return
      try {
        const { data } = await api.get<ScanProgress>(`/repos/${row.id}/scan/progress`, { _silent: true })
        if (disposed || states.value[row.id]) return
        if (data?.state === 'running') {
          states.value[row.id] = {
            ...freshState(!!data.force, false),
            hasProgress: true,
            stage: data.stage || '',
            stages: data.stages || [],
            degraded: data.degraded || [],
          }
          const run: ScanRun = { polls: 0, fails: 0, timer: null, firstTimer: null, capTimer: null }
          runs.set(row.id, run)
          schedulePoll(row.id, run, SCAN_POLL_MS, 1)
          return
        }
        if (data?.state === 'done' || data?.state === 'failed' || data?.state === 'skipped') {
          // Mention only the first mount that sees THIS scan (started_at dedup,
          // final-review C1); a missing started_at degrades to always-mention.
          const unseen = !seenStartKey(row.id, data.started_at)
          if (unseen) markStartSeen(row.id, data.started_at)
          states.value[row.id] = {
            ...freshState(!!data.force, false),
            phase: data.state,
            hasProgress: true,
            stage: '',
            stages: data.stages || [],
            degraded: data.degraded || [],
            errorCode: data.error?.code || '',
            errorMessage: data.error?.message || '',
            adoptedUnseen: unseen,
          }
          hooks.onTerminal?.(row.id, states.value[row.id])
        }
      } catch {
        /* no progress entry — idle is a normal answer, ignore */
      }
    })
  }

  // clearUnseen drops the one-shot mention flag; the terminal stays inline.
  function clearUnseen(repoId: number) {
    const st = states.value[repoId]
    if (st) states.value[repoId] = { ...st, adoptedUnseen: false }
  }

  function dispose() {
    disposed = true // set the sentinel before clearing timers (perceive precedent)
    runs.forEach((run) => clearTimers(run))
    runs.clear()
  }
  onUnmounted(dispose)

  return { states, stateOf, start, retry: start, adopt, clearUnseen, dispose }
}
