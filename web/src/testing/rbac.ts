// rbac.ts — shared mock harness for frontend RBAC permission specs.
//
// Component specs assert per-group write affordances (aria-disabled DeniedButtons,
// zero mutating api calls) against the SAME semantics the server enforces, so the
// tables here mirror the backend seed instead of inventing fixtures. Every write
// path below must stay byte-compatible with the Go seed rows:
//
// mirror of internal/store/store.go seed — keep in sync

/** One sys_rbac_matrix row as GET /matrix (and the auth store's matrix state) shapes it. */
export interface SeedMatrixEntry {
  role: string
  action: string
  allowed: boolean
}

export const SEED_MATRIX: SeedMatrixEntry[] = [
  // core feature flow
  { role: 'product', action: 'feature:read', allowed: true },
  { role: 'product', action: 'feature:write', allowed: true },
  { role: 'product', action: 'gate:confirm', allowed: true },
  { role: 'development', action: 'feature:read', allowed: true },
  { role: 'development', action: 'feature:write', allowed: true },
  { role: 'development', action: 'gate:confirm', allowed: true },
  { role: 'development', action: 'entity:write', allowed: true },
  { role: 'testing', action: 'feature:read', allowed: true },
  { role: 'testing', action: 'feature:write', allowed: true },
  { role: 'testing', action: 'gate:confirm', allowed: true },
  { role: 'operations', action: 'feature:read', allowed: true },
  { role: 'operations', action: 'feature:write', allowed: false },
  { role: 'operations', action: 'gate:confirm', allowed: true },
  { role: 'architect', action: 'feature:read', allowed: true },
  { role: 'architect', action: 'feature:write', allowed: false },
  { role: 'architect', action: 'gate:confirm', allowed: true },
  { role: 'admin', action: 'feature:read', allowed: true },
  { role: 'admin', action: 'feature:write', allowed: true },
  { role: 'admin', action: 'entity:write', allowed: true },
  { role: 'admin', action: 'gate:confirm', allowed: true },
  { role: 'admin', action: 'org:write', allowed: true },
  { role: 'admin', action: 'matrix:write', allowed: true },
  { role: 'product', action: 'entity:write', allowed: false },
  { role: 'testing', action: 'entity:write', allowed: false },
  // test cases
  { role: 'testing', action: 'testcase:write', allowed: true },
  { role: 'development', action: 'testcase:write', allowed: true },
  { role: 'admin', action: 'testcase:write', allowed: true },
  // chat
  { role: 'product', action: 'chat:use', allowed: true },
  { role: 'development', action: 'chat:use', allowed: true },
  { role: 'testing', action: 'chat:use', allowed: true },
  { role: 'operations', action: 'chat:use', allowed: true },
  { role: 'architect', action: 'chat:use', allowed: true },
  { role: 'admin', action: 'chat:use', allowed: true },
  // PRD/spec chain (RBAC v2)
  { role: 'product', action: 'prd:write', allowed: true },
  { role: 'development', action: 'prd:write', allowed: false },
  { role: 'testing', action: 'prd:write', allowed: false },
  { role: 'operations', action: 'prd:write', allowed: false },
  { role: 'architect', action: 'prd:write', allowed: false },
  { role: 'admin', action: 'prd:write', allowed: true },
  // system pages
  { role: 'admin', action: 'llm:write', allowed: true },
  { role: 'product', action: 'llm:write', allowed: false },
  { role: 'development', action: 'llm:write', allowed: false },
  { role: 'testing', action: 'llm:write', allowed: false },
  { role: 'operations', action: 'llm:write', allowed: false },
  { role: 'architect', action: 'llm:write', allowed: false },
  { role: 'admin', action: 'plugin:write', allowed: true },
  { role: 'product', action: 'plugin:write', allowed: false },
  { role: 'development', action: 'plugin:write', allowed: false },
  { role: 'testing', action: 'plugin:write', allowed: false },
  { role: 'operations', action: 'plugin:write', allowed: false },
  { role: 'architect', action: 'plugin:write', allowed: false },
  { role: 'admin', action: 'audit:read', allowed: true },
  { role: 'architect', action: 'audit:read', allowed: true },
  { role: 'product', action: 'audit:read', allowed: false },
  { role: 'development', action: 'audit:read', allowed: false },
  { role: 'testing', action: 'audit:read', allowed: false },
  { role: 'operations', action: 'audit:read', allowed: false },
  // materials domain (sidebar IA D4)
  { role: 'admin', action: 'material:write', allowed: true },
  { role: 'project_admin', action: 'material:write', allowed: true },
  { role: 'product', action: 'material:write', allowed: false },
  { role: 'development', action: 'material:write', allowed: false },
  { role: 'testing', action: 'material:write', allowed: false },
  { role: 'operations', action: 'material:write', allowed: false },
  { role: 'architect', action: 'material:write', allowed: false },
  // defect domain (sidebar IA §11): absent rows stay denied by default
  { role: 'testing', action: 'defect:write', allowed: true },
  { role: 'development', action: 'defect:write', allowed: true },
  { role: 'admin', action: 'defect:write', allowed: true },
  // KB management: globally admin-only
  { role: 'admin', action: 'kb:write', allowed: true },
  { role: 'project_admin', action: 'kb:write', allowed: false },
  { role: 'product', action: 'kb:write', allowed: false },
  { role: 'development', action: 'kb:write', allowed: false },
  { role: 'testing', action: 'kb:write', allowed: false },
  { role: 'operations', action: 'kb:write', allowed: false },
  { role: 'architect', action: 'kb:write', allowed: false },
  // document templates: globally admin-only (project overlay reaches owners/leads server-side)
  { role: 'admin', action: 'template:write', allowed: true },
  { role: 'project_admin', action: 'template:write', allowed: false },
  { role: 'product', action: 'template:write', allowed: false },
  { role: 'development', action: 'template:write', allowed: false },
  { role: 'testing', action: 'template:write', allowed: false },
  { role: 'operations', action: 'template:write', allowed: false },
  { role: 'architect', action: 'template:write', allowed: false },
]

