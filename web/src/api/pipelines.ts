// 执行流水线域 api（SPEC-AE T11）：响应体保持后端 snake_case 直传，不做映射。
import { api } from './http'

export interface Pipeline {
  id: number; feature_id: number; repo_id: number; branch_name: string;
  status: string; stage: string; spec_version: number; executor: string; created_by: string;
  error: string; pushed: boolean; test_summary?: { passed: number; failed: number }; created_at: string
}

export const listPipelines = () => api.get('/pipelines')
export const createPipeline = (b: { feature_id: number; spec_version: number; repo_id: number; base_branch: string; executor: string }) => api.post('/pipelines', b)
// silent=true 供详情页 5s 轮询复用：失败不 toast（_silent，见 http.ts），由页面自置「连接中断」状态。
export const getPipeline = (id: number | string, silent = false) =>
  api.get(`/pipelines/${id}`, silent ? { _silent: true } : undefined)
export const pipelineLogs = (id: number | string, after: number, silent = false) =>
  api.get(`/pipelines/${id}/logs`, { params: { after }, ...(silent ? { _silent: true } : {}) })
export const pipelineAction = (id: number | string, action: string) => api.post(`/pipelines/${id}/actions`, { action })
export const reviewPipeline = (id: number | string, approve: boolean, comment: string) => api.post(`/pipelines/${id}/review`, { approve, comment })
export const pipelineDiff = (id: number | string) => api.get(`/pipelines/${id}/diff`)
export const backfillPipeline = (id: number | string) => api.post(`/pipelines/${id}/backfill`)
export const executors = () => api.get('/agent/executors')
