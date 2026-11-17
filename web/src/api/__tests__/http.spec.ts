// @vitest-environment jsdom
// http.spec.ts (uniform response envelope T2): the single spec exercising the REAL axios
// interceptor chain of api/http — every other spec mocks '@/api/http' at that boundary with
// post-unwrap shapes, so this is the only place the wrapped wire format
// {"code":"OK","message":"ok","data":<original>,"request_id"} is verified end-to-end.
// Injection point is the axios adapter (scripted wire responses); request → adapter →
// response success/error interceptors all run for real. jsdom docblock: http.ts pulls
// i18n + stores/project, which touch localStorage/document/window at module load.
import { describe, expect, it, vi, beforeEach } from 'vitest'
import { AxiosError, AxiosResponse, InternalAxiosRequestConfig } from 'axios'

vi.mock('../../ui/feedback', () => ({ toast: vi.fn() }))

import { api, errText } from '../http'
import { toast } from '../../ui/feedback'

// Scripted wire queue the fake adapter replays (mirrors what the backend envelope
// middleware actually puts on the wire). Adapters own settle semantics in axios v1:
// non-2xx must REJECT with an AxiosError carrying the response, exactly like xhr/http.
const wire: { status: number; data: any }[] = []

beforeEach(() => {
  wire.length = 0
  vi.clearAllMocks()
  api.defaults.adapter = async (config: InternalAxiosRequestConfig): Promise<AxiosResponse> => {
    const step = wire.shift()
    if (!step) throw new Error('http.spec: no scripted wire response')
    const response: AxiosResponse = { data: step.data, status: step.status, statusText: '', headers: {}, config }
    if (step.status >= 300) {
      throw new AxiosError(`Request failed with status code ${step.status}`, AxiosError.ERR_BAD_RESPONSE, config, {}, response)
    }
    return response
  }
})

