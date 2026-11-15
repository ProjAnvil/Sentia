import axios from 'axios'
import { toast } from '../ui/feedback'
import { currentProjectId } from '../stores/project'
import { i18n } from '../i18n'

// _silent: marker for high-frequency polling requests — failures skip the unified toast (avoiding spam); the caller
// presents its own "connection lost" style status bar; the 401 login redirect is unaffected.
// _skipProject: skip project_id injection (e.g. attach/declaration modals need the full list, §4.1 exception hatch).
declare module 'axios' {
  export interface AxiosRequestConfig {
    _silent?: boolean
    _skipProject?: boolean
  }
}

export const api = axios.create({ baseURL: '/api' })

// Global project switcher (materials-to-specs §4.1/§9.5): when a specific project is selected, uniformly inject the
// project_id query into the list endpoints (0/omitted = all); pages don't hand-write it per call. Exact list-path matches only —
// detail/sub-resource endpoints (/features/:id, /features/:id/requirements etc.) are unaffected;
// an explicitly supplied project_id from the caller is not overridden.
const PROJECT_SCOPED_LISTS = new Set(['/features', '/sprints', '/repos', '/releases', '/test-cases', '/defects', '/pipelines', '/system-requirements', '/kb'])

api.interceptors.request.use((config) => {
  const token = localStorage.getItem('sentia_token')
  if (token) config.headers.Authorization = `Bearer ${token}`
  if (
    !config._skipProject &&
    (config.method || 'get').toLowerCase() === 'get' &&
    currentProjectId.value > 0 &&
    PROJECT_SCOPED_LISTS.has((config.url || '').split('?')[0]) &&
    config.params?.project_id === undefined
  ) {
    config.params = { ...(config.params || {}), project_id: currentProjectId.value }
  }
  return config
})

api.interceptors.response.use(
  (resp) => resp,
  async (err) => {
    // Error-code passthrough (error-code spec §5.1): the code from the backend {"error","code"} is attached to the err
    // object, reused by errText translation and ErrorState's data-code rendering.
    const code: string | undefined = err.response?.data?.code
    if (code) (err as any).code = code
    if (err.response?.status === 401) {
      localStorage.removeItem('sentia_token')
      // Dynamic import breaks the module-scope cycle router → stores/auth → api/http → router
      // (the router.ts comment claiming cycle-freedom was only half true; fetchMe in stores/auth
      // uses the same pattern). Only the 401 redirect needs the router instance.
      const { default: router } = await import('../router')
      if (router.currentRoute.value.path !== '/login') router.push('/login')
    } else if (!err.config?._silent) {
      toast(errText(err, code), 'error', code)
    }
    return Promise.reject(err)
  }
)

// errText fallback chain (error-code spec §5.1): err.<CODE> entry → backend English original →
// axios message → generic failure copy common.requestFailed (the former generic-failure hardcode migrated into
// the i18n dual dictionaries). vue-i18n returns the key itself for missing entries, which is how absence is detected to fall to the next level.
export function errText(e: any, code?: string): string {
  const c = code || e?.code || e?.response?.data?.code
  if (c) {
    const t = i18n.global.t(`err.${c}`)
    if (t !== `err.${c}`) return t
  }
  return e?.response?.data?.error || e?.message || i18n.global.t('common.requestFailed')
}

// errMsg is kept as an alias of errText (error-code spec §5.1): existing calls need zero changes
// and automatically gain error-code i18n.
export const errMsg = errText
