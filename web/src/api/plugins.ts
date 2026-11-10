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
// 安装时以 version 充当 rev pin（version 缺失退 "HEAD"，见 handleInstallPlugin 必填校验）。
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
// 同名幂等：新建 201 / 覆盖更新 200；market/git 须带 registry_id 与非空 rev，local 归零 registry_id。
export const installPlugin = (body: {
  name: string; registry_id: number; source_type: string; version?: string; rev: string
}) => api.post<PluginItem>('/plugins', body)
export const togglePlugin = (id: number, enabled: boolean) =>
  api.patch(`/plugins/${id}`, { enabled })
export const uninstallPlugin = (id: number) => api.delete(`/plugins/${id}`)
