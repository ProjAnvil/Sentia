// useWorkflowRuns (batch3 task E step 11): the workflow polling/action layer on top
// of the FeatureDetailCtx — diff-to-toast polling (nodePrevStatus/runPrevStatus
// baselines keyed runId:node_id), pause/resume/start/decide/rerun/branch actions,
// refreshAfterOp (polling tick fast path vs full load), the E4 template pins, the
// reject-target state (§9.4 c B4:SR shard encoding) and the gate cross-page signals
// (document.title prefix + native Notification). Moved in verbatim from the shell;
// the former useFeatureDetail hooks died here — the post-apply baseline reset
// connects directly through a pageData watch (applyPage runs first: useFeatureDetail
// registers its watcher earlier in setup), and the spec compare reset rides the
// ctx's specViewSyncTick. The shell instantiates this once right after
// useFeatureDetail; WorkflowCard and AcceptanceTab consume it via WorkflowRunsKey.
import { computed, onUnmounted, provide, ref, watch, type ComputedRef, type InjectionKey, type Ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { errMsg } from '../../api/http'
import {
  listFeatureRuns, createFeatureRun, getRunNodes,
  pauseRun as pauseRunApi, resumeRun as resumeRunApi,
  approveNode, rejectNode, rerunNode, branchNode,
} from '../../api/features'
import { toast, promptDialog } from '../../ui/feedback'
import { usePolling } from '../../ui/usePolling'
import type { FeatureDetailCtx } from './useFeatureDetail'

// ---------- pure status-diff classification (exported for unit tests) ----------
// Node transition → announcement tier. `done` only announces when the previous state
// was still progressing (a done→pending→done flap stays silent); the rest key off the
// landing state alone.
export type NodeChangeTier = 'done' | 'failed' | 'rejected' | 'gate' | null
export function classifyNodeChange(prev: string, next: string): NodeChangeTier {
  const progressed = ['pending', 'running', 'waiting_gate'].includes(prev)
  if (next === 'done' && progressed) return 'done'
  if (next === 'failed') return 'failed'
  if (next === 'rejected') return 'rejected'
  if (next === 'waiting_gate') return 'gate'
  return null
}

// Run transition → terminal toast tone; null = not terminal (no toast, no reload).
export function runTerminalTone(status: string): 'success' | 'error' | null {
  if (status === 'done') return 'success'
  if (status === 'failed' || status === 'rejected') return 'error'
  return null
}

export interface WorkflowRuns {
  /** run selection — the ctx ref itself (the ?run= deep link writes it); the menu and decisions write it too */
  activeRun: Ref<number | null>
  activeRunRow: ComputedRef<any>
  /** D: pause/resume re-entrancy guard */
  acting: Ref<boolean>
  /** polling degraded banner (≥3 consecutive failures) */
  degraded: Ref<boolean>
  autoRefresh: Ref<boolean>
  pause(): Promise<void>
  resume(): Promise<void>
  start(): Promise<void>
  decide(runId: number, node: string, approve: boolean): Promise<void>
  rerun(runId: number, node: string): Promise<void>
  branch(runId: number, node: string): Promise<void>
  /** refresh right after actions: one tick if polling is active (not waiting for the next cycle), otherwise a full page reload */
  refreshAfterOp(): void
  stepClass(n: any): string
  nodesBefore(node: any): any[]
  tplPinsTitle(run: any): string
  /** E4: the active run's pinned spec version (null = unpinned) */
  activeSpecPin: ComputedRef<number | null>
  /** reject-target payload state shared by the stepper selects and decide() (§9.4 c B4:SR encoding) */
  rejectTargets: Ref<Record<string, string>>
  rejectSRs: Ref<Record<string, number>>
}

export const WorkflowRunsKey: InjectionKey<WorkflowRuns> = Symbol('WorkflowRuns')

export function useWorkflowRuns(ctx: FeatureDetailCtx): WorkflowRuns {
  const { t } = useI18n()
  const { fid, runs, nodes, canWrite, load, pageData, activeRun } = ctx

  // D: pause/resume re-entrancy guard
  const acting = ref(false)
  // §9.4 c: reject target + shard (0 = whole node; reject_target assembled as B4:SR{id})
  const rejectTargets = ref<Record<string, string>>({})
  const rejectSRs = ref<Record<string, number>>({})

  const stepClass = (n: any) => {
    if (n.status === 'done') return 'step-success'
    if (n.status === 'rejected' || n.status === 'failed') return 'step-error'
    // D: the third of three paused presentations — step-warning on the stepper's current node
    if (n.status === 'waiting_gate' && activeRunRow.value?.status === 'paused') return 'step-warning'
    if (n.status === 'waiting_gate') return 'step-warning'
    return ''
  }

  // ---------- Workflow polling (P0-2) ----------
  // diff baseline: nodePrevStatus keyed by `${runId}:${node_id}` (same-named nodes across runs don't cross-talk)
  const nodePrevStatus = ref<Record<string, string>>({})
  const runPrevStatus = ref<Record<string, string>>({})
  const autoRefresh = ref(true)

  function resetBaselines() {
    const nb: Record<string, string> = {}
    const rb: Record<string, string> = {}
    for (const r of runs.value) {
      rb[r.id] = r.status
      for (const n of nodes.value[r.id] || []) nb[`${r.id}:${n.node_id}`] = n.status
    }
    nodePrevStatus.value = nb
    runPrevStatus.value = rb
  }

  // The polling function only does "fetch + diff"; all state-change → UI reactions converge into onNodeChanged /
  function syncPolling() {
    if (!autoRefresh.value) return
    const hasActive = runs.value.some((r) => ['running', 'waiting_gate'].includes(r.status))
    if (hasActive && !polling.active.value) polling.start()
    else if (!hasActive && polling.active.value) polling.stop()
  }

  // Direct connection replacing the former onApplied shell hook: useFeatureDetail's own
  // pageData watcher (registered first) runs applyPage to land runs/nodes, then this one
  // snapshots the baselines and syncs polling — one page load, one reset, no stale diffs.
  watch(pageData, (d) => {
    if (d) {
      resetBaselines()
      syncPolling()
    }
  })

  // The polling function only does "fetch + diff"; all state-change → UI reactions converge into onNodeChanged /
  // onRunChanged callbacks (once SSE is ready, subscribe's onEvent dispatches to the same set).
  async function pollOnce() {
    const { data: rs } = await listFeatureRuns(fid.value)
    const newRuns: any[] = rs || []
    for (const r of newRuns) {
      const prev = runPrevStatus.value[r.id]
      if (prev === undefined) runPrevStatus.value[r.id] = r.status // new run (someone else forked/reran): record baseline without announcing
      else if (prev !== r.status) onRunChanged(prev, r)
    }
    runs.value = newRuns
    const ar = activeRun.value
    if (ar != null && newRuns.some((r) => r.id === ar)) {
      const { data: ns } = await getRunNodes(ar)
      const newNodes: any[] = ns || []
      for (const n of newNodes) {
        const key = `${ar}:${n.node_id}`
        const prev = nodePrevStatus.value[key]
        if (prev !== undefined && prev !== n.status) onNodeChanged({ node_id: n.node_id, status: prev }, n)
        nodePrevStatus.value[key] = n.status
      }
      nodes.value[ar] = newNodes
    }
    syncPolling()
  }

  // Run-level changes: terminal state → terminal toast + stop polling + one full reload (refreshing artifacts/releases)
  function onRunChanged(prev: string, run: any) {
    runPrevStatus.value[run.id] = run.status
    const tone = runTerminalTone(run.status)
    if (tone) {
      if (tone === 'success') toast(t('fd.runDoneToast', { id: run.id }), 'success')
      else toast(t('fd.runUndoneToast', { id: run.id }), 'error')
      load()
    }
  }

  // Node-level changes: toast announcement / waiting_gate title prefix + system notification
  function onNodeChanged(prev: { node_id: string; status: string }, next: any) {
    const rid = activeRun.value
    if (rid != null) nodePrevStatus.value[`${rid}:${next.node_id}`] = next.status
    const tier = classifyNodeChange(prev.status, next.status)
    if (tier === 'done') {
      toast(t('fd.nodeDoneToast', { rid, node: next.node_id }), 'success')
    } else if (tier === 'failed') {
      toast(t('fd.nodeFailedToast', { rid, node: next.node_id }), 'error')
    } else if (tier === 'rejected') {
      toast(t('fd.nodeRejectedToast', { rid, node: next.node_id }), 'error')
    } else if (tier === 'gate') {
      toast(t('fd.nodeGateToast', { rid, node: next.node_id, title: next.title || '' }).trim(), 'warning')
      notifyGate(rid!, next)
    }
  }

  const polling = usePolling(pollOnce)
  const degraded = polling.degraded

  watch(autoRefresh, (v) => {
    if (v) syncPolling()
    else polling.stop() // explicit user opt-out is the bottom line for a sense of control
  })

  // User switches to a historical run: polling follows, first silently fetching that run's nodes and resetting its baseline to avoid stale false diffs
  watch(activeRun, async (rid) => {
    if (rid == null || !pageData.value) return
    try {
      const { data: ns } = await getRunNodes(rid)
      nodes.value[rid] = ns || []
      for (const n of ns || []) nodePrevStatus.value[`${rid}:${n.node_id}`] = n.status
    } catch { /* silent: the next polling cycle covers it */ }
  })

  // Cross-page visibility of gate readiness: document.title prefix (minimal solution)
  const waitingGate = computed(() => runs.value.some((r) => r.status === 'waiting_gate'))
  const baseTitle = document.title
  watch(waitingGate, () => {
    document.title = waitingGate.value ? t('fd.titleWaitingGate', { title: baseTitle }) : baseTitle
  })
  onUnmounted(() => {
    document.title = baseTitle
  })

  // System notification (native Notification): sent only when document.hidden and permission granted;
  // the permission prompt is asked once at the first waiting_gate (denied means never asked again)
  let notifAsked = false
  function notifyGate(rid: number, node: any) {
    if (!('Notification' in window)) return
    if (Notification.permission === 'default' && !notifAsked) {
      notifAsked = true
      Notification.requestPermission()
      return
    }
    if (Notification.permission !== 'granted' || !document.hidden) return
    const n = new Notification(t('fd.notifTitle', { rid }), {
      body: t('fd.notifBody', { node: node.node_id, title: node.title || '' }),
    })
    n.onclick = () => {
      window.focus()
      n.close()
    }
  }

  // Refresh right after actions: one tick if polling is active (not waiting for the next cycle), otherwise a full page reload
  function refreshAfterOp() {
    if (polling.active.value) polling.tick()
    else load()
  }

  const activeRunRow = computed(() => runs.value.find((r) => r.id === activeRun.value) || null)

  // ---------- D: pause / resume ----------
  // Permission guards: pause/resume/branch keep theirs — their buttons still express denial
  // through the native :disabled mix (acting || !canWrite), so the handlers remain the gate.
  // start/decide/rerun carry no guards anymore: their only entries are the split family's
  // DeniedButtons (header start, WorkflowCard gate pair + rerun), which intercept a denied
  // click with an explaining toast before the action layer can run (disabled-semantics matrix).
  async function pause() {
    const run = activeRunRow.value
    if (!run || acting.value || !canWrite.value) return
    acting.value = true
    try {
      await pauseRunApi(run.id)
      toast(t('fd.pausedToast', { id: run.id }), 'success')
      refreshAfterOp()
    } catch {
      // 400 (state mismatch, e.g. already paused elsewhere) → interceptor toasts errMsg; refresh here corrects local state
      refreshAfterOp()
    } finally {
      acting.value = false
    }
  }
  async function resume() {
    const run = activeRunRow.value
    if (!run || acting.value || !canWrite.value) return
    acting.value = true
    try {
      await resumeRunApi(run.id)
      toast(t('fd.resumedToast', { id: run.id }), 'success')
      polling.start() // after resume the run is active again: restore polling immediately
      refreshAfterOp()
    } catch {
      refreshAfterOp()
    } finally {
      acting.value = false
    }
  }

  // ---------- E4: run template pin display ----------
  function pinsOf(run: any): Record<string, { name: string; version: number }> {
    try {
      const v = JSON.parse(run?.template_versions || '{}')
      return v && typeof v === 'object' ? v : {}
    } catch {
      return {} // parse failure, omit silently
    }
  }
  function tplPinsTitle(run: any): string {
    const pins = pinsOf(run)
    const parts = Object.entries(pins).map(([k, x]) => `${k}@v${x?.version}`)
    return parts.length ? t('fd.tplPinsTitle', { pins: parts.join(' · ') }) : ''
  }
  const activePins = computed(() => pinsOf(activeRunRow.value))
  const activeSpecPin = computed(() => activePins.value.spec?.version ?? null)

  async function start() {
    try {
      await createFeatureRun(fid.value)
      toast(t('fd.startedToast'), 'success')
      polling.start() // enter polling after launch, not a one-off bare load
      polling.tick()
    } catch (e) { toast(errMsg(e), 'error') }
  }

  async function decide(runId: number, node: string, approve: boolean) {
    try {
      if (approve) {
        // Gate "approve" skips confirmation: the button itself is the explicit approval action (explicitly decided in spec §5.2)
        await approveNode(runId, node, t('fd.gateApproveComment'))
      } else {
        const value = await promptDialog(t('fd.rejectLabel'), t('fd.rejectNodeTitle', { node }), '', true)
        if (value === null) return
        // §9.4 c: B4 rejection can target a shard (B4:SR{id} extended encoding); other targets keep plain node encoding
        const target = rejectTargets.value[node] || ''
        const srPick = rejectSRs.value[node] || 0
        const reject_target = target === 'B4' && srPick > 0 ? `B4:SR${srPick}` : target
        await rejectNode(runId, node, { comment: value, reject_target })
      }
      refreshAfterOp()
    } catch (e) { toast(errMsg(e), 'error') }
  }

  // Rejectable target steps: nodes whose step order precedes the current node.
  function nodesBefore(node: any) {
    return (nodes.value[activeRun.value!] || []).filter((x: any) => x.step < node.step && x.node_id !== node.node_id)
  }

  async function rerun(runId: number, node: string) {
    try { await rerunNode(runId, node); refreshAfterOp() }
    catch (e) { toast(errMsg(e), 'error') }
  }

  async function branch(runId: number, node: string) {
    if (!canWrite.value) return
    try {
      const { data } = await branchNode(runId, node)
      toast(t('fd.branchedToast', { id: data.run_id }), 'success')
      refreshAfterOp()
    } catch (e) { toast(errMsg(e), 'error') }
  }

  const wf: WorkflowRuns = {
    activeRun, activeRunRow, acting, degraded, autoRefresh,
    pause, resume, start, decide, rerun, branch, refreshAfterOp,
    stepClass, nodesBefore, tplPinsTitle, activeSpecPin,
    rejectTargets, rejectSRs,
  }
  provide(WorkflowRunsKey, wf)
  return wf
}
