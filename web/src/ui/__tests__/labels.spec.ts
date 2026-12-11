// @vitest-environment jsdom
// labels.ts resolves through the live i18n instance, which reads localStorage and
// touches document.documentElement at module load → needs jsdom.
import { describe, it, expect, beforeEach } from 'vitest'
import { i18n } from '../../i18n'
import {
  featureStateName, featureStateBadgeClass,
  runStatusName, nodeStatusName, nodeStatusBadgeClass,
  pipelineStatusName, pipelineStatusBadgeClass,
  testResultName, testResultBadgeClass,
  defectSeverityName, defectSeverityBadgeClass, DEFECT_SEVERITIES,
  defectStatusName, defectStatusBadgeClass, DEFECT_STATUSES,
  tplKindName, releaseStatusName, releaseStatusBadgeClass,
  requirementLayerName, repoSourceName, scanRowStatusName,
  actionName, rbacDeniedText, groupName, menuLabel, settingLabel,
  recordTypeName, recordTypeBadgeClass, indexedBadge,
} from '../labels'

beforeEach(() => {
  i18n.global.locale.value = 'zh-CN'
})

describe('featureStateName / badge class', () => {
  it('maps all seven states in zh and en', () => {
    expect(featureStateName('draft')).toBe('草稿')
    expect(featureStateName('in_test')).toBe('测试中')
    expect(featureStateName('archived')).toBe('已归档')
    i18n.global.locale.value = 'en-US'
    expect(featureStateName('draft')).toBe('Draft')
    expect(featureStateName('in_test')).toBe('In Test')
    expect(featureStateName('released')).toBe('Released')
  })

  it('unknown state falls back to the raw key in both locales', () => {
    expect(featureStateName('bogus')).toBe('bogus')
    i18n.global.locale.value = 'en-US'
    expect(featureStateName('bogus')).toBe('bogus')
  })

  it('badge class maps known states and falls back to badge-soft', () => {
    expect(featureStateBadgeClass('accepted')).toBe('badge-soft badge-success')
    expect(featureStateBadgeClass('planned')).toBe('badge-soft badge-warning')
    expect(featureStateBadgeClass('nope')).toBe('badge-soft')
  })
})

describe('workflow run / node statuses', () => {
  it('runStatusName switches text with locale', () => {
    expect(runStatusName('waiting_gate')).toBe('等待审批')
    i18n.global.locale.value = 'en-US'
    expect(runStatusName('waiting_gate')).toBe('Awaiting approval')
    expect(runStatusName('bogus')).toBe('bogus')
  })

  it('nodeStatusName covers all six states and falls back', () => {
    for (const s of ['pending', 'running', 'waiting_gate', 'done', 'failed', 'rejected']) {
      expect(nodeStatusName(s)).toBeTruthy()
      expect(nodeStatusName(s)).not.toBe('')
    }
    expect(nodeStatusName('pending')).toBe('待执行')
    expect(nodeStatusName('zzz')).toBe('zzz')
    expect(nodeStatusBadgeClass('failed')).toBe('badge-soft badge-error')
    expect(nodeStatusBadgeClass('zzz')).toBe('badge-soft')
  })
})

describe('pipelineStatusName / badge class', () => {
  it('collapses running-phase statuses and switches with locale', () => {
    expect(pipelineStatusName('coding')).toBe('运行中')
    expect(pipelineStatusName('waiting_review')).toBe('等审核')
    i18n.global.locale.value = 'en-US'
    expect(pipelineStatusName('coding')).toBe('Running')
    expect(pipelineStatusName('waiting_review')).toBe('In Review')
    expect(pipelineStatusName('bogus')).toBe('bogus')
  })

  it('badge class maps the full domain and falls back', () => {
    expect(pipelineStatusBadgeClass('queued')).toBe('badge-soft')
    expect(pipelineStatusBadgeClass('rejected')).toBe('badge-soft badge-error')
    expect(pipelineStatusBadgeClass('bogus')).toBe('badge-soft')
  })
})

