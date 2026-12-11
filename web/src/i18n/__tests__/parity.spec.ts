// parity.spec.ts: zh-CN / en-US dictionaries must carry identical key sets
// (i18n spec DR; PRD onboarding acceptance #5). Values may differ, keys may not.
import { describe, expect, it } from 'vitest'
import zh from '../zh-CN'
import en from '../en-US'

function flatten(obj: Record<string, unknown>, prefix = ''): string[] {
  return Object.entries(obj).flatMap(([k, v]) => {
    const key = prefix ? `${prefix}.${k}` : k
    return v && typeof v === 'object' ? flatten(v as Record<string, unknown>, key) : [key]
  })
}

// S4 UI copy contract: every key consumed by the kbcli screens must exist in
// both dictionaries. Parity alone cannot catch a key missing from both.
const REQUIRED_S4_KEYS = [
  'kb.manage.title', 'kb.manage.subtitle', 'kb.manage.listTitle', 'kb.manage.empty',
  'kb.manage.colName', 'kb.manage.colOrigin', 'kb.manage.colStatus', 'kb.manage.colUpdated',
  'kb.manage.colActions', 'kb.manage.index', 'kb.manage.update', 'kb.manage.rebuild',
  'kb.manage.remove', 'kb.manage.details', 'kb.manage.detailTitle', 'kb.manage.detailRoot',
  'kb.manage.detailIndexPath', 'kb.manage.detailRevision', 'kb.manage.detailChunks',
  'kb.manage.detailBuiltAt', 'kb.manage.detailChangedFiles', 'kb.manage.detailLastError',
  'kb.manage.detailMaterialHash', 'kb.manage.schedule', 'kb.manage.syncNow',
  'kb.manage.verify', 'kb.manage.materialize', 'kb.manage.rebuildConfirm',
  'kb.manage.indexToast', 'kb.manage.updateToast', 'kb.manage.rebuildToast',
  'kb.manage.removeToast', 'kb.manage.scheduleToast',
  'kb.add.title', 'kb.add.scvTitle', 'kb.add.scvHint', 'kb.add.scvEmpty',
  'kb.add.scvAdd', 'kb.add.localTitle', 'kb.add.localPathLabel', 'kb.add.localNameLabel',
  'kb.add.localPathPlaceholder', 'kb.add.submit', 'kb.add.addedToast',
  'kb.add.errPath', 'kb.add.errName',
  'kb.discover.title', 'kb.discover.subtitle', 'kb.discover.empty',
  'kb.discover.colPath', 'kb.discover.colSource', 'kb.discover.colAction',
  'kb.discover.add', 'kb.discover.added', 'kb.discover.refresh', 'kb.discover.readOnlyNote',
  'kb.status.title', 'kb.status.empty', 'kb.status.notBuilt', 'kb.status.building',
  'kb.status.updating', 'kb.status.ready', 'kb.status.hasUpdates',
  'kb.status.needsRebuild', 'kb.status.failed', 'kb.status.builtAt',
  'kb.status.changedFiles', 'kb.status.lastError', 'kb.status.summary',
  'kb.status.changedMarker',
  'kb.config.title', 'kb.config.subtitle', 'kb.config.colSetting',
  'kb.config.colDefault', 'kb.config.colOverride', 'kb.config.colEffective',
  'kb.config.groupCode', 'kb.config.groupRetrieval', 'kb.config.groupPerformance',
  'kb.config.groupAdvanced', 'kb.config.locked', 'kb.config.lockedIntent',
  'kb.config.lockedMemory', 'kb.config.poweredBy', 'kb.config.save',
  'kb.config.saved', 'kb.config.noOverride', 'kb.config.errInvalid',
  'kb.config.scheduleLabel', 'kb.config.scheduleHint', 'kb.config.scheduleUnit',
  'chat.kb.evidenceTitle', 'chat.kb.evidenceEmpty', 'chat.kb.evidenceKb',
  'chat.kb.evidencePath', 'chat.kb.evidenceLines', 'chat.kb.openSource',
  'chat.kb.staleMarker', 'chat.kb.stagesTitle', 'chat.kb.stageName',
  'chat.kb.stageStatus', 'chat.kb.stageDuration',
  'repo.scv.tab', 'repo.scv.title', 'repo.scv.subtitle', 'repo.scv.empty',
  'repo.scv.colName', 'repo.scv.colHead', 'repo.scv.colPath', 'repo.scv.colStatus',
  'repo.scv.add', 'repo.scv.added', 'repo.scv.homeLabel', 'repo.scv.analysisLabel',
  'repo.scv.reposDirLabel', 'repo.scv.errAdd',
]

// Coding executor settings card (woca default / claude fallback): both the
// system card in Settings → General and the project card on ProjectDetail
// consume these keys; parity alone cannot catch a key missing from both.
const REQUIRED_AGENT_EXECUTOR_KEYS = [
  'settings.agentExecutor.legend', 'settings.agentExecutor.hint',
  'settings.agentExecutor.engineWoca', 'settings.agentExecutor.engineClaude',
  'settings.agentExecutor.followSystem', 'settings.agentExecutor.selectLabel',
  'settings.agentExecutor.systemDefault', 'settings.agentExecutor.effective',
  'settings.agentExecutor.sourceProject', 'settings.agentExecutor.sourceSystem',
  'settings.agentExecutor.readonlyHint', 'settings.agentExecutor.needProject',
  'settings.agentExecutor.save', 'settings.agentExecutor.savedToast',
]

