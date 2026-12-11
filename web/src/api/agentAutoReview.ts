import { api } from './http'

// Org-wide automatic code defect review switch. The value lives in
// sys_core_settings (agent.auto_review); there is no project override.
export interface AgentAutoReviewView {
  enabled: boolean
  default?: boolean
  can_edit?: boolean
}

export interface AgentAutoReviewPutResult {
  ok: boolean
  enabled?: boolean
}

export async function getAgentAutoReview(): Promise<AgentAutoReviewView> {
  const { data } = await api.get<AgentAutoReviewView>('/agent/auto-review')
  return data
}

export async function putAgentAutoReview(enabled: boolean): Promise<AgentAutoReviewPutResult> {
  const { data } = await api.put<AgentAutoReviewPutResult>('/agent/auto-review', { enabled })
  return data
}
