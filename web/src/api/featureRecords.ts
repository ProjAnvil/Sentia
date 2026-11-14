// Feature archive records api (knowledge-archive spec §3.3, backend Task 4): response bodies
// pass through backend snake_case as-is (same convention as defects.ts). Reads ride feature:read.
// Both endpoints are _silent: the archive tab/modal surface failures via their own inline error
// states + retry (spec §5.3), no toast. Types live in views/features/types.ts.
import { api } from './http'

export const listFeatureRecords = (featureId: number | string) =>
  api.get(`/features/${featureId}/records`, { _silent: true })

export const getFeatureRecord = (featureId: number | string, recordId: number | string) =>
  api.get(`/features/${featureId}/records/${recordId}`, { _silent: true })
