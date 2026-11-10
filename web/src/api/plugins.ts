// 插件中心 api（SPEC-AE T11 地基，T14 补全操作）：snake_case 直传，错误由拦截器统一 toast。
import { api } from './http'

export interface PluginRegistry {
  id: number; name: string; git_url: string; added_by: string; created_at: string
}

export interface PluginItem {
  id: number; name: string; registry_id: number; source_type: string; version: string;
  rev: string; enabled: boolean; installed_by: string; origin_run_id: number;
  created_at: string; updated_at: string
}

// refresh 返回的市场目录项：marketplace.json 的 plugins 条目，无 rev 字段——
// 安装时传 version（视为 tag pin，缺失退 "HEAD"），由后端把空/"HEAD" 解析为
// registry 当前 HEAD 的真实 hash 落库（pin 可复现，响应体回显解析后 rev）。
export interface PluginCatalogItem {
  name: string; version: string; description: string
}

export const listRegistries = () => api.get<PluginRegistry[]>('/plugin-registries')
export const listPlugins = () => api.get<PluginItem[]>('/plugins')
export const addRegistry = (name: string, git_url: string) =>
  api.post<PluginRegistry>('/plugin-registries', { name, git_url })
export const deleteRegistry = (id: number) => api.delete(`/plugin-registries/${id}`)
// 同步 clone 源仓库读 marketplace.json（可能较慢，调用方需 spinner）；克隆/读取失败 502。
export const refreshRegistry = (id: number) =>
  api.post<{ plugins: PluginCatalogItem[] }>(`/plugin-registries/${id}/refresh`)
// 同名幂等：新建 201 / 覆盖更新 200；market/git 须带 registry_id（rev 空/"HEAD"
// 由后端克隆 registry 解析真实 HEAD hash，其余原样落库），local 归零 registry_id。
export const installPlugin = (body: {
  name: string; registry_id: number; source_type: string; version?: string; rev: string
}) => api.post<PluginItem>('/plugins', body)
export const togglePlugin = (id: number, enabled: boolean) =>
  api.patch(`/plugins/${id}`, { enabled })
export const uninstallPlugin = (id: number) => api.delete(`/plugins/${id}`)
