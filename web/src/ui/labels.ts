// 全站唯一术语 / 状态映射源（P1-5 §0.3）。
// UI 层禁止再出现裸状态英文与术语别名（周期/服务〔单用时〕等）；
// 各页 badge 文本与 class 一律经本文件函数取值，多处副本随改随删。

// ---------- feature 状态 ----------
export const featureStateNames: Record<string, string> = {
  draft: '草稿',
  specified: '已出 spec',
  planned: '已排期',
  in_test: '测试中',
  accepted: '已验收',
  released: '已发布',
  archived: '已归档',
}

export function featureStateName(s: string): string {
  return featureStateNames[s] || s
}

export const featureStateClass: Record<string, string> = {
  draft: 'badge-ghost',
  specified: 'badge-info',
  planned: 'badge-warning',
  in_test: 'badge-warning',
  accepted: 'badge-success',
  released: 'badge-success',
  archived: 'badge-ghost',
}

export function featureStateBadgeClass(s: string): string {
  return featureStateClass[s] || 'badge-ghost'
}

// ---------- workflow run / 节点状态 ----------
export const runStatusNames: Record<string, string> = {
  running: '运行中',
  waiting_gate: '等待审批',
  paused: '已暂停',
  failed: '失败',
  done: '已完成',
  rejected: '已驳回',
}

export function runStatusName(s: string): string {
  return runStatusNames[s] || s
}

export const nodeStatusNames: Record<string, string> = {
  pending: '待执行',
  running: '执行中',
  waiting_gate: '等待审批',
  done: '已完成',
  failed: '失败',
  rejected: '已驳回',
}

export function nodeStatusName(s: string): string {
  return nodeStatusNames[s] || s
}

export const nodeStatusClass: Record<string, string> = {
  pending: 'badge-ghost',
  running: 'badge-info',
  waiting_gate: 'badge-warning',
  done: 'badge-success',
  failed: 'badge-error',
  rejected: 'badge-error',
}

export function nodeStatusBadgeClass(s: string): string {
  return nodeStatusClass[s] || 'badge-ghost'
}

// ---------- 执行流水线状态（吸收 Pipelines.vue / PipelineDetail.vue 两份 STATUS 常量） ----------
export const pipelineStatusNames: Record<string, string> = {
  queued: '排队中',
  dispatching: '运行中',
  coding: '运行中',
  testing: '运行中',
  reporting: '运行中',
  waiting_review: '等审核',
  paused: '已暂停',
  success: '成功',
  failed: '失败',
  cancelled: '已取消',
  rejected: '已驳回',
}

export function pipelineStatusName(s: string): string {
  return pipelineStatusNames[s] || s
}

export const pipelineStatusClass: Record<string, string> = {
  queued: 'badge-ghost',
  dispatching: 'badge-info',
  coding: 'badge-info',
  testing: 'badge-info',
  reporting: 'badge-info',
  waiting_review: 'badge-warning',
  paused: 'badge-warning',
  success: 'badge-success',
  failed: 'badge-error',
  cancelled: 'badge-error',
  rejected: 'badge-error',
}

export function pipelineStatusBadgeClass(s: string): string {
  return pipelineStatusClass[s] || 'badge-ghost'
}

// ---------- 测试结果 ----------
export const testResultNames: Record<string, string> = {
  pass: '通过',
  fail: '失败',
  '': '未执行',
}

export function testResultName(r: string | null | undefined): string {
  return testResultNames[r || ''] || r || '未执行'
}

export const testResultClass: Record<string, string> = {
  pass: 'badge-success',
  fail: 'badge-error',
  '': 'badge-ghost',
}

export function testResultBadgeClass(r: string | null | undefined): string {
  return testResultClass[r || ''] || 'badge-ghost'
}

// ---------- 模板类型 ----------
export const tplKindNames: Record<string, string> = {
  spec: 'spec 模板',
  plan: 'plan 模板',
  testcase: '用例模板',
  release: '发布模板',
}

export function tplKindName(k: string): string {
  return tplKindNames[k] || k
}

// ---------- 发布单状态 ----------
export const releaseStatusNames: Record<string, string> = {
  draft: '草稿',
  archived: '已归档',
}

export function releaseStatusName(s: string): string {
  return releaseStatusNames[s] || s
}

export const releaseStatusClass: Record<string, string> = {
  draft: 'badge-ghost',
  archived: 'badge-success',
}

export function releaseStatusBadgeClass(s: string): string {
  return releaseStatusClass[s] || 'badge-ghost'
}

// ---------- 需求分层与关联来源（物料关联规格 v2 §9.2/§9.3） ----------
// 业务需求 = PRD(feature) 拆出的条目（requirement）；系统需求 = feature × repo 的
// 微服务级需求单元（可选溯源一条条目）。全站文案统一经本节取值，不再散落硬编码。
export const requirementLayerNames: Record<string, string> = {
  business: '业务需求',
  system: '系统需求',
}

export function requirementLayerName(l: string): string {
  return requirementLayerNames[l] || l
}

// FeatureDetail 微服务并集展示的来源标注：feature_repos 显式声明（PRD 级）
// vs requirement_repos 条目级推导（B2 挂靠）。
export const repoSourceNames: Record<string, string> = {
  declared: 'PRD 声明',
  derived: '条目挂靠',
}

export function repoSourceName(s: string): string {
  return repoSourceNames[s] || s
}

// ---------- 代码库扫描接入（RepoScan P0）预览行状态 ----------
export const scanRowStatusNames = {
  registered: '已注册',
  fresh: '新发现',
  duplicate: '本次重复',
  root: '根目录',
  noRemote: '无远程',
  noGit: '非 git',
} as const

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

// ---------- RBAC 动作名（置灰 tooltip 用，B2） ----------
export const actionNames: Record<string, string> = {
  'feature:read': '查看功能',
  'feature:write': '编辑功能与流程',
  'prd:write': '编辑 PRD 与规格',
  'entity:write': '管理物料配置',
  'gate:confirm': '审批 gate',
  'testcase:write': '管理用例',
  'org:write': '管理人员',
  'matrix:write': '调整权限矩阵',
  'chat:use': '使用问答',
  'llm:write': '配置大模型',
  'plugin:write': '管理插件中心',
  'audit:read': '查看审计日志',
}

export function actionName(a: string): string {
  return actionNames[a] || a
}

// 权限不足提示文案（B2 置灰 tooltip）
export function rbacDeniedText(actions: string[]): string {
  const names = actions.map(actionName).join(' / ')
  return `需要「${names}」权限，可联系管理员`
}
