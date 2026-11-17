// useDesignPerceive (design-auto-perception P0, Task 14): the batch AI-perception state
// machine shared by the three design pages' toolbar + status strip. Structural mirror of
// the useRepoScan polling precedent (1.5s first poll / fixed 2s cadence / 3-failure
// backoff 4s→8s / disposed sentinel / page-load adopt), with the spec §5.2 deltas:
//   - no 150-poll cap: a batch is pure async with no sync POST to fall back on, so
//     stopping the loop would mean the "refresh on completion" never happens. Past the
//     2h time budget the cadence degrades to a 30s heartbeat that polls until the batch
//     reaches a terminal state (running → done | partial_failed);
//   - the batch_id persists in localStorage (`perceive.batch.<userId>.<kind>`, falling
//     back to the kind-only key while no user id is loaded): a remount adopts
//     the stored batch (GET once — running resumes polling, partial_failed presents the
//     retry state, terminal done presents the unconfirmed-draft summary, nothing
//     actionable clears the id);
//   - retryFailed appends the failed repos into the SAME batch (batch_id round-trip), so
//     the aggregate keeps the first run's drafts; skipped lists merge across 202s;
//   - dismissStrip hides the strip only — polling, adoptability and the terminal
//     application continue (spec v1.2).
// Presentation-free by design (no i18n/toast imports, no UI copy): the view layer (T15)
// renders phase/perRepo/summary and translates errorCode; the api client's interceptor
// still toasts coded errors of the non-silent POSTs, which keeps this file unit-testable
// with a bare api mock.
import { onUnmounted, ref } from 'vue'
import { api } from '../../api/http'
import { useAuth } from '../../stores/auth'
import { currentProjectId } from '../../stores/project'

// ---------- Backend contract shapes (server.go handlePerceiveBatch / handlePerceptionBatchView /
// handleConfirmDesignBatch + toPerceptionBatchDTO; read, don't trust paraphrase) ----------

// POST /perceive-batch 202 body. skipped reasons: "running" (store re-entry guard) |
// "forbidden" (entity:write + project-overlay precheck); everything skipped → 400
// PERCEPTION_BATCH_EMPTY, and a negative project_id is a 400 in BOTH modes — never send one.
export interface PerceiveBatchDispatchDTO {
  batch_id: number
  accepted: number[]
  skipped: { repo_id: number; reason: string }[]
}

// GET /perception/batch/:id 200 body. state ∈ running|done|partial_failed; zero times are
// omitted entirely; error renders as null until a member has actually failed.
export interface PerceptionBatchRepoDTO {
  repo_id: number
  name: string
  status: string // queued|running|done|failed
  task_id: number
  drafts: Record<string, number>
  draft_ids: Record<string, number[]>
  started_at?: string
  finished_at?: string
  error: string | null
}

export interface PerceptionBatchViewDTO {
  state: string
  total: number
  by_state: Record<string, number>
  repos: PerceptionBatchRepoDTO[]
}

// POST /designs/confirm-batch 200 body: skipped covers already-confirmed, nonexistent and
// forbidden ids alike (forbidden lists the denied subset).
export interface ConfirmBatchDTO {
  confirmed: number
  skipped: number
  forbidden: number[]
}

// ---------- Polling parameters (spec §5.2; useRepoScan precedent minus the poll cap) ----------
export const PERCEIVE_FIRST_POLL_MS = 1500
export const PERCEIVE_POLL_MS = 2000
// Time budget before the heartbeat downgrade (spec builder-check ruling: 2h covers the
// 20-repo ~60-100min norm; then pollSlowdown copy + 30s heartbeat, never a full stop).
export const PERCEIVE_SLOWDOWN_AFTER_MS = 2 * 60 * 60 * 1000
export const PERCEIVE_HEARTBEAT_MS = 30_000

export type PerceiveKind = 'enum' | 'database' | 'redis_key'

