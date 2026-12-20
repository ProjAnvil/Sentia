import axios from 'axios'
import type { AxiosResponse } from 'axios'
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
const PROJECT_SCOPED_LISTS = new Set(['/features', '/sprints', '/repos', '/releases', '/test-cases', '/defects', '/pipelines', '/system-requirements', '/tasks', '/kb', '/kanban',
  '/runs', '/gates/pending', '/supervision/pending', '/stats/dashboard', '/defect-drafts', '/agent-dispatches', '/chat/notifications'])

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

// unwrapEnvelope (uniform response envelope T2): every /api 2xx JSON body now arrives wrapped as
// {"code":"OK","message":"ok","data":<original body>,"request_id"} (server envelope.go post-Next middleware;
// the five ADR 0006 §1 success shapes ride inside data verbatim). Unwrap ONCE here so pages keep consuming
// the original shapes with zero churn — resp.data is swapped to the envelope's data field and the rest of the
// AxiosResponse (status/headers) is untouched. Defensive passthrough: a body that is not a code:"OK" object
// carrying a "data" key flows through byte-identical — non-/api surfaces (/api/knot, SSE text/event-stream),
// Blob/binary bodies, strings, and not-yet-wrapped legacy bodies during rollout all take this branch.
// Non-2xx never reaches here (axios rejects first); the error envelope is handled in the error path below.
function unwrapEnvelope(resp: AxiosResponse): AxiosResponse {
  const body = resp?.data
  if (body && typeof body === 'object' && (body as Record<string, unknown>).code === 'OK' && 'data' in body) {
    resp.data = (body as { data: unknown }).data
  }
  return resp
}

api.interceptors.response.use(
  unwrapEnvelope,
  async (err) => {
    // Blob error bodies (PRD multiformat spec §8): requests with responseType:'blob' (binary
    // endpoints — the PRD original-file stream) receive their 4xx/5xx envelopes as a Blob too,
    // so the code/message extraction below would see nothing. Decode ONCE here (text() +
    // JSON.parse) and swap the parsed object into err.response.data — every downstream consumer
    // (code attach, errText dictionary mapping, ErrorState data-code) then sees the exact same
    // plain shape the JSON path produces; components never hand-roll this. A non-JSON blob
    // (truncated body, HTML error page) keeps the Blob and falls through to the raw tiers.
    const body = err.response?.data
    if (body instanceof Blob && body.size > 0) {
      try {
        const parsed = JSON.parse(await body.text())
        if (parsed && typeof parsed === 'object') err.response.data = parsed
      } catch { /* not an envelope: keep the Blob */ }
    }
    // Error-code passthrough (error-code spec §5.1): the code from the backend error envelope
    // {"code","message","data":null,"request_id"} is attached to the err object, reused by errText
    // translation and ErrorState's data-code rendering.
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

// errText fallback chain (error-code spec §5.1 + envelope T2): err.<CODE> entry → backend English original →
// axios message → generic failure copy common.requestFailed (the former generic-failure hardcode migrated into
// the i18n dual dictionaries). vue-i18n returns the key itself for missing entries, which is how absence is detected to fall to the next level.
// The raw-text tier reads the new envelope's "message" first and keeps "error" as a transition-tolerant fallback
// (error bodies renamed error→message in the envelope ruling; not every surface flips in the same deploy).
export function errText(e: any, code?: string): string {
  const c = code || e?.code || e?.response?.data?.code
  if (c) {
    const t = i18n.global.t(`err.${c}`)
    if (t !== `err.${c}`) return t
  }
  return e?.response?.data?.message || e?.response?.data?.error || e?.message || i18n.global.t('common.requestFailed')
}

// errMsg is kept as an alias of errText (error-code spec §5.1): existing calls need zero changes
// and automatically gain error-code i18n.
export const errMsg = errText