describe('api response envelope unwrap (T2)', () => {
  it('2xx {code:"OK"} envelope: resp.data becomes the original body (login token shape)', async () => {
    wire.push({ status: 200, data: { code: 'OK', message: 'ok', data: { token: 't1', user: { id: 7 } }, request_id: 'req-1' } })
    const resp = await api.post('/auth/login', { email: 'a@b.c', password: 'x' })
    expect(resp.data).toEqual({ token: 't1', user: { id: 7 } })
  })

  it('write-confirm {ok:true} rides inside data verbatim — resp.data.ok still works', async () => {
    wire.push({ status: 200, data: { code: 'OK', message: 'ok', data: { ok: true }, request_id: 'req-2' } })
    const resp = await api.put('/repos/groups-batch', { changes: [] })
    expect(resp.data).toEqual({ ok: true })
    expect(resp.data.ok).toBe(true)
  })

  it('envelope with data:null unwraps to null (not the envelope, not undefined)', async () => {
    wire.push({ status: 200, data: { code: 'OK', message: 'ok', data: null, request_id: 'req-3' } })
    const resp = await api.delete('/features/9')
    expect(resp.data).toBeNull()
  })

  it('pagination envelope inside data: {items,total} keeps its shape', async () => {
    wire.push({ status: 200, data: { code: 'OK', message: 'ok', data: { items: [{ id: 1 }], total: 1 }, request_id: 'req-4' } })
    const resp = await api.get('/features', { params: { page: 1, size: 20 } })
    expect(resp.data).toEqual({ items: [{ id: 1 }], total: 1 })
  })

  it('non-envelope 2xx bodies pass through untouched (defensive: legacy/knot/SSE-adjacent shapes)', async () => {
    wire.push({ status: 200, data: [{ repo_id: 1, group_id: 2 }] })
    const bare = await api.get('/repo-groups')
    expect(bare.data).toEqual([{ repo_id: 1, group_id: 2 }])

    // A domain body that merely HAS a "data" field but no code:"OK" must not be stripped.
    wire.push({ status: 200, data: { data: 'payload-field', other: 1 } })
    const dataKey = await api.get('/strange')
    expect(dataKey.data).toEqual({ data: 'payload-field', other: 1 })

    // Binary bodies (Blob downloads) are objects without a code field — identity-preserved.
    const blob = new Blob(['bin'])
    wire.push({ status: 200, data: blob })
    const binary = await api.get('/export')
    expect(binary.data).toBe(blob)
  })

  it('error envelope: err.code attached, errText reads .message first, toast fires for non-silent', async () => {
    wire.push({ status: 400, data: { code: 'T2_PROBE_FAIL', message: 'boom from message', data: null, request_id: 'req-5' } })
    const err = await api.post('/features/1/advance', { to: 'dev' }).catch((e: any) => e)
    expect(err).toBeInstanceOf(AxiosError)
    expect(err.code).toBe('T2_PROBE_FAIL') // attached by the error interceptor (error-code spec §5.1)
    expect(errText(err)).toBe('boom from message') // no err.T2_PROBE_FAIL i18n entry → raw message wins
    expect(toast).toHaveBeenCalledWith('boom from message', 'error', 'T2_PROBE_FAIL')
  })

  it('error path transition tolerance: legacy .error body still maps when .message is absent', async () => {
    wire.push({ status: 409, data: { code: 'T2_PROBE_OLD', error: 'legacy error text' } })
    const err = await api.put('/repos/1/groups', { group_ids: [] }).catch((e: any) => e)
    expect(errText(err)).toBe('legacy error text')
    expect(toast).toHaveBeenCalledWith('legacy error text', 'error', 'T2_PROBE_OLD')
  })

  it('errText on a code with an i18n entry still prefers the translated copy', async () => {
    // PERM_DENIED is a registered 403 error code with err.<CODE> entries in both dictionaries;
    // the raw backend message loses to the zh-CN dictionary (default locale).
    wire.push({ status: 403, data: { code: 'PERM_DENIED', message: 'permission denied: feature:write', data: null, request_id: 'req-6' } })
    const err = await api.post('/features/1/advance', { to: 'dev' }).catch((e: any) => e)
    expect(errText(err)).toBe('无权限执行该操作')
    expect(toast).toHaveBeenCalledWith('无权限执行该操作', 'error', 'PERM_DENIED')
  })

  it('blob error body (responseType:blob): decoded once so the code maps through the i18n dictionary', async () => {
    // Binary endpoints (PRD original file, multiformat spec §7/§8) receive their 4xx/5xx
    // envelopes as a Blob; the interceptor must text()+JSON.parse it so code/errText/toast
    // behave exactly like the JSON path — the PRD_FILE_TOO_LARGE copy comes from err.<CODE>.
    const envelope = JSON.stringify({ code: 'PRD_FILE_TOO_LARGE', message: 'file exceeds 20MB limit', data: null, request_id: 'req-7' })
    wire.push({ status: 413, data: new Blob([envelope], { type: 'application/json' }) })
    const err = await api.get('/features/1/prd/9/file', { responseType: 'blob' }).catch((e: any) => e)
    expect(err).toBeInstanceOf(AxiosError)
    expect(err.code).toBe('PRD_FILE_TOO_LARGE')
    expect(errText(err)).toBe('文件超过 20MB 上限')
    expect(toast).toHaveBeenCalledWith('文件超过 20MB 上限', 'error', 'PRD_FILE_TOO_LARGE')
  })

  it('blob error body that is not JSON: kept as-is, falls through to the generic tiers', async () => {
    wire.push({ status: 502, data: new Blob(['<html>bad gateway</html>'], { type: 'text/html' }) })
    const err = await api.get('/features/1/prd/9/file', { responseType: 'blob' }).catch((e: any) => e)
    // no envelope code attached (err.code stays axios's own ERR_BAD_RESPONSE machine code),
    // the copy comes from the axios-message tier
    expect(err.response.data).toBeInstanceOf(Blob)
    expect(errText(err)).toBe('Request failed with status code 502')
  })
})
