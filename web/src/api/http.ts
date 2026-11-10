import axios from 'axios'
import { toast } from '../ui/feedback'
import router from '../router'

// _silent：高频轮询请求标记——失败时跳过统一 toast（避免轰炸），由调用方
// 自行呈现「连接中断」类状态条；401 登录跳转不受影响。
declare module 'axios' {
  export interface AxiosRequestConfig {
    _silent?: boolean
  }
}

export const api = axios.create({ baseURL: '/api' })

api.interceptors.request.use((config) => {
  const token = localStorage.getItem('sentia_token')
  if (token) config.headers.Authorization = `Bearer ${token}`
  return config
})

api.interceptors.response.use(
  (resp) => resp,
  (err) => {
    const msg = err.response?.data?.error || err.message
    if (err.response?.status === 401) {
      localStorage.removeItem('sentia_token')
      if (router.currentRoute.value.path !== '/login') router.push('/login')
    } else if (!err.config?._silent) {
      toast(msg, 'error')
    }
    return Promise.reject(err)
  }
)

export function errMsg(e: any): string {
  return e?.response?.data?.error || e?.message || '请求失败'
}
