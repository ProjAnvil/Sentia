// presets.ts: built-in role presets (UI spec §0.1, ruling 2026-11-14) — a thin
// frontend constant over the existing builtin groups. NOT a "template": that
// word belongs to the SDD template system (/settings/templates, tpl.*).
// Display names come from i18n preset.role.<key>; architect rides along with
// the development card and has no card of its own.
export interface RolePreset {
  key: 'product' | 'project_admin' | 'development' | 'testing' | 'operations'
  groups: string[]
}

export const PRESETS: RolePreset[] = [
  { key: 'product', groups: ['product'] },
  { key: 'project_admin', groups: ['project_admin'] },
  { key: 'development', groups: ['development', 'architect'] },
  { key: 'testing', groups: ['testing'] },
  { key: 'operations', groups: ['operations'] },
]

// One provisioned member row: everything the hand-off summary needs.
// Shared by PresetProvision (Step2/modal) and the Onboard summary (Step3).
export interface ProvisionedUser {
  id: number
  email: string
  name: string
  groups: string[]
  password: string
}
