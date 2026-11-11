import { computed, ref } from 'vue'
import { defineStore } from 'pinia'
import { api } from '../api/http'

// Global project switcher state (materials-to-specs §4.1/§9.5).
export interface ProjectOption {
  id: number
  name: string
}

// Currently selected project (0 = all projects). A module-level ref rather than private store state: the http.ts request interceptor
// reads it outside component/pinia context (no active pinia to call useProjectStore()); both sides share
// the same module singleton reference; the Pinia store wraps it to expose actions and the options list.
export const currentProjectId = ref(0)

const STORAGE_KEY = 'sentia_project'

// Synchronous initialization (before App mounts, so router-view doesn't remount twice on project change): URL ?project=
// takes precedence (deep links/sharing), falling back to localStorage. Reads window.location directly to avoid a router dependency cycle.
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

  // Switcher dropdown data (GET /projects read side is readable by all); on failure, silently degrade to "all projects" only.
  async function ensureLoaded(force = false) {
    if (loaded.value && !force) return
    try {
      const { data } = await api.get('/projects', { _silent: true })
      projects.value = (data || []).map((p: any) => ({ id: p.id, name: p.name }))
      loaded.value = true
      // Selected project no longer exists (or localStorage holds a stale ID) → fall back to "all projects"
      if (currentProjectId.value > 0 && !projects.value.some((p) => p.id === currentProjectId.value)) {
        setProject(0)
      }
    } catch {
      projects.value = []
    }
  }

  // 0 = "all projects" (persistent memory removed); >0 = a specific project selected (strict filtering, §4.1 table)
  function setProject(id: number) {
    currentProjectId.value = id > 0 ? Math.floor(id) : 0
    if (currentProjectId.value > 0) localStorage.setItem(STORAGE_KEY, String(currentProjectId.value))
    else localStorage.removeItem(STORAGE_KEY)
  }

  const current = computed(() => projects.value.find((p) => p.id === currentProjectId.value) || null)

  return { projectId: currentProjectId, projects, loaded, current, ensureLoaded, setProject }
})
