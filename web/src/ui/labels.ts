// Site-wide single source of term / status mappings (P1-5 §0.3).
// i18n (spec 2026-11-11-i18n DR4): every zh/en display value lives in the i18n dictionaries'
// label.* namespace (moved byte-for-byte from the former in-file tables in batch3 task C);
// the functions below resolve by current locale — components become bilingual with zero
// changes, and the last Chinese-only constants are gone (specLegacyGroupLabel follows the
// locale; templates reach shard/unlinked copy via label.* t() calls).
// The UI layer must no longer show raw English statuses or term aliases (cycle/service [when standalone] etc.);
// every page's badge text and class must come from this file's functions; duplicate copies get deleted as they are found.
import { i18n } from '../i18n'

// Resolve a label.* dictionary key with a raw fallback: unknown status codes render as-is
// instead of leaking the key path (vue-i18n's t() returns the full key when a translation is missing).
function labelT(key: string, fallback: string): string {
  const full = `label.${key}`
  const v = i18n.global.t(full)
  return v === full ? fallback : v
}

// ---------- feature statuses ----------
export function featureStateName(s: string): string {
  return labelT(`featureState.${s}`, s)
}

export const featureStateClass: Record<string, string> = {
  draft: 'badge-soft',
  specified: 'badge-soft badge-info',
  planned: 'badge-soft badge-warning',
  in_test: 'badge-soft badge-warning',
  accepted: 'badge-soft badge-success',
  released: 'badge-soft badge-success',
  archived: 'badge-soft',
}

export function featureStateBadgeClass(s: string): string {
  return featureStateClass[s] || 'badge-soft'
}

// ---------- workflow run / node statuses ----------
export function runStatusName(s: string): string {
  return labelT(`runStatus.${s}`, s)
}

// Run-status badge classes (workflows page rows; the value domain mirrors
// nodeStatus plus the run-only `paused`): every badge class site-wide comes
// from this file, so the mapping lives here next to runStatusName.
export const runStatusClass: Record<string, string> = {
  running: 'badge-soft badge-info',
  waiting_gate: 'badge-soft badge-warning',
  paused: 'badge-soft badge-warning',
  done: 'badge-soft badge-success',
  failed: 'badge-soft badge-error',
  rejected: 'badge-soft badge-error',
}

export function runStatusBadgeClass(s: string): string {
  return runStatusClass[s] || 'badge-soft'
}

export function nodeStatusName(s: string): string {
  return labelT(`nodeStatus.${s}`, s)
}

export const nodeStatusClass: Record<string, string> = {
  pending: 'badge-soft',
  running: 'badge-soft badge-info',
  waiting_gate: 'badge-soft badge-warning',
  done: 'badge-soft badge-success',
  failed: 'badge-soft badge-error',
  rejected: 'badge-soft badge-error',
}

export function nodeStatusBadgeClass(s: string): string {
  return nodeStatusClass[s] || 'badge-soft'
}

// ---------- pipeline statuses (absorbs the two STATUS constants from Pipelines.vue / PipelineDetail.vue) ----------
export function pipelineStatusName(s: string): string {
  return labelT(`pipelineStatus.${s}`, s)
}

export const pipelineStatusClass: Record<string, string> = {
  queued: 'badge-soft',
  dispatching: 'badge-soft badge-info',
  coding: 'badge-soft badge-info',
  testing: 'badge-soft badge-info',
  reporting: 'badge-soft badge-info',
  waiting_review: 'badge-soft badge-warning',
  paused: 'badge-soft badge-warning',
  success: 'badge-soft badge-success',
  failed: 'badge-soft badge-error',
  cancelled: 'badge-soft badge-error',
  rejected: 'badge-soft badge-error',
}

export function pipelineStatusBadgeClass(s: string): string {
  return pipelineStatusClass[s] || 'badge-soft'
}

// ---------- test results ----------
export function testResultName(r: string | null | undefined): string {
  return labelT(`testResult.${r || 'none'}`, r || '未执行')
}

export const testResultClass: Record<string, string> = {
  pass: 'badge-soft badge-success',
  fail: 'badge-soft badge-error',
  '': 'badge-soft',
}

export function testResultBadgeClass(r: string | null | undefined): string {
  return testResultClass[r || ''] || 'badge-soft'
}

// ---------- defect severities / statuses (sidebar IA spec §11) ----------
export function defectSeverityName(s: string): string {
  return labelT(`defectSeverity.${s}`, s)
}

export const defectSeverityClass: Record<string, string> = {
  blocker: 'badge-soft badge-error',
  major: 'badge-soft badge-warning',
  minor: 'badge-soft badge-info',
}

export function defectSeverityBadgeClass(s: string): string {
  return defectSeverityClass[s] || 'badge-soft'
}

export function defectStatusName(s: string): string {
  return labelT(`defectStatus.${s}`, s)
}

export const defectStatusClass: Record<string, string> = {
  open: 'badge-soft',
  in_progress: 'badge-soft badge-info',
  fixed: 'badge-soft badge-warning',
  verified: 'badge-soft badge-success',
  wont_fix: 'badge-soft badge-neutral',
}

