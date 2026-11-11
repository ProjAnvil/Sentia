// 全站唯一术语 / 状态映射源（P1-5 §0.3）。
// i18n（规格 2026-11-11-i18n DR4）：中文为主表、英文为镜像表，函数按当前 locale
// 取值——组件零改动即双语；少数导出常量（分片术语等）暂中文，随 P1 页面抽取清偿。
// UI 层禁止再出现裸状态英文与术语别名（周期/服务〔单用时〕等）；
// 各页 badge 文本与 class 一律经本文件函数取值，多处副本随改随删。
import { i18n } from '../i18n'

const isEN = () => i18n.global.locale.value === 'en-US'
function pick<T>(zh: Record<string, T>, en: Record<string, T>, key: string, fallback: T): T {
  return (isEN() ? en[key] : zh[key]) ?? fallback
}

// ---------- feature 状态 ----------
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
  return featureStateClass[s] || 'badge-ghost'
}

// ---------- workflow run / 节点状态 ----------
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
  return nodeStatusClass[s] || 'badge-ghost'
}

// ---------- 执行流水线状态（吸收 Pipelines.vue / PipelineDetail.vue 两份 STATUS 常量） ----------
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
  return pipelineStatusClass[s] || 'badge-ghost'
}

// ---------- 测试结果 ----------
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
  return testResultClass[r || ''] || 'badge-ghost'
}

// ---------- 模板类型 ----------
const tplKindNames = { spec: 'spec 模板', plan: 'plan 模板', testcase: '用例模板', release: '发布模板' }
const tplKindNamesEn = { spec: 'Spec template', plan: 'Plan template', testcase: 'Test case template', release: 'Release template' }

export function tplKindName(k: string): string {
  return pick(tplKindNames, tplKindNamesEn, k, k)
}

// ---------- 发布单状态 ----------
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
  return releaseStatusClass[s] || 'badge-ghost'
}

// ---------- 需求分层与关联来源（物料关联规格 v2 §9.2/§9.3） ----------
// 业务需求 = PRD(feature) 拆出的条目（requirement）；系统需求 = feature × repo 的
// 微服务级需求单元（可选溯源一条条目）。全站文案统一经本节取值，不再散落硬编码。
const requirementLayerNames = { business: '业务需求', system: '系统需求' }
const requirementLayerNamesEn = { business: 'Business requirement', system: 'System requirement' }

export function requirementLayerName(l: string): string {
  return pick(requirementLayerNames, requirementLayerNamesEn, l, l)
}

// FeatureDetail 微服务并集展示的来源标注：feature_repos 显式声明（PRD 级）
// vs requirement_repos 条目级推导（B2 挂靠）。
const repoSourceNames = { declared: 'PRD 声明', derived: '条目挂靠' }
const repoSourceNamesEn = { declared: 'PRD declared', derived: 'From requirement' }

export function repoSourceName(s: string): string {
  return pick(repoSourceNames, repoSourceNamesEn, s, s)
}

// 「全部项目」视图下未关联 project 物料的收敛入口文案（§4.1：选定具体项目时严格
// 过滤不出现，未关联物料只在全部视图以 badge 呈现并可补挂）。
export const unlinkedProjectLabel = '未关联项目'

// ---------- spec/plan 分片术语（物料关联规格 v2 §9.4 P1） ----------
// legacy = 分片前的 feature 级全量文档行（specs.system_requirement_id = 0/NULL），
// 只读保留不强行归属（§9.4 a/h）；分组头文案全站统一经本节取值。
export const SPEC_LEGACY_GROUP_LABEL = '未分片（legacy）'
// 分片引用且未显式选版本时 spec_version 可缺省，后端取该分片最新冻结版（§9.4 g）。
export const SPEC_AUTO_LATEST_FROZEN = '自动取最新冻结版'
// B4 gate 驳回分片下拉的「不分片」选项（整节点驳回，reject_target 不带 SR 编码）。
export const REJECT_SHARD_NONE = '整节点（不分片）'

// ---------- 代码库扫描接入（RepoScan P0）预览行状态 ----------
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

// ---------- RBAC 动作名（置灰 tooltip 用，B2）----------
// i18n：字典源在 @/i18n（action.*），此处转发保持既有 import 路径不变。
import { tKey } from '../i18n'

export function actionName(a: string): string {
  return tKey('action', a, a)
}

// 权限不足提示文案（B2 置灰 tooltip）
export function rbacDeniedText(actions: string[]): string {
  const names = actions.map(actionName).join(' / ')
  return isEN() ? `Requires "${names}" permission. Contact an administrator.` : `需要「${names}」权限，可联系管理员`
}

// ---------- 组名展示（i18n DR3：DB 英文键，展示层中文）----------
export function groupName(g: string): string {
  return tKey('group', g, g)
}

// ---------- 菜单/设置项展示（i18n DR2/DR5）----------
export function menuLabel(key: string, fallback: string): string {
  return tKey('menu', key, fallback)
}
export function settingLabel(key: string, fallback: string): string {
  return tKey('setting', key, fallback)
}
