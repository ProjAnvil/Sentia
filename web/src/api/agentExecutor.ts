import { api } from './http'

// Coding executor settings: woca engine is the default in-process engine,
// the Claude CLI executor stays selectable as the fallback. The system value
// lives in sys_core_settings (agent.executor); a project may override it.

export interface AgentExecutorView {
  value: string
  default?: string
  options: string[]
  system?: string
  effective?: string
  source?: 'system' | 'project' | string
  can_edit?: boolean
}

export interface AgentExecutorPutResult {
  ok: boolean
  value?: string
  effective?: string
}

export async function getAgentExecutor(): Promise<AgentExecutorView> {
  const { data } = await api.get<AgentExecutorView>('/agent/executor')
  return data
}

export async function putAgentExecutor(value: string): Promise<AgentExecutorPutResult> {
  const { data } = await api.put<AgentExecutorPutResult>('/agent/executor', { value })
  return data
}

export async function getProjectAgentExecutor(projectId: number): Promise<AgentExecutorView> {
  const { data } = await api.get<AgentExecutorView>(`/projects/${projectId}/agent-executor`)
  return data
}

export async function putProjectAgentExecutor(
  projectId: number,
  value: string,
): Promise<AgentExecutorPutResult> {
  const { data } = await api.put<AgentExecutorPutResult>(`/projects/${projectId}/agent-executor`, { value })
  return data
}
