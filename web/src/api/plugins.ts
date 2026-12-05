// Plugin-center api. Writes are async: the backend returns a queued row (202)
// and completes clone/resolve work in the background. Read endpoints carry
// page/size so large markets and inventories never ship as one payload.
import { api } from './http'

export type PluginJobStatus = 'pending' | 'downloading' | 'ready' | 'failed'

export interface PluginRegistry {
  id: number; name: string; git_url: string; added_by: string;
  status: PluginJobStatus; error?: string; catalog_fetched_at?: string; created_at: string
}

export interface PluginItem {
  id: number; name: string; registry_id: number; source_type: string; version: string;
  rev: string; enabled: boolean; status: PluginJobStatus; error?: string;
  installed_by: string; origin_run_id: number; created_at: string; updated_at: string
}

export interface PluginSummary {
  name: string; version: string; status: PluginJobStatus
}

export interface PluginCatalogItem {
  name: string; version: string; description: string
}

export interface PageParams {
  page: number; size: number; q?: string; silent?: boolean
}

export interface PageResult<T> {
  items: T[]; total: number; page: number; size: number
}

export interface CatalogPage extends PageResult<PluginCatalogItem> {
  state: PluginJobStatus; error?: string; catalog_fetched_at?: string
}

function pageConfig(params: PageParams) {
  const cfg: Record<string, unknown> = {
    params: {
      page: params.page,
      size: params.size,
      ...(params.q ? { q: params.q } : {}),
    },
  }
  if (params.silent) cfg._silent = true
  return cfg
}

export const listRegistries = (silent = false) =>
  silent ? api.get<PluginRegistry[]>('/plugin-registries', { _silent: true })
    : api.get<PluginRegistry[]>('/plugin-registries')
export const listPlugins = (params: PageParams) =>
  api.get<PageResult<PluginItem>>('/plugins', pageConfig(params))
export const listPluginSummaries = (silent = false) =>
  silent ? api.get<PluginSummary[]>('/plugin-summaries', { _silent: true })
    : api.get<PluginSummary[]>('/plugin-summaries')
export const addRegistry = (name: string, git_url: string) =>
  api.post<PluginRegistry>('/plugin-registries', { name, git_url })
export const deleteRegistry = (id: number) => api.delete(`/plugin-registries/${id}`)
// The clone and marketplace.json parse run in the background; callers poll
// GET /plugin-registries/:id/catalog (or the registry list) for state.
export const refreshRegistry = (id: number) =>
  api.post<PluginRegistry>(`/plugin-registries/${id}/refresh`)
export const getCatalog = (id: number, params: PageParams) =>
  api.get<CatalogPage>(`/plugin-registries/${id}/catalog`, pageConfig(params))
// Install is queued: rev resolution runs in the background and the returned
// item starts with status "pending" and enabled=false.
export const installPlugin = (body: {
  name: string; registry_id: number; source_type: string; version?: string; rev: string
}) => api.post<PluginItem>('/plugins', body)
export const togglePlugin = (id: number, enabled: boolean) =>
  api.patch(`/plugins/${id}`, { enabled })
export const uninstallPlugin = (id: number) => api.delete(`/plugins/${id}`)
