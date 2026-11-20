// Shared view types for the feature archive ("delivery archive") tab (knowledge-archive spec §3.3/§5.4).
// Kept in one small module so the split components (ArchiveTab/ArchiveRecordCard/
// ArchiveRecordModal) share a single definition instead of duplicating per file
// (same convention as views/apis/types.ts).
export type RecordSourceType = 'final_spec' | 'release_pkg'

// Value domain mirrored from model.KnowledgeRecord.SourceType (filter chips / label lookups);
// docs-unification 2026-11-20: frozen_spec → final_spec (the archived snapshot is a FINALIZED spec)
export const SOURCE_TYPES = ['final_spec', 'release_pkg'] as const

// List projection (GET /features/:id/records): no content; indexed_at null = not yet indexed
// (backend compensation-sweep predicate), rendered as the pending-index warning badge.
export interface FeatureRecord {
  id: number
  source_type: RecordSourceType
  title: string
  created_at: string
  indexed_at: string | null
}

// Detail (GET /features/:id/records/:recordId) carries the full archived text
export interface FeatureRecordDetail extends FeatureRecord {
  content: string
}
