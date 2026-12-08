// Design lifecycle model, shared by every design page and the unified detail page.
// The backend stores the same enum in app_design_registry; "confirmed" is the legacy literal
// still written into the three local design tables and is normalized to human_confirmed here.
export const DESIGN_KINDS = ['api', 'cache', 'enum', 'db'] as const
export type DesignKind = (typeof DESIGN_KINDS)[number]

export const DESIGN_STATUSES = [
  'draft', 'in_review', 'human_confirmed', 'rejected', 'deprecated',
] as const
export type DesignStatus = (typeof DESIGN_STATUSES)[number]

export interface DesignRegistryRow {
  id: number
  design_id: string
  kind: DesignKind
  ref_id: number
  status: DesignStatus
  source: string
  created_at: string
  updated_at: string
}

/** Map any legacy/raw status literal onto the closed enum. */
export function normalizeDesignStatus(raw?: string | null): DesignStatus {
  switch (raw) {
    case 'draft': return 'draft'
    case 'in_review': return 'in_review'
    case 'rejected': return 'rejected'
    case 'deprecated': return 'deprecated'
    case 'confirmed':
    case 'human_confirmed':
    default: return 'human_confirmed'
  }
}

export const STATUS_LABEL_KEY: Record<DesignStatus, string> = {
  draft: 'designDetail.status.draft',
  in_review: 'designDetail.status.in_review',
  human_confirmed: 'designDetail.status.human_confirmed',
  rejected: 'designDetail.status.rejected',
  deprecated: 'designDetail.status.deprecated',
}

export const STATUS_BADGE_CLASS: Record<DesignStatus, string> = {
  draft: 'badge-warning',
  in_review: 'badge-info',
  human_confirmed: 'badge-success',
  rejected: 'badge-error',
  deprecated: 'badge-ghost',
}

export const STATUS_HINT_KEY: Record<DesignStatus, string> = {
  draft: 'designDetail.statusHint.draft',
  in_review: 'designDetail.statusHint.in_review',
  human_confirmed: 'designDetail.statusHint.human_confirmed',
  rejected: 'designDetail.statusHint.rejected',
  deprecated: 'designDetail.statusHint.deprecated',
}

/** Allowed transitions (mirror of the Go store). Same-status writes are idempotent no-ops. */
export const STATUS_TRANSITIONS: Record<DesignStatus, DesignStatus[]> = {
  draft: ['in_review', 'human_confirmed', 'rejected'],
  in_review: ['draft', 'human_confirmed', 'rejected'],
  human_confirmed: ['deprecated', 'draft'],
  rejected: ['draft'],
  deprecated: ['draft'],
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
