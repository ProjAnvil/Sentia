import { computed, ref } from 'vue'
import { defineStore } from 'pinia'
import { api } from '../api/http'

// project 全局切换器状态（物料关联规格 §4.1/§9.5）。
export interface ProjectOption {
  id: number
  name: string
}

// 当前选中项目（0 = 全部项目）。模块级 ref 而非 store 私有状态：http.ts 请求拦截器
// 在组件/pinia 上下文之外读取（无 active pinia 可调 useProjectStore()），两侧共享
// 同一模块单例引用；Pinia store 包装它对外提供 actions 与选项列表。
export const currentProjectId = ref(0)

const STORAGE_KEY = 'sentia_project'

// 同步初始化（先于 App 挂载，避免 router-view 按 project 重挂两次）：URL ?project=
// 优先（深链/分享），回退 localStorage。直接读 window.location，不引入 router 依赖环。
;(function init() {
  const fromUrl = Number(new URLSearchParams(window.location.search).get('project'))
  if (Number.isFinite(fromUrl) && fromUrl > 0) {
    currentProjectId.value = fromUrl
    localStorage.setItem(STORAGE_KEY, String(fromUrl))
    return
  }
  const saved = Number(localStorage.getItem(STORAGE_KEY))
  if (Number.isFinite(saved) && saved > 0) currentProjectId.value = saved
})()

export const useProject = defineStore('project', () => {
  const projects = ref<ProjectOption[]>([])
  const loaded = ref(false)

  // 切换器下拉数据（GET /projects 读侧全员可读）；失败静默降级为仅「全部项目」。
  async function ensureLoaded(force = false) {
    if (loaded.value && !force) return
    try {
      const { data } = await api.get('/projects', { _silent: true })
      projects.value = (data || []).map((p: any) => ({ id: p.id, name: p.name }))
      loaded.value = true
      // 选中的项目已不存在（或 localStorage 残留旧 ID）→ 回到「全部项目」
      if (currentProjectId.value > 0 && !projects.value.some((p) => p.id === currentProjectId.value)) {
        setProject(0)
      }
    } catch {
      projects.value = []
    }
  }

  // 0 = 「全部项目」（移除持久化记忆）；>0 = 选定具体项目（严格过滤，§4.1 表）
  function setProject(id: number) {
    currentProjectId.value = id > 0 ? Math.floor(id) : 0
    if (currentProjectId.value > 0) localStorage.setItem(STORAGE_KEY, String(currentProjectId.value))
    else localStorage.removeItem(STORAGE_KEY)
  }

  const current = computed(() => projects.value.find((p) => p.id === currentProjectId.value) || null)

  return { projectId: currentProjectId, projects, loaded, current, ensureLoaded, setProject }
})
