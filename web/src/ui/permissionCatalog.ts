// Product-facing catalog for the role permission page. Raw action codes stay in
// API payloads and authorization checks; this module is the only UI-side mapping
// from those codes to product groups and translation keys.
export interface PermissionEntry {
  action: string
  labelKey: string
  order: number
}

export interface PermissionGroup {
  id: string
  labelKey: string
  order: number
  permissions: PermissionEntry[]
}

export interface CatalogPermission extends PermissionEntry {
  groupId: string
  groupLabelKey: string
}

const catalog: PermissionGroup[] = [
  {
    id: 'audit',
    labelKey: 'org.permissionGroup.audit',
    order: 1,
    permissions: [{ action: 'audit:read', labelKey: 'org.permissionName.auditRead', order: 1 }],
  },
  {
    id: 'knowledge',
    labelKey: 'org.permissionGroup.knowledge',
    order: 2,
    permissions: [
      { action: 'kb:add', labelKey: 'org.permissionName.kbAdd', order: 1 },
      { action: 'kb:write', labelKey: 'org.permissionName.kbWrite', order: 2 },
    ],
  },
  {
    id: 'requirements',
    labelKey: 'org.permissionGroup.requirements',
    order: 3,
    permissions: [
      { action: 'feature:read', labelKey: 'org.permissionName.viewRequirements', order: 1 },
      { action: 'feature:write', labelKey: 'org.permissionName.manageRequirements', order: 2 },
      { action: 'prd:write', labelKey: 'org.permissionName.managePrd', order: 3 },
      { action: 'gate:confirm', labelKey: 'org.permissionName.approveFlow', order: 4 },
      { action: 'template:write', labelKey: 'org.permissionName.manageDocumentTemplates', order: 5 },
    ],
  },
  {
    id: 'testing',
    labelKey: 'org.permissionGroup.testing',
    order: 4,
    permissions: [
      { action: 'testcase:write', labelKey: 'org.permissionName.manageTestCases', order: 1 },
      { action: 'defect:write', labelKey: 'org.permissionName.manageDefects', order: 2 },
    ],
  },
  {
    id: 'ai',
    labelKey: 'org.permissionGroup.ai',
    order: 5,
    permissions: [
      { action: 'chat:use', labelKey: 'org.permissionName.useAiChat', order: 1 },
      { action: 'llm:write', labelKey: 'org.permissionName.manageModelServices', order: 2 },
      { action: 'plugin:write', labelKey: 'org.permissionName.managePlugins', order: 3 },
    ],
  },
  {
    id: 'organization',
    labelKey: 'org.permissionGroup.organization',
    order: 6,
    permissions: [
      { action: 'org:write', labelKey: 'org.permissionName.managePeople', order: 1 },
    ],
  },
  {
    id: 'materials',
    labelKey: 'org.permissionGroup.materials',
    order: 7,
    permissions: [
      { action: 'entity:write', labelKey: 'org.permissionName.manageDesignMaterials', order: 1 },
      { action: 'material:write', labelKey: 'org.permissionName.manageProjectMaterials', order: 2 },
    ],
  },
  {
    id: 'roles',
    labelKey: 'org.permissionGroup.roles',
    order: 8,
    permissions: [
      { action: 'matrix:write', labelKey: 'org.permissionName.manageRoles', order: 1 },
    ],
  },
]

export const permissionGroups: PermissionGroup[] = catalog
  .map((group) => ({
    ...group,
    permissions: [...group.permissions].sort((a, b) => a.order - b.order),
  }))
  .sort((a, b) => a.order - b.order)

const actionMap = new Map<string, CatalogPermission>()
for (const group of permissionGroups) {
  for (const permission of group.permissions) {
    actionMap.set(permission.action, {
      ...permission,
      groupId: group.id,
      groupLabelKey: group.labelKey,
    })
  }
}

export function permissionForAction(action: string): CatalogPermission | undefined {
  return actionMap.get(action)
}
