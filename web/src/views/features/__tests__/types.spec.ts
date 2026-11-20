// Value-domain guard for the feature archive views (knowledge-archive spec §3.3):
// SOURCE_TYPES mirrors model.KnowledgeRecord.SourceType — filter chips and label
// lookups derive from it, so accidental edits must fail here (same convention as
// DEFECT_STATUSES/DEFECT_SEVERITIES in labels.spec.ts). Docs-unification 2026-11-20:
// frozen_spec → final_spec (the archived snapshot is a FINALIZED spec).
import { describe, expect, it } from 'vitest'
import { SOURCE_TYPES } from '../types'

describe('feature archive types', () => {
  it('SOURCE_TYPES mirrors the backend knowledge_records.source_type domain', () => {
    expect([...SOURCE_TYPES]).toEqual(['final_spec', 'release_pkg'])
  })
})