// Review-agent defect drafts and their code-jump deep links: parity alone
// cannot catch a key missing from both dictionaries.
const REQUIRED_DEFECT_DRAFT_KEYS = [
  'defect.draftsEntry', 'defect.source.review',
  'repoBrowser.jumpLine', 'repoBrowser.jumpLineHint',
  'defectDrafts.title', 'defectDrafts.subtitle', 'defectDrafts.backToList',
  'defectDrafts.filterStatus', 'defectDrafts.statusAll', 'defectDrafts.statusDraft',
  'defectDrafts.statusConfirmed', 'defectDrafts.statusRejected',
  'defectDrafts.status.draft', 'defectDrafts.status.confirmed', 'defectDrafts.status.rejected',
  'defectDrafts.loadFailed', 'defectDrafts.empty', 'defectDrafts.emptyFiltered',
  'defectDrafts.evidenceTitle', 'defectDrafts.evidenceEmpty', 'defectDrafts.jumpHint',
  'defectDrafts.repoUnresolved', 'defectDrafts.openCode', 'defectDrafts.shaNote',
  'defectDrafts.confirm', 'defectDrafts.reject', 'defectDrafts.rejectConfirm',
  'defectDrafts.confirmToast', 'defectDrafts.rejectToast', 'defectDrafts.confirmedBy',
  'defectDrafts.rejected', 'defectDrafts.reviewRun', 'defectDrafts.pipeline',
  'defectDrafts.repoId', 'defectDrafts.headSha', 'defectDrafts.baseSha',
]

// Automatic code defect review switch on Settings → General.
const REQUIRED_AGENT_AUTO_REVIEW_KEYS = [
  'settings.agentAutoReview.legend', 'settings.agentAutoReview.hint',
  'settings.agentAutoReview.toggleAria', 'settings.agentAutoReview.on',
  'settings.agentAutoReview.off', 'settings.agentAutoReview.readonlyHint',
  'settings.agentAutoReview.scopeHint', 'settings.agentAutoReview.savedToast',
]

const REQUIRED_PERMISSION_KEYS = [
  'org.permissionsTab', 'org.roleSelectLabel', 'org.roleSelectAria',
  'org.searchPermissionsPlaceholder', 'org.searchPermissionsAria',
  'org.permissionSearchEmpty', 'org.permissionsEmpty', 'org.permissionToggleDenied',
  'org.permissionGroup.audit', 'org.permissionGroup.knowledge', 'org.permissionGroup.requirements',
  'org.permissionGroup.testing', 'org.permissionGroup.ai', 'org.permissionGroup.organization',
  'org.permissionGroup.materials', 'org.permissionGroup.roles',
  'org.permissionName.auditRead', 'org.permissionName.kbAdd', 'org.permissionName.kbWrite',
  'org.permissionName.viewRequirements', 'org.permissionName.manageRequirements',
  'org.permissionName.managePrd', 'org.permissionName.approveFlow',
  'org.permissionName.manageTestCases', 'org.permissionName.manageDefects',
  'org.permissionName.useAiChat', 'org.permissionName.manageModelServices',
  'org.permissionName.managePlugins', 'org.permissionName.managePeople',
  'org.permissionName.manageDesignMaterials', 'org.permissionName.manageProjectMaterials',
  'org.permissionName.manageRoles', 'org.permissionName.manageDocumentTemplates', 'org.permissionName.unknown',
]

function hasKey(dict: Record<string, unknown>, key: string): boolean {
  const node = key.split('.').reduce<unknown>(
    (current, part) => current && typeof current === 'object'
      ? (current as Record<string, unknown>)[part]
      : undefined,
    dict,
  )
  return node !== undefined
}

describe('i18n dictionary parity', () => {
  it('zh-CN and en-US expose exactly the same keys', () => {
    const zhKeys = new Set(flatten(zh))
    const enKeys = new Set(flatten(en))
    const missingInEn = [...zhKeys].filter((k) => !enKeys.has(k))
    const missingInZh = [...enKeys].filter((k) => !zhKeys.has(k))
    expect(missingInEn, 'keys present in zh-CN but missing in en-US').toEqual([])
    expect(missingInZh, 'keys present in en-US but missing in zh-CN').toEqual([])
  })

  it('both dictionaries define every S4 key', () => {
    for (const key of REQUIRED_S4_KEYS) {
      expect(hasKey(zh, key), `missing ${key} in zh-CN`).toBe(true)
      expect(hasKey(en, key), `missing ${key} in en-US`).toBe(true)
    }
  })

  it('both dictionaries define every product permission UI key', () => {
    for (const key of REQUIRED_PERMISSION_KEYS) {
      expect(hasKey(zh, key), `missing ${key} in zh-CN`).toBe(true)
      expect(hasKey(en, key), `missing ${key} in en-US`).toBe(true)
    }
  })

  it('both dictionaries define every coding executor settings key', () => {
    for (const key of REQUIRED_AGENT_EXECUTOR_KEYS) {
      expect(hasKey(zh, key), `missing ${key} in zh-CN`).toBe(true)
      expect(hasKey(en, key), `missing ${key} in en-US`).toBe(true)
    }
  })

  it('both dictionaries define every automatic review switch key', () => {
    for (const key of REQUIRED_AGENT_AUTO_REVIEW_KEYS) {
      expect(hasKey(zh, key), `missing ${key} in zh-CN`).toBe(true)
      expect(hasKey(en, key), `missing ${key} in en-US`).toBe(true)
    }
  })

  it('both dictionaries define every review draft / code-jump key', () => {
    for (const key of REQUIRED_DEFECT_DRAFT_KEYS) {
      expect(hasKey(zh, key), `missing ${key} in zh-CN`).toBe(true)
      expect(hasKey(en, key), `missing ${key} in en-US`).toBe(true)
    }
  })
})
