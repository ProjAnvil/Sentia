import { computed, ref } from 'vue'
import { defineStore } from 'pinia'
import { api } from '../api/http'

// Global project switcher state (materials-to-specs §4.1/§9.5), human-key cutover: the URL
// (?project=) and localStorage now carry the project KEY (P0001…), never the numeric id —
// the store internally keeps the full mapping and exposes the numeric id the http.ts
// interceptor injects (PROJECT_SCOPED_LISTS sends project_id=<id> as before).
export interface ProjectOption {
  id: number
  key: string
  name: string
  group_name?: string
}

// Numeric selection (0 = all projects). A module-level ref rather than private store state: the http.ts request interceptor
// reads it outside component/pinia context (no active pinia to call useProjectStore()); both sides share
// the same module singleton reference; the Pinia store wraps it to expose actions and the options list.
export const currentProjectId = ref(0)

// Key-shaped selection ('' = all projects): the URL/persist shape. Kept in lockstep with
// currentProjectId — setProject/setProjectByKey write both; ensureLoaded re-resolves the key
// → id each time the option list (re)loads.
export const currentProjectKey = ref('')

const STORAGE_KEY = 'sentia_project'
// Last-known id+key mapping so a cold start with ?project=P0001 (or a saved key) can resolve
// the numeric id SYNCHRONOUSLY — list requests would otherwise fire unscoped until the
// /projects fetch lands. The mapping is immutable (both columns never change), so a stale
// cache can only mismatch by deletion, which ensureLoaded handles.
const CACHE_KEY = 'sentia_projects_cache'

const KEY_RE = /^P\d{4,}$/

function normalizeKey(v: unknown): string {
  const s = typeof v === 'string' ? v.trim() : ''
  // Legacy numeric values (pre-cutover localStorage) fail this and are treated as absent.
  return KEY_RE.test(s) ? s : ''
}

interface CachedProject {
  id: number
  key: string
  name: string
}

function readCache(): CachedProject[] {
  try {
    const parsed = JSON.parse(localStorage.getItem(CACHE_KEY) || '[]')
    return Array.isArray(parsed)
      ? parsed.filter((p: any) => p && KEY_RE.test(String(p.key)) && Number.isFinite(Number(p.id)))
      : []
  } catch {
    return []
  }
}

function writeCache(rows: CachedProject[]) {
  try {
    localStorage.setItem(CACHE_KEY, JSON.stringify(rows))
  } catch {
    // quota/private mode: sync resolution just degrades to the async path
  }
}

// Synchronous initialization (before App mounts, so router-view doesn't remount twice on project change): URL ?project=<key>
// takes precedence (deep links/sharing), falling back to localStorage. Reads window.location directly to avoid a router dependency cycle.
;(function init() {
  const params = new URLSearchParams(window.location.search)
  const key = normalizeKey(params.get('project')) || normalizeKey(localStorage.getItem(STORAGE_KEY))
  if (!key) return
  currentProjectKey.value = key
  localStorage.setItem(STORAGE_KEY, key)
  const hit = readCache().find((p) => p.key === key)
  if (hit) currentProjectId.value = hit.id
})()

export const useProject = defineStore('project', () => {
  const projects = ref<ProjectOption[]>([])
  const loaded = ref(false)

  // Re-resolve the key → id against the current option list. A key with no matching project
  // (deleted since the link was saved, or a stale localStorage entry) falls back to "all
  // projects" — never a phantom numeric scope.
  function applyKeyResolution() {
    if (!currentProjectKey.value) {
      currentProjectId.value = 0
      return
    }
    const hit = projects.value.find((p) => p.key === currentProjectKey.value)
    if (hit) {
      currentProjectId.value = hit.id
    } else {
      currentProjectKey.value = ''
      currentProjectId.value = 0
      localStorage.removeItem(STORAGE_KEY)
    }
  }

  // Switcher dropdown data (GET /projects read side is readable by all); on failure, silently degrade to "all projects" only.
  async function ensureLoaded(force = false) {
    if (loaded.value && !force) return
    try {
      const { data } = await api.get('/projects', { _silent: true })
      projects.value = (data || []).map((p: any) => ({ id: Number(p.id), key: String(p.key || ''), name: p.name, group_name: p.group_name }))
      loaded.value = true
      writeCache(projects.value)
      applyKeyResolution()
    } catch {
      projects.value = []
    }
  }

  // Numeric selection (dropdown rows / create-form preselects): resolves the key from the
  // loaded option list. 0 = "all projects" (persisted memory removed).
  function setProject(id: number) {
    if (id > 0) {
      const p = projects.value.find((x) => x.id === id)
      currentProjectId.value = Math.floor(id)
      if (p?.key) {
        currentProjectKey.value = p.key
        localStorage.setItem(STORAGE_KEY, p.key)
      } else {
        // option row not loaded yet: the key resolves on the next ensureLoaded
        currentProjectKey.value = ''
      }
    } else {
      currentProjectId.value = 0
      currentProjectKey.value = ''
      localStorage.removeItem(STORAGE_KEY)
    }
  }

  // Key selection (?project= adoption, nested /projects/:pkey routes): sets both shapes,
  // resolving the numeric id from the loaded list or the localStorage cache; a cold cache
  // leaves id=0 until Layout's ensureLoaded lands (the router-view :key remount then
  // refetches under the correct scope).
  function setProjectByKey(key: string) {
    const k = normalizeKey(key)
    if (!k) return
    currentProjectKey.value = k
    localStorage.setItem(STORAGE_KEY, k)
    const p = projects.value.find((x) => x.key === k)
    if (p) currentProjectId.value = p.id
    else {
      const cached = readCache().find((x) => x.key === k)
      // Never keep the previous project's id when the key cannot be resolved:
      // injected project_id would then disagree with the URL/localStorage key.
      currentProjectId.value = cached ? cached.id : 0
    }
  }

  const current = computed(() => projects.value.find((p) => p.id === currentProjectId.value) || null)

  return {
    projectId: currentProjectId, projectKey: currentProjectKey, projects, loaded, current,
    ensureLoaded, setProject, setProjectByKey,
  }
})