export function defectStatusBadgeClass(s: string): string {
  return defectStatusClass[s] || 'badge-soft'
}

// Value domains mirrored from model.DefectStatuses / DefectSeverities (filter options, flow buttons)
export const DEFECT_STATUSES = ['open', 'in_progress', 'fixed', 'verified', 'wont_fix'] as const
export const DEFECT_SEVERITIES = ['blocker', 'major', 'minor'] as const

// Scale-readiness D5: value domain mirrored from model.FeatureStates (Features filter
// options; the paginated /features endpoint 400s on unknown status values, so mount
// URL seeds are validated against this list before being sent)
export const FEATURE_STATES = [
  'draft', 'specified', 'planned', 'implementing', 'in_test', 'accepted', 'released', 'archived',
] as const

// ---------- template types ----------
export function tplKindName(k: string): string {
  return labelT(`tplKind.${k}`, k)
}

// ---------- release statuses ----------
export function releaseStatusName(s: string): string {
  return labelT(`releaseStatus.${s}`, s)
}

export const releaseStatusClass: Record<string, string> = {
  draft: 'badge-soft',
  archived: 'badge-soft badge-success',
}

export function releaseStatusBadgeClass(s: string): string {
  return releaseStatusClass[s] || 'badge-soft'
}

// ---------- archive record types / index state (knowledge-archive spec §5.2) ----------
// frozen_spec = the frozen spec shard snapshot from B4, release_pkg = the B8 release summary package;
// indexed_at empty = pending index (warning = not finished, not a fault), non-empty = indexed.
export function recordTypeName(s: string): string {
  return labelT(`recordType.${s}`, s)
}

export const recordTypeClass: Record<string, string> = {
  frozen_spec: 'badge-soft badge-info',
  release_pkg: 'badge-soft badge-success',
}

export function recordTypeBadgeClass(s: string): string {
  return recordTypeClass[s] || 'badge-soft'
}

const indexedClass: Record<string, string> = {
  done: 'badge-ghost badge-xs',
  pending: 'badge-warning badge-xs',
}

// Index badge: returns class + copy; the hover-time title is assembled by the component from indexed_at (spec §5.2)
export function indexedBadge(indexedAt: string | null | undefined): { cls: string; name: string } {
  const k = indexedAt ? 'done' : 'pending'
  return { cls: indexedClass[k], name: labelT(`indexed.${k}`, k) }
}

// ---------- Requirement tiers and linkage sources (materials-to-specs v2 §9.2/§9.3) ----------
// Business requirements = entries (requirement) split from the PRD (feature); system requirements = the
// microservice-level requirement unit of a feature × repo (optionally tracing back to one entry). All copy site-wide resolves through this section; no more scattered hardcodes.
export function requirementLayerName(l: string): string {
  return labelT(`requirementLayer.${l}`, l)
}

// Source annotation for FeatureDetail's microservice union display: feature_repos explicit declaration (PRD level)
// vs requirement_repos entry-level inference (B2 attach).
export function repoSourceName(s: string): string {
  return labelT(`repoSource.${s}`, s)
}

// ---------- spec/plan shard terms (materials-to-specs v2 §9.4 P1) ----------
// legacy = the feature-level full-document row from before sharding (specs.system_requirement_id = 0/NULL),
// kept read-only without forced attribution (§9.4 a/h); group-header copy site-wide resolves through this section.
// Function (not constant) since batch3 task C: resolves via label.shard.legacyGroup, so EN switches live —
// the former Chinese-only constant rendered Chinese in EN locale.
export function specLegacyGroupLabel(): string {
  return labelT('shard.legacyGroup', '未分片（legacy）')
}

// ---------- repo-scan import (RepoScan P0) preview-row statuses ----------
// Preview-row status keys; display values live in label.scanRowStatus (i18n dictionaries).
export type ScanRowStatusKey = 'registered' | 'fresh' | 'duplicate' | 'root' | 'noRemote' | 'noGit'

export function scanRowStatusName(k: ScanRowStatusKey): string {
  return labelT(`scanRowStatus.${k}`, k)
}

// ---------- RBAC action names (for disabled tooltips, B2) ----------
// i18n: the dictionary source lives in @/i18n (action.*); forwarding here keeps existing import paths unchanged.
import { tKey } from '../i18n'

export function actionName(a: string): string {
  return tKey('action', a, a)
}

// Insufficient-permission notice copy (B2 disabled tooltip); {names} (joined action names) is the only interpolation
export function rbacDeniedText(actions: string[]): string {
  return i18n.global.t('label.rbacDenied', { names: actions.map(actionName).join(' / ') })
}

// ---------- group-name display (i18n DR3: English keys in DB, Chinese at the display layer) ----------
export function groupName(g: string): string {
  return tKey('group', g, g)
}

// ---------- menu/settings-item display (i18n DR2/DR5) ----------
export function menuLabel(key: string, fallback: string): string {
  return tKey('menu', key, fallback)
}
export function settingLabel(key: string, fallback: string): string {
  return tKey('setting', key, fallback)
}
