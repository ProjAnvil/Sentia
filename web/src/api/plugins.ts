// 插件中心 api（SPEC-AE T11 地基，T14 补全安装/启停等操作）：snake_case 直传。
import { api } from './http'

export interface PluginRegistry {
  id: number; name: string; git_url: string; added_by: string; created_at: string
}

export interface PluginItem {
  id: number; name: string; registry_id: number; source_type: string; version: string;
  rev: string; enabled: boolean; installed_by: string; origin_run_id: number;
  created_at: string; updated_at: string
}

export const listRegistries = () => api.get('/plugin-registries')
export const listPlugins = () => api.get('/plugins')
