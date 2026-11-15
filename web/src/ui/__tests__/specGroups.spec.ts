// @vitest-environment jsdom
// specGroups imports specLegacyGroupLabel from labels → i18n → DOM globals at load.
import { describe, it, expect } from 'vitest'
import { groupSpecVersions, specGroupLabel, type SpecVerRow } from '../specGroups'
import { specLegacyGroupLabel } from '../labels'
import { i18n } from '../../i18n'

const row = (v: Partial<SpecVerRow>): SpecVerRow => ({
  version: 1,
  content: '',
  frozen: false,
  ...v,
})

describe('groupSpecVersions', () => {
  it('returns [] for null/undefined/empty input', () => {
    expect(groupSpecVersions(null)).toEqual([])
    expect(groupSpecVersions(undefined)).toEqual([])
    expect(groupSpecVersions([])).toEqual([])
  })

  it('groups by system_requirement_id preserving backend first-seen order', () => {
    const rows = [
      row({ system_requirement_id: 12, version: 3, repo_id: 1, repo_name: 'svc-a', title: 'SR A' }),
      row({ system_requirement_id: 5, version: 2, repo_id: 2, repo_name: 'svc-b', title: 'SR B' }),
      row({ system_requirement_id: 12, version: 2, repo_id: 1, repo_name: 'svc-a', title: 'SR A' }),
    ]
    const groups = groupSpecVersions(rows)
    expect(groups.map((g) => g.srId)).toEqual([12, 5])
    expect(groups[0].versions.map((v) => v.version)).toEqual([3, 2]) // order within group kept
    expect(groups[0]).toMatchObject({ repoId: 1, repoName: 'svc-a', title: 'SR A' })
  })

  it('null/undefined/0 sr ids all land in the legacy group (srId 0)', () => {
    const groups = groupSpecVersions([
      row({ system_requirement_id: null }),
      row({ system_requirement_id: undefined }),
      row({ system_requirement_id: 0 }),
    ])
    expect(groups).toHaveLength(1)
    expect(groups[0].srId).toBe(0)
    expect(groups[0].versions).toHaveLength(3)
  })

  it('defaults missing repo metadata (repoId 0, empty strings)', () => {
    const groups = groupSpecVersions([row({ system_requirement_id: 3 })])
    expect(groups[0].repoId).toBe(0)
    expect(groups[0].repoName).toBe('')
    expect(groups[0].title).toBe('')
  })
})

describe('specGroupLabel', () => {
  it('sr groups render "repo · title"', () => {
    expect(
      specGroupLabel({ srId: 7, repoId: 1, repoName: 'svc-a', title: '登录需求', versions: [] }),
    ).toBe('svc-a · 登录需求')
  })

  it('falls back to repo#id / SR{id} when repo name or title is missing', () => {
    expect(specGroupLabel({ srId: 7, repoId: 3, repoName: '', title: 'T', versions: [] })).toBe(
      'repo#3 · T',
    )
    expect(specGroupLabel({ srId: 7, repoId: 3, repoName: 'svc', title: '', versions: [] })).toBe(
      'svc · SR7',
    )
  })

  it('the legacy group (srId 0) uses the unified constant label', () => {
    expect(
      specGroupLabel({ srId: 0, repoId: 0, repoName: '', title: '', versions: [] }),
    ).toBe(specLegacyGroupLabel())
    expect(specLegacyGroupLabel()).toBe('未分片（legacy）')
  })

  it('specLegacyGroupLabel follows the active locale (batch3 task C: was a Chinese-only constant)', () => {
    expect(specLegacyGroupLabel()).toBe('未分片（legacy）')
    i18n.global.locale.value = 'en-US'
    try {
      expect(specLegacyGroupLabel()).toBe('Unsharded (legacy)')
      expect(specGroupLabel({ srId: 0, repoId: 0, repoName: '', title: '', versions: [] })).toBe('Unsharded (legacy)')
    } finally {
      i18n.global.locale.value = 'zh-CN'
    }
  })
})
