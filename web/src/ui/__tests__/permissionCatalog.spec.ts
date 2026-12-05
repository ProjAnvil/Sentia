import { describe, expect, it } from 'vitest'
import { permissionForAction, permissionGroups } from '../permissionCatalog'

const EXPECTED_GROUPS = [
  'audit',
  'knowledge',
  'requirements',
  'testing',
  'ai',
  'organization',
  'materials',
  'roles',
] as const

const EXPECTED_ACTIONS: Record<string, string> = {
  'audit:read': 'audit',
  'kb:add': 'knowledge',
  'kb:write': 'knowledge',
  'feature:read': 'requirements',
  'feature:write': 'requirements',
  'prd:write': 'requirements',
  'gate:confirm': 'requirements',
  'template:write': 'requirements',
  'testcase:write': 'testing',
  'defect:write': 'testing',
  'chat:use': 'ai',
  'llm:write': 'ai',
  'plugin:write': 'ai',
  'org:write': 'organization',
  'entity:write': 'materials',
  'material:write': 'materials',
  'matrix:write': 'roles',
}

describe('permissionCatalog', () => {
  it('exposes every product-function group in display order', () => {
    expect(permissionGroups.map((group) => group.id)).toEqual([...EXPECTED_GROUPS])
    expect(permissionGroups.every((group) => group.labelKey.startsWith('org.permissionGroup.'))).toBe(true)
  })

  it('maps every raw action to a product-facing permission in the right group', () => {
    for (const [action, groupId] of Object.entries(EXPECTED_ACTIONS)) {
      const permission = permissionForAction(action)
      expect(permission, `missing catalog entry for ${action}`).toBeDefined()
      expect(permission!.groupId).toBe(groupId)
      expect(permission!.labelKey).toMatch(/^org\.permissionName\./)
    }
  })

  it('keeps permission order stable inside each group', () => {
    expect(permissionGroups.find((group) => group.id === 'requirements')?.permissions.map((p) => p.action)).toEqual([
      'feature:read',
      'feature:write',
      'prd:write',
      'gate:confirm',
      'template:write',
    ])
    expect(permissionGroups.find((group) => group.id === 'ai')?.permissions.map((p) => p.action)).toEqual([
      'chat:use',
      'llm:write',
      'plugin:write',
    ])
  })

  it('does not expose raw action codes as translation keys', () => {
    for (const group of permissionGroups) {
      for (const permission of group.permissions) {
        expect(permission.labelKey).not.toContain(':')
        expect(permission.labelKey).not.toContain(permission.action)
      }
    }
  })

  it('maps template:write to the document template permission', () => {
    expect(permissionForAction('template:write')).toMatchObject({
      groupId: 'requirements',
      labelKey: 'org.permissionName.manageDocumentTemplates',
    })
  })

  it('returns no catalog entry for unknown actions', () => {
    expect(permissionForAction('secret:internal')).toBeUndefined()
  })
})
