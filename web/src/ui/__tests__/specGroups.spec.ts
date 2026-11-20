// @vitest-environment jsdom
// specGroups imports labels → i18n → DOM globals at load.
import { describe, it, expect } from 'vitest'
import { groupSpecVersions, specGroupLabel, type SpecVerRow } from '../specGroups'

const row = (v: Omit<Partial<SpecVerRow>, 'system_requirement_id'> & Pick<SpecVerRow, 'system_requirement_id'>): SpecVerRow => ({
  version: 1,
  content: '',
  status: 'reviewing',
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
})
