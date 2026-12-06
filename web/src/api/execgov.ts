import { api } from './http'

export interface ExecGovPolicyDTO {
  wall_clock_seconds: number
  idle_timeout_seconds: number
  grace_period_seconds: number
}

export interface ExecGovConfig {
  version: number
  policies: Record<string, ExecGovPolicyDTO>
}

export interface ExecGovPayload {
  config: ExecGovConfig
  defaults: ExecGovConfig
}

export interface ExecGovRun {
  id: number | string
  kind: string
  ref_id: number | string | null
  status: string
  started_at: string
  last_progress_at: string | null
  finished_at: string | null
  termination_reason: string
  deadline: string | null
  policy_json: string
  exit_code: number | null
  error: string | null
  metadata_json: string
}

export interface ExecGovRunList {
  runs: ExecGovRun[]
  total: number
}

export interface ExecGovEvent {
  id: number | string
  run_id: number | string
  seq: number
  type: string
  channel: string
  payload: string
  created_at: string
}

export interface ExecGovEventList {
  events: ExecGovEvent[]
  status: string
  termination_reason: string
}

export interface ExecGovRunParams {
  kind?: string
  limit?: number
}

export async function getExecGovConfig(): Promise<ExecGovPayload> {
  const { data } = await api.get<ExecGovPayload>('/execgov/policies')
  return data
}

export async function putExecGovConfig(config: ExecGovConfig): Promise<void> {
  await api.put('/execgov/policies', config)
}

export async function listExecGovRuns(params: ExecGovRunParams = {}): Promise<ExecGovRunList> {
  const { data } = await api.get<ExecGovRunList>('/execgov/runs', { params })
  return data
}

export async function getExecGovEvents(
  id: number | string,
  after?: number,
  limit?: number,
): Promise<ExecGovEventList> {
  const params: Record<string, number> = {}
  if (after !== undefined) params.after = after
  if (limit !== undefined) params.limit = limit
  const { data } = await api.get<ExecGovEventList>(`/execgov/runs/${id}/events`, { params })
  return data
}
