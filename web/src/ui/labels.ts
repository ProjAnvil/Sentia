// Site-wide single source of term / status mappings (P1-5 §0.3).
// i18n (spec 2026-11-11-i18n DR4): Chinese is the primary table, English the mirror; functions resolve by current locale
// — components become bilingual with zero changes; a few exported constants (shard terms etc.) stay Chinese for now, to be paid down as P1 pages extract them.
// The UI layer must no longer show raw English statuses or term aliases (cycle/service [when standalone] etc.);
// every page's badge text and class must come from this file's functions; duplicate copies get deleted as they are found.
import { i18n } from '../i18n'

const isEN = () => i18n.global.locale.value === 'en-US'
function pick<T>(zh: Record<string, T>, en: Record<string, T>, key: string, fallback: T): T {
  return (isEN() ? en[key] : zh[key]) ?? fallback
}

// ---------- feature statuses ----------
const featureStateNames = {
  draft: '草稿', specified: '已出 spec', planned: '已排期',
  in_test: '测试中', accepted: '已验收', released: '已发布', archived: '已归档',
}
const featureStateNamesEn = {
  draft: 'Draft', specified: 'Specified', planned: 'Planned',
  in_test: 'In Test', accepted: 'Accepted', released: 'Released', archived: 'Archived',
}