describe('testResultName / badge class', () => {
  it('maps pass/fail and the not-run empties (incl. null/undefined)', () => {
    expect(testResultName('pass')).toBe('通过')
    expect(testResultName('fail')).toBe('失败')
    expect(testResultName('')).toBe('未执行')
    expect(testResultName(null)).toBe('未执行')
    expect(testResultName(undefined)).toBe('未执行')
    i18n.global.locale.value = 'en-US'
    expect(testResultName('pass')).toBe('Pass')
    expect(testResultName(null)).toBe('Not run')
  })

  it('badge class: pass=success, fail=error, empty=soft', () => {
    expect(testResultBadgeClass('pass')).toBe('badge-soft badge-success')
    expect(testResultBadgeClass('fail')).toBe('badge-soft badge-error')
    expect(testResultBadgeClass('')).toBe('badge-soft')
    expect(testResultBadgeClass(null)).toBe('badge-soft')
  })
})

describe('defect severities / statuses', () => {
  it('severity names switch with locale; unknown falls back', () => {
    expect(defectSeverityName('blocker')).toBe('阻塞')
    expect(defectSeverityName('major')).toBe('严重')
    expect(defectSeverityName('minor')).toBe('一般')
    i18n.global.locale.value = 'en-US'
    expect(defectSeverityName('blocker')).toBe('Blocker')
    expect(defectSeverityName('bogus')).toBe('bogus')
    expect(defectSeverityBadgeClass('blocker')).toBe('badge-soft badge-error')
    expect(defectSeverityBadgeClass('bogus')).toBe('badge-soft')
  })

  it('status names switch with locale; unknown falls back', () => {
    expect(defectStatusName('wont_fix')).toBe('不予修复')
    i18n.global.locale.value = 'en-US'
    expect(defectStatusName('wont_fix')).toBe("Won't Fix")
    expect(defectStatusName('in_progress')).toBe('In Progress')
    expect(defectStatusName('bogus')).toBe('bogus')
    expect(defectStatusBadgeClass('verified')).toBe('badge-soft badge-success')
    expect(defectStatusBadgeClass('bogus')).toBe('badge-soft')
  })

  it('exports the value domains mirrored from the model layer', () => {
    expect([...DEFECT_STATUSES]).toEqual(['open', 'in_progress', 'fixed', 'verified', 'wont_fix', 'rejected'])
    expect([...DEFECT_SEVERITIES]).toEqual(['blocker', 'major', 'minor'])
  })
})

describe('template kinds / release statuses / tiers', () => {
  it('tplKindName switches with locale', () => {
    expect(tplKindName('spec')).toBe('spec 模板')
    i18n.global.locale.value = 'en-US'
    expect(tplKindName('spec')).toBe('Spec template')
    expect(tplKindName('testcase')).toBe('Test case template')
    expect(tplKindName('bogus')).toBe('bogus')
  })

  it('releaseStatusName + badge class', () => {
    expect(releaseStatusName('draft')).toBe('草稿')
    expect(releaseStatusBadgeClass('archived')).toBe('badge-soft badge-success')
    i18n.global.locale.value = 'en-US'
    expect(releaseStatusName('draft')).toBe('Draft')
    expect(releaseStatusBadgeClass('bogus')).toBe('badge-soft')
  })

  it('requirementLayerName and repoSourceName switch with locale', () => {
    expect(requirementLayerName('business')).toBe('业务需求')
    expect(requirementLayerName('system')).toBe('系统需求')
    expect(repoSourceName('declared')).toBe('PRD 声明')
    i18n.global.locale.value = 'en-US'
    expect(requirementLayerName('business')).toBe('Business requirement')
    expect(repoSourceName('derived')).toBe('From requirement')
    expect(requirementLayerName('bogus')).toBe('bogus')
  })

  it('scanRowStatusName covers all six preview-row statuses in both locales', () => {
    const keys = ['registered', 'fresh', 'duplicate', 'root', 'noRemote', 'noGit'] as const
    const zh = { registered: '已注册', fresh: '新发现', duplicate: '本次重复', root: '根目录', noRemote: '无远程', noGit: '非 git' }
    for (const k of keys) expect(scanRowStatusName(k)).toBe(zh[k])
    i18n.global.locale.value = 'en-US'
    for (const k of keys) expect(scanRowStatusName(k)).not.toBe(zh[k])
    expect(scanRowStatusName('fresh')).toBe('New')
  })
})

