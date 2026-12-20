// Design lifecycle model, shared by every design page and the unified detail page.
// The backend stores the same three-state enum in app_design_registry and app_design_versions;
// outdated versions carry is_current=false instead of a deprecated status.
export const DESIGN_KINDS = ['api', 'cache', 'enum', 'db'] as const
export type DesignKind = (typeof DESIGN_KINDS)[number]

export const DESIGN_STATUSES = ['draft', 'in_review', 'confirmed'] as const
export type DesignStatus = (typeof DESIGN_STATUSES)[number]

export interface DesignRegistryRow {
  id: number
  design_id: string
  kind: DesignKind
  ref_id: number
  status: DesignStatus
  source: string
  version: number
  is_current: boolean
  created_at: string
  updated_at: string
}

export interface DesignVersionRow {
  id: number
  design_id: string
  kind: DesignKind
  version: number
  ref_id: number
  status: DesignStatus
  source: string
  is_current: boolean
  created_at: string
  updated_at: string
}

/** Map any legacy/raw status literal onto the closed enum. */
export function normalizeDesignStatus(raw?: string | null): DesignStatus {
  switch (raw) {
    case 'draft': return 'draft'
    case 'in_review': return 'in_review'
    default: return 'confirmed'
  }
}

export const STATUS_LABEL_KEY: Record<DesignStatus, string> = {
  draft: 'designDetail.status.draft',
  in_review: 'designDetail.status.in_review',
  confirmed: 'designDetail.status.confirmed',
}

export const STATUS_BADGE_CLASS: Record<DesignStatus, string> = {
  draft: 'badge-warning',
  in_review: 'badge-info',
  confirmed: 'badge-success',
}

export const STATUS_HINT_KEY: Record<DesignStatus, string> = {
  draft: 'designDetail.statusHint.draft',
  in_review: 'designDetail.statusHint.in_review',
  confirmed: 'designDetail.statusHint.confirmed',
}

/** Allowed transitions (mirror of the Go store). Same-status writes are idempotent no-ops. */
export const STATUS_TRANSITIONS: Record<DesignStatus, DesignStatus[]> = {
  draft: ['in_review', 'confirmed'],
  in_review: ['confirmed'],
  confirmed: [],
}

export function canTransitionDesignStatus(from: DesignStatus, to: DesignStatus): boolean {
  return from === to || STATUS_TRANSITIONS[from].includes(to)
}

/** Draft-like statuses keep the legacy confirm/reject row actions on the list pages. */
export function isDraftLike(status: DesignStatus): boolean {
  return status === 'draft' || status === 'in_review'
}

export const KIND_LABEL_KEY: Record<DesignKind, string> = {
  api: 'designDetail.kindLabel.api',
  cache: 'designDetail.kindLabel.cache',
  enum: 'designDetail.kindLabel.enum',
  db: 'designDetail.kindLabel.db',
}

/** List route + content API base for each design kind. */
export const DESIGN_ROUTES: Record<DesignKind, { listPath: string; apiBase: string; titleKey: string }> = {
  api: { listPath: '/apis', apiBase: '/knot/apis', titleKey: 'menu.apis' },
  cache: { listPath: '/design/cache', apiBase: '/design/cache', titleKey: 'menu.redis-keys' },
  enum: { listPath: '/design/enum', apiBase: '/design/enum', titleKey: 'menu.enum-designs' },
  db: { listPath: '/design/db', apiBase: '/design/db', titleKey: 'menu.database-designs' },
}

export function isDesignKind(v: unknown): v is DesignKind {
  return typeof v === 'string' && (DESIGN_KINDS as readonly string[]).includes(v)
}