/** Actions the seed grants a global group (the granted_actions /auth/me would derive from it). */
export function grantedFor(role: string): string[] {
  return SEED_MATRIX.filter((m) => m.role === role && m.allowed).map((m) => m.action)
}

/** Structural slice of the auth store asUser touches (keeps the harness import-free). */
export interface RbacAuthStoreLike {
  user: any
  groups: string[]
  matrix: SeedMatrixEntry[]
  grantedActions: string[] | null
}

export interface MockUserOptions {
  /** global group the user belongs to (seed role key, e.g. 'product' | 'testing' | …) */
  role?: string
  /** is_admin flag: can() passes admins through regardless of groups/matrix */
  isAdmin?: boolean
  /** numeric user id — the own-content (author-or-admin) checks key on it */
  id?: number
  /** display name (names are NOT unique; never an authorization key) */
  name?: string
}

/**
 * Land a mock user into the auth store exactly the way fetchMe would for a member
 * of `role` (or an admin): identity, groups, the plain global matrix (GET /matrix)
 * and the derived grantedActions (GET /auth/me). Set `store.grantedActions = null`
 * afterwards to force can()'s groups×matrix fallback branch (the pre-/me-load
 * state where /matrix has landed but granted_actions has not).
 */
export function asUser(auth: RbacAuthStoreLike, opts: MockUserOptions = {}): void {
  const role = opts.role ?? ''
  auth.user = {
    id: opts.id ?? (opts.isAdmin ? 1 : 100),
    name: opts.name ?? (role ? `${role}-user` : 'admin'),
    is_admin: !!opts.isAdmin,
    active_group: role,
  }
  auth.groups = role ? [role] : []
  auth.matrix = SEED_MATRIX.map((m) => ({ ...m }))
  auth.grantedActions = grantedFor(role)
}
