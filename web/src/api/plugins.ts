// Plugin-center api (SPEC-AE T11 foundation, T14 completes the operations): snake_case passthrough; errors are toasted uniformly by the interceptor.
import { api } from './http'

export interface PluginRegistry {
  id: number; name: string; git_url: string; added_by: string; created_at: string
}

export interface PluginItem {
  id: number; name: string; registry_id: number; source_type: string; version: string;
  rev: string; enabled: boolean; installed_by: string; origin_run_id: number;
  created_at: string; updated_at: string
}

// Marketplace catalog item returned by refresh: a plugins entry from marketplace.json, no rev field —
// install passes version (treated as a tag pin, defaulting to "HEAD" when missing); the backend resolves empty/"HEAD" to
// the real hash of the registry's current HEAD and stores it (pins are reproducible; the response echoes the resolved rev).
export interface PluginCatalogItem {
  name: string; version: string; description: string
}

export const listRegistries = () => api.get<PluginRegistry[]>('/plugin-registries')
export const listPlugins = () => api.get<PluginItem[]>('/plugins')
export const addRegistry = (name: string, git_url: string) =>
  api.post<PluginRegistry>('/plugin-registries', { name, git_url })
export const deleteRegistry = (id: number) => api.delete(`/plugin-registries/${id}`)
// Synchronously clones the source repo to read marketplace.json (can be slow; callers need a spinner); clone/read failures yield 502.
export const refreshRegistry = (id: number) =>
  api.post<{ plugins: PluginCatalogItem[] }>(`/plugin-registries/${id}/refresh`)
// Idempotent by name: create 201 / overwrite-update 200; market/git must carry registry_id (rev empty/"HEAD"
// is resolved by the backend cloning the registry for the real HEAD hash, the rest stored as-is); local zeroes registry_id.
export const installPlugin = (body: {
  name: string; registry_id: number; source_type: string; version?: string; rev: string
}) => api.post<PluginItem>('/plugins', body)
export const togglePlugin = (id: number, enabled: boolean) =>
  api.patch(`/plugins/${id}`, { enabled })
export const uninstallPlugin = (id: number) => api.delete(`/plugins/${id}`)