// batchStorageKey derives the adoption localStorage key (final review I3): scoped to the
// signed-in user — two sessions sharing one browser must not adopt each other's batches.
// The auth store is read per call (never captured at setup) so the key follows the session
// state at the moment of each read/write; while no user id is loaded yet (null user or
// id 0/undefined at mount) the key falls back to the legacy kind-only shape — adoption
// stays available instead of silently skipping (the pages sit behind the login wall, so
// the anonymous window is the auth fetch still in flight).
function batchStorageKey(kind: PerceiveKind): string {
  const userId = useAuth().user?.id
  return typeof userId === 'number' && userId > 0 ? `perceive.batch.${userId}.${kind}` : `perceive.batch.${kind}`
}
// 'failed' is frontend-synthesized only (a dispatch POST rejection); batch terminals are
// done | partial_failed, and 'idle' means "no known batch".
export type PerceivePhase = 'idle' | 'running' | 'done' | 'partial_failed' | 'failed'

export interface RepoOption {
  id: number
  key?: string
  name: string
}

// One repo's slice of the batch, narrowed to THIS composable's kind.
export interface RepoStatus {
  repo_id: number
  name: string
  status: string // queued|running|done|failed (backend per-repo vocabulary, carried raw)
  drafts: number // still-draft count of this kind
  draft_ids: number[] // still-draft ids of this kind (server filters confirmed away)
  error: string // backend failure copy for the failed-repo tooltip; '' until failed
}

export interface PerceiveSkip {
  repo_id: number
  reason: string
}

export interface PerceiveSummary {
  accepted: number
  skipped: PerceiveSkip[]
  drafts: number
  failed: number
}

