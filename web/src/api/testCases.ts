import { api } from './http'

export interface TestCaseRow {
  id: number
  key: string
  title: string
  feature_id: number
  requirement_id: number
  requirement_title: string
  system_requirement_id: number
  system_requirement_title: string
  preconditions: string
  steps: string
  expected: string
  env_runtime: string
  result: string
  created_at: string
}

// The enriched list is scoped by server-side membership. Shared links and edits
// must resolve even when the global project switcher points elsewhere.
export async function getTestCase(key: string | number) {
  const { data } = await api.get<TestCaseRow[]>('/test-cases', { _silent: true, _skipProject: true })
  return data?.find(row => row.key === key || String(row.id) === String(key)) ?? null
}