export function featureStateName(s: string): string {
  return pick(featureStateNames, featureStateNamesEn, s, s)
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
const runStatusNames = {
  running: '运行中', waiting_gate: '等待审批', paused: '已暂停',
  failed: '失败', done: '已完成', rejected: '已驳回',
}
const runStatusNamesEn = {
  running: 'Running', waiting_gate: 'Awaiting approval', paused: 'Paused',
  failed: 'Failed', done: 'Done', rejected: 'Rejected',
}

export function runStatusName(s: string): string {
  return pick(runStatusNames, runStatusNamesEn, s, s)
}

const nodeStatusNames = {
  pending: '待执行', running: '执行中', waiting_gate: '等待审批',
  done: '已完成', failed: '失败', rejected: '已驳回',
}
const nodeStatusNamesEn = {
  pending: 'Pending', running: 'Running', waiting_gate: 'Awaiting approval',
  done: 'Done', failed: 'Failed', rejected: 'Rejected',
}

export function nodeStatusName(s: string): string {
  return pick(nodeStatusNames, nodeStatusNamesEn, s, s)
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
const pipelineStatusNames = {
  queued: '排队中', dispatching: '运行中', coding: '运行中', testing: '运行中', reporting: '运行中',
  waiting_review: '等审核', paused: '已暂停', success: '成功', failed: '失败',
  cancelled: '已取消', rejected: '已驳回',
}
const pipelineStatusNamesEn = {
  queued: 'Queued', dispatching: 'Running', coding: 'Running', testing: 'Running', reporting: 'Running',
  waiting_review: 'In Review', paused: 'Paused', success: 'Success', failed: 'Failed',
  cancelled: 'Cancelled', rejected: 'Rejected',
}

export function pipelineStatusName(s: string): string {
  return pick(pipelineStatusNames, pipelineStatusNamesEn, s, s)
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
const testResultNames = { pass: '通过', fail: '失败', '': '未执行' }
const testResultNamesEn = { pass: 'Pass', fail: 'Fail', '': 'Not run' }

export function testResultName(r: string | null | undefined): string {
  return pick(testResultNames, testResultNamesEn, r || '', r || '未执行')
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
const defectSeverityNames = { blocker: '阻塞', major: '严重', minor: '一般' }
const defectSeverityNamesEn = { blocker: 'Blocker', major: 'Major', minor: 'Minor' }

export function defectSeverityName(s: string): string {
  return pick(defectSeverityNames, defectSeverityNamesEn, s, s)
}

export const defectSeverityClass: Record<string, string> = {
  blocker: 'badge-soft badge-error',
  major: 'badge-soft badge-warning',
  minor: 'badge-soft badge-info',
}

export function defectSeverityBadgeClass(s: string): string {
  return defectSeverityClass[s] || 'badge-soft'
}

const defectStatusNames = {
  open: '待处理', in_progress: '处理中', fixed: '已修复', verified: '已验证', wont_fix: '不予修复',
}
const defectStatusNamesEn = {
  open: 'Open', in_progress: 'In Progress', fixed: 'Fixed', verified: 'Verified', wont_fix: "Won't Fix",
}

export function defectStatusName(s: string): string {
  return pick(defectStatusNames, defectStatusNamesEn, s, s)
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

// ---------- template types ----------
const tplKindNames = { spec: 'spec 模板', plan: 'plan 模板', testcase: '用例模板', release: '发布模板' }
const tplKindNamesEn = { spec: 'Spec template', plan: 'Plan template', testcase: 'Test case template', release: 'Release template' }

export function tplKindName(k: string): string {
  return pick(tplKindNames, tplKindNamesEn, k, k)
}

// ---------- release statuses ----------
const releaseStatusNames = { draft: '草稿', archived: '已归档' }
const releaseStatusNamesEn = { draft: 'Draft', archived: 'Archived' }

export function releaseStatusName(s: string): string {
  return pick(releaseStatusNames, releaseStatusNamesEn, s, s)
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
const recordTypeNames = { frozen_spec: 'spec 冻结', release_pkg: '发布包' }
const recordTypeNamesEn = { frozen_spec: 'Spec Freeze', release_pkg: 'Release Package' }

export function recordTypeName(s: string): string {
  return pick(recordTypeNames, recordTypeNamesEn, s, s)
}

export const recordTypeClass: Record<string, string> = {
  frozen_spec: 'badge-soft badge-info',
  release_pkg: 'badge-soft badge-success',
}

export function recordTypeBadgeClass(s: string): string {
  return recordTypeClass[s] || 'badge-soft'
}

const indexedNames = { done: '已入索引', pending: '待索引' }
const indexedNamesEn = { done: 'Indexed', pending: 'Pending index' }
const indexedClass: Record<string, string> = {
  done: 'badge-ghost badge-xs',
  pending: 'badge-warning badge-xs',
}

// Index badge: returns class + copy; the hover-time title is assembled by the component from indexed_at (spec §5.2)
export function indexedBadge(indexedAt: string | null | undefined): { cls: string; name: string } {
  const k = indexedAt ? 'done' : 'pending'
  return { cls: indexedClass[k], name: pick(indexedNames, indexedNamesEn, k, k) }
}

// ---------- Requirement tiers and linkage sources (materials-to-specs v2 §9.2/§9.3) ----------
// Business requirements = entries (requirement) split from the PRD (feature); system requirements = the
// microservice-level requirement unit of a feature × repo (optionally tracing back to one entry). All copy site-wide resolves through this section; no more scattered hardcodes.
const requirementLayerNames = { business: '业务需求', system: '系统需求' }
const requirementLayerNamesEn = { business: 'Business requirement', system: 'System requirement' }

export function requirementLayerName(l: string): string {
  return pick(requirementLayerNames, requirementLayerNamesEn, l, l)
}

// Source annotation for FeatureDetail's microservice union display: feature_repos explicit declaration (PRD level)
// vs requirement_repos entry-level inference (B2 attach).
const repoSourceNames = { declared: 'PRD 声明', derived: '条目挂靠' }
const repoSourceNamesEn = { declared: 'PRD declared', derived: 'From requirement' }

export function repoSourceName(s: string): string {
  return pick(repoSourceNames, repoSourceNamesEn, s, s)
}

// Copy for the entry point that gathers project-unlinked materials in the "all projects" view (§4.1: when a specific project is selected, strict
// filtering hides it; unlinked materials appear only in the all-projects view as a badge and can be attached later).
export const unlinkedProjectLabel = '未关联项目'

// ---------- spec/plan shard terms (materials-to-specs v2 §9.4 P1) ----------
// legacy = the feature-level full-document row from before sharding (specs.system_requirement_id = 0/NULL),
// kept read-only without forced attribution (§9.4 a/h); group-header copy site-wide resolves through this section.
export const SPEC_LEGACY_GROUP_LABEL = '未分片（legacy）'
// When a shard is referenced without an explicit version, spec_version may be omitted; the backend takes the shard's latest frozen version (§9.4 g).
export const SPEC_AUTO_LATEST_FROZEN = '自动取最新冻结版'
// The "no shard" option in the B4 gate-rejection shard dropdown (whole-node rejection; reject_target carries no SR encoding).
export const REJECT_SHARD_NONE = '整节点（不分片）'

// ---------- repo-scan import (RepoScan P0) preview-row statuses ----------
export const scanRowStatusNames = {
  registered: '已注册',
  fresh: '新发现',
  duplicate: '本次重复',
  root: '根目录',
  noRemote: '无远程',
  noGit: '非 git',
} as const
export const scanRowStatusNamesEn = {
  registered: 'Registered',
  fresh: 'New',
  duplicate: 'Duplicate',
  root: 'Root',
  noRemote: 'No remote',
  noGit: 'Non-git',
} as const
export function scanRowStatusName(k: keyof typeof scanRowStatusNames): string {
  return pick(scanRowStatusNames as Record<string, string>, scanRowStatusNamesEn as Record<string, string>, k, k)
}

// ---------- RBAC action names (for disabled tooltips, B2) ----------
// i18n: the dictionary source lives in @/i18n (action.*); forwarding here keeps existing import paths unchanged.
import { tKey } from '../i18n'

export function actionName(a: string): string {
  return tKey('action', a, a)
}

// Insufficient-permission notice copy (B2 disabled tooltip)
export function rbacDeniedText(actions: string[]): string {
  const names = actions.map(actionName).join(' / ')
  return isEN() ? `Requires "${names}" permission. Contact an administrator.` : `需要「${names}」权限，可联系管理员`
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