describe('RBAC action names / denied copy', () => {
  it('actionName resolves through i18n action.* and falls back to the key', () => {
    expect(actionName('feature:read')).toBe('查看业务需求')
    expect(actionName('defect:write')).toBe('管理缺陷')
    i18n.global.locale.value = 'en-US'
    expect(actionName('feature:read')).toBe('View features')
    expect(actionName('not:an-action')).toBe('not:an-action')
  })

  it('rbacDeniedText joins action names and switches with locale', () => {
    expect(rbacDeniedText(['feature:read', 'defect:write'])).toBe(
      '需要「查看业务需求 / 管理缺陷」权限，可联系管理员',
    )
    i18n.global.locale.value = 'en-US'
    expect(rbacDeniedText(['feature:read', 'defect:write'])).toBe(
      'Requires "View features / Manage defects" permission. Contact an administrator.',
    )
  })
})

describe('archive record types / indexed badges', () => {
  it('recordTypeName maps both source types and falls back for unknown keys', () => {
    expect(recordTypeName('final_spec')).toBe('spec 定稿')
    expect(recordTypeName('release_pkg')).toBe('发布包')
    expect(recordTypeName('bogus')).toBe('bogus')
    i18n.global.locale.value = 'en-US'
    expect(recordTypeName('final_spec')).toBe('Spec Final')
    expect(recordTypeName('release_pkg')).toBe('Release Package')
    expect(recordTypeName('bogus')).toBe('bogus')
  })

  it('recordTypeBadgeClass: spec=info, release=success, unknown falls back to badge-soft', () => {
    expect(recordTypeBadgeClass('final_spec')).toBe('badge-soft badge-info')
    expect(recordTypeBadgeClass('release_pkg')).toBe('badge-soft badge-success')
    expect(recordTypeBadgeClass('bogus')).toBe('badge-soft')
  })

  it('indexedBadge: null/undefined is a warning (pending index), timestamp is ghost (indexed), in both locales', () => {
    expect(indexedBadge(null)).toEqual({ cls: 'badge-warning badge-xs', name: '待索引' })
    expect(indexedBadge(undefined)).toEqual({ cls: 'badge-warning badge-xs', name: '待索引' })
    expect(indexedBadge('')).toEqual({ cls: 'badge-warning badge-xs', name: '待索引' })
    expect(indexedBadge('2026-11-12T14:30:00Z')).toEqual({ cls: 'badge-ghost badge-xs', name: '已入索引' })
    i18n.global.locale.value = 'en-US'
    expect(indexedBadge(null)).toEqual({ cls: 'badge-warning badge-xs', name: 'Pending index' })
    expect(indexedBadge('2026-11-12T14:30:00Z')).toEqual({ cls: 'badge-ghost badge-xs', name: 'Indexed' })
  })
})

describe('group / menu / setting display lookups (tKey-based)', () => {
  it('groupName maps DB group keys to display names per locale', () => {
    expect(groupName('product')).toBe('产品')
    i18n.global.locale.value = 'en-US'
    expect(groupName('product')).toBe('Product')
    expect(groupName('unknown_group')).toBe('unknown_group')
  })

  it('menuLabel resolves known keys and falls back for unknown ones', () => {
    expect(menuLabel('dashboard', 'fb')).toBe('仪表盘')
    expect(menuLabel('no_such_key', 'Fallback')).toBe('Fallback')
    expect(menuLabel('no_such_key', '')).toBe('no_such_key') // empty fallback → key itself
  })

  it('settingLabel resolves dotted setting keys (llm.base) via nested dictionary entries', () => {
    // T9 fix: the setting section stores dotted DB keys as nested objects (llm: { base }),
    // so tKey('setting','llm.base') now resolves — the dictionary wins over the caller fallback.
    expect(settingLabel('llm.base', 'FB')).toBe('LLM 端点地址')
    expect(settingLabel('agent.max_budget_usd', 'FB')).toBe('单次执行预算 USD')
    i18n.global.locale.value = 'en-US'
    expect(settingLabel('llm.base', 'FB')).toBe('LLM Base URL')
    i18n.global.locale.value = 'zh-CN'
    expect(settingLabel('no_such_key', 'Fallback')).toBe('Fallback')
    expect(settingLabel('no_such_key', '')).toBe('no_such_key')
  })
})