export function useDesignPerceive(kind: PerceiveKind) {
  const repos = ref<RepoOption[]>([])
  const reposLoading = ref(false)
  const phase = ref<PerceivePhase>('idle')
  const perRepo = ref<RepoStatus[]>([])
  const summary = ref<PerceiveSummary | null>(null)
  // Dispatch/confirm failures as state for the caller to present (code kept machine-
  // readable so the view can translate it through the err.<CODE> dictionary).
  const error = ref<string | null>(null)
  const errorCode = ref('')
  const stripVisible = ref(true)
  // 2h budget elapsed with the batch still running: the view swaps to the "taking a
  // while, still working in the background" copy (designs.perceive.pollSlowdown).
  const pollSlowdown = ref(false)

  let batchId: number | null = null
  let lastAccepted = 0
  let skippedAll: PerceiveSkip[] = []
  let confirmedBatch = false // a terminal whose drafts were confirmAll-ed already
  let inFlight = false // a dispatch/retry POST is awaited
  // Unmount race sentinel (useRepoScan precedent): once set, every polling entry after
  // each await / before each schedule is a no-op, cutting the revival chain.
  let disposed = false

  // ---------- Batch run context (timer + backoff + heartbeat bookkeeping) ----------
  interface PollRun {
    fails: number
    slowdown: boolean
    timer: ReturnType<typeof setTimeout> | null
    capTimer: ReturnType<typeof setTimeout> | null
  }
  let run: PollRun | null = null

  function storeBatchId(id: number) {
    try { localStorage.setItem(batchStorageKey(kind), String(id)) } catch { /* storage unavailable — degrade to session-only */ }
  }
  function readStoredBatchId(): number | null {
    try {
      const v = Number(localStorage.getItem(batchStorageKey(kind)))
      return Number.isFinite(v) && v > 0 ? v : null
    } catch { return null }
  }
  function clearStoredBatchId() {
    try { localStorage.removeItem(batchStorageKey(kind)) } catch { /* same private-mode degrade */ }
  }

  function stopRun() {
    if (!run) return
    if (run.timer) clearTimeout(run.timer)
    if (run.capTimer) clearTimeout(run.capTimer)
    run = null
    pollSlowdown.value = false
  }

  function startPolling(firstDelay: number) {
    stopRun()
    const r: PollRun = { fails: 0, slowdown: false, timer: null, capTimer: null }
    run = r
    r.timer = setTimeout(() => void poll(r), firstDelay)
    // Time budget: no poll cap exists here — past 2h the cadence degrades to a 30s
    // heartbeat that never stops before the terminal state (spec §5.2 builder check).
    r.capTimer = setTimeout(() => {
      r.slowdown = true
      if (run === r) pollSlowdown.value = true
    }, PERCEIVE_SLOWDOWN_AFTER_MS)
  }

  function nextDelay(r: PollRun): number {
    if (r.slowdown) return PERCEIVE_HEARTBEAT_MS // the heartbeat outranks backoff and never stops early
    if (r.fails >= 3) return Math.min(4000 * 2 ** (r.fails - 3), 8000)
    return PERCEIVE_POLL_MS
  }

  function schedule(r: PollRun, delay: number) {
    if (disposed || run !== r) return
    if (r.timer) clearTimeout(r.timer)
    r.timer = setTimeout(() => void poll(r), delay)
  }

  function isTerminalState(state: string | undefined): boolean {
    return state === 'done' || state === 'partial_failed'
  }

  // Fold one GET /perception/batch/:id body into the exposed state. Unknown states keep
  // the loop alive as running (defensive: a newer backend vocabulary must not stop the poll).
  function applyView(data: PerceptionBatchViewDTO) {
    perRepo.value = (data?.repos || []).map((r) => ({
      repo_id: r.repo_id,
      name: r.name,
      status: r.status,
      drafts: r.drafts?.[kind] ?? 0,
      draft_ids: r.draft_ids?.[kind] ?? [],
      error: r.error || '',
    }))
    if (isTerminalState(data?.state)) {
      phase.value = data.state as 'done' | 'partial_failed'
      summary.value = {
        accepted: lastAccepted,
        skipped: [...skippedAll],
        drafts: perRepo.value.reduce((n, r) => n + r.draft_ids.length, 0),
        failed: perRepo.value.filter((r) => r.status === 'failed').length,
      }
    } else {
      phase.value = 'running'
    }
  }

  async function poll(r: PollRun) {
    if (disposed || run !== r || !batchId) return
    try {
      const { data } = await api.get<PerceptionBatchViewDTO>(`/perception/batch/${batchId}`, { _silent: true })
      if (disposed || run !== r) return
      r.fails = 0
      applyView(data)
      if (phase.value !== 'running') { stopRun(); return } // terminal: done | partial_failed
      schedule(r, nextDelay(r))
    } catch {
      if (disposed || run !== r) return
      r.fails++
      schedule(r, nextDelay(r))
    }
  }

  // Shared POST /perceive-batch path for dispatch and retryFailed. A retry appends into
  // the existing batch (its 202 skipped entries merge into the terminal summary); a fresh
  // dispatch resets the previous batch's presentation wholesale. Never rejects — failures
  // land in error/errorCode (a fresh dispatch additionally flips phase to 'failed'; a
  // failed retry keeps the terminal partial_failed presentation so the retry stays offered).
  async function postBatch(body: Record<string, unknown>, opts: { retry?: boolean } = {}): Promise<void> {
    if (inFlight || run) return // single flight: one live batch, one POST at a time
    inFlight = true
    const retry = !!opts.retry
    error.value = null
    errorCode.value = ''
    if (!retry) {
      phase.value = 'running' // optimistic; flips to 'failed' if the POST rejects
      summary.value = null
      perRepo.value = []
      lastAccepted = 0
      skippedAll = []
      confirmedBatch = false
    }
    try {
      const { data } = await api.post<PerceiveBatchDispatchDTO>('/perceive-batch', body)
      if (disposed) return
      batchId = data.batch_id
      storeBatchId(data.batch_id)
      lastAccepted = (data.accepted || []).length
      skippedAll = [...skippedAll, ...(data.skipped || [])]
      summary.value = null
      phase.value = 'running'
      stripVisible.value = true
      startPolling(PERCEIVE_FIRST_POLL_MS)
    } catch (e: any) {
      if (disposed) return
      error.value = e?.response?.data?.error || e?.message || ''
      errorCode.value = e?.response?.data?.code || e?.code || ''
      if (!retry) phase.value = 'failed'
    } finally {
      inFlight = false
    }
  }

  /** Dispatch a batch: explicit repo ids, or 'all' (project-scoped via the global switcher). */
  async function dispatch(target: number[] | 'all'): Promise<void> {
    const body: Record<string, unknown> = { kinds: [kind] }
    if (target === 'all') {
      body.all = true
      // all=true narrows by project_id (0/absent = every instance repo); never negative —
      // the backend 400s project_id<0 in both modes.
      if (currentProjectId.value > 0) body.project_id = currentProjectId.value
    } else {
      body.repo_ids = target
    }
    await postBatch(body)
  }

  /** Append-retry the failed repos into the current batch and resume polling it. */
  async function retryFailed(): Promise<void> {
    if (!batchId) return
    const failedIds = perRepo.value.filter((r) => r.status === 'failed').map((r) => r.repo_id)
    if (!failedIds.length) return
    await postBatch({ repo_ids: failedIds, kinds: [kind], batch_id: batchId }, { retry: true })
  }

  /** Confirm every still-draft id of this kind from the terminal view. Empty → no-op (null). */
  async function confirmAll(): Promise<{ confirmed: number; skipped: number } | null> {
    const ids = perRepo.value.flatMap((r) => r.draft_ids)
    if (!ids.length) return null
    try {
      const { data } = await api.post<ConfirmBatchDTO>('/designs/confirm-batch', { items: [{ kind, ids }] })
      confirmedBatch = true
      clearStoredBatchId() // the batch story is told; nothing left to adopt
      // Drain the confirmed ids so a repeat call is the empty no-op (idempotent submit).
      perRepo.value = perRepo.value.map((r) => ({ ...r, drafts: 0, draft_ids: [] }))
      return { confirmed: data.confirmed, skipped: data.skipped }
    } catch (e: any) {
      error.value = e?.response?.data?.error || e?.message || ''
      errorCode.value = e?.response?.data?.code || e?.code || ''
      return null
    }
  }

  /** Hide the strip only — polling/adoptability continue. After a confirm it drops the finished batch. */
  function dismissStrip() {
    stripVisible.value = false
    if (confirmedBatch) resetToIdle()
  }
  function restoreStrip() {
    stripVisible.value = true
  }

  function resetToIdle() {
    stopRun()
    batchId = null
    confirmedBatch = false
    lastAccepted = 0
    skippedAll = []
    phase.value = 'idle'
    summary.value = null
    perRepo.value = []
    error.value = null
    errorCode.value = ''
    clearStoredBatchId()
  }

  // Toolbar dropdown data (GET /repos: id/name). The http interceptor injects the current
  // project_id for this list path, so the "project repos (N)" count follows the global
  // switcher; failures degrade silently to an empty list (the toolbar shows its no-repo copy).
  async function loadRepos() {
    reposLoading.value = true
    try {
      const { data } = await api.get('/repos', { _silent: true })
      repos.value = (Array.isArray(data) ? data : []).map((r: any) => ({ id: r.id, name: r.name }))
    } catch {
      repos.value = []
    } finally {
      reposLoading.value = false
    }
  }

  // Page-load adopt (spec §5.2): the stored batch_id GETs once. running (and partial_failed,
  // which a retry from another session may be flipping back to running) resumes the poll
  // loop — the adopt GET itself is the first fetch, the next lands at the fixed cadence;
  // terminal done presents the unconfirmed-draft summary; terminal with nothing actionable
  // (no drafts of this kind, no failures) clears the stored id and stays idle.
  async function adoptStoredBatch() {
    const stored = readStoredBatchId()
    if (!stored) return
    try {
      const { data } = await api.get<PerceptionBatchViewDTO>(`/perception/batch/${stored}`, { _silent: true })
      if (disposed || inFlight || run || batchId) return // a dispatch won the race while the adopt GET was in flight
      applyView(data)
      if (data?.state === 'done') {
        if (!perRepo.value.some((r) => r.draft_ids.length > 0)) { resetToIdle(); return }
        stripVisible.value = true
        return
      }
      batchId = stored
      stripVisible.value = true
      startPolling(PERCEIVE_POLL_MS)
    } catch (e: any) {
      // 404 PERCEPTION_BATCH_NOT_FOUND: the stored id is stale (server restart / wiped DB) —
      // drop it. Network errors stay silent; the next mount retries the adopt.
      if (e?.response?.status === 404) clearStoredBatchId()
    }
  }

  function dispose() {
    disposed = true // sentinel first (useRepoScan precedent)
    stopRun()
  }
  onUnmounted(dispose)

  void loadRepos()
  void adoptStoredBatch()

  return {
    repos, reposLoading,
    dispatch, retryFailed, confirmAll,
    phase, perRepo, summary,
    error, errorCode,
    stripVisible, dismissStrip, restoreStrip,
    pollSlowdown,
    loadRepos, dispose,
  }
}
