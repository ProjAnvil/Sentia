import axios from 'axios'
import { toast } from '../ui/feedback'
import router from '../router'
import { currentProjectId } from '../stores/project'
import { i18n } from '../i18n'

// _silent：高频轮询请求标记——失败时跳过统一 toast（避免轰炸），由调用方
// 自行呈现「连接中断」类状态条；401 登录跳转不受影响。
// _skipProject：跳过 project_id 注入（如挂靠/声明弹窗需要全量列表，§4.1 例外口）。
declare module 'axios' {
  export interface AxiosRequestConfig {
    _silent?: boolean
    _skipProject?: boolean
  }
}

export const api = axios.create({ baseURL: '/api' })

// project 全局切换器（物料关联规格 §4.1/§9.5）：选定具体项目时对六个列表端点统一
// 注入 project_id query（0/缺省 = 全部），页面不逐个手写。仅精确匹配列表路径——
// 详情/子资源端点（/features/:id、/features/:id/requirements 等）不受影响；
// 调用方已显式带 project_id 时不覆盖。
const PROJECT_SCOPED_LISTS = new Set(['/features', '/sprints', '/repos', '/releases', '/test-cases', '/pipelines'])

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
  (err) => {
    // 错误码透传（错误码规格 §5.1）：后端 {"error","code"} 的 code 挂到 err
    // 对象，供 errText 翻译与 ErrorState 的 data-code 渲染复用。
    const code: string | undefined = err.response?.data?.code
    if (code) (err as any).code = code
    if (err.response?.status === 401) {
      localStorage.removeItem('sentia_token')
      if (router.currentRoute.value.path !== '/login') router.push('/login')
    } else if (!err.config?._silent) {
      toast(errText(err, code), 'error', code)
    }
    return Promise.reject(err)
  }
)

// errText 回退链（错误码规格 §5.1）：err.<CODE> 词条 → 后端英文原文 →
// axios message → 通用失败文案 common.requestFailed（原 '请求失败' 硬编码迁入
// i18n 双词典）。vue-i18n 对缺失词条返回键本身，据此判定未收录落到下一级。
export function errText(e: any, code?: string): string {
  const c = code || e?.code || e?.response?.data?.code
  if (c) {
    const t = i18n.global.t(`err.${c}`)
    if (t !== `err.${c}`) return t
  }
  return e?.response?.data?.error || e?.message || i18n.global.t('common.requestFailed')
}

// errMsg 保留为 errText 别名（错误码规格 §5.1）：存量调用零改动，
// 自动获得错误码 i18n 能力。
export const errMsg = errText
