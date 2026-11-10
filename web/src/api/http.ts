import axios from 'axios'
import { toast } from '../ui/feedback'
import router from '../router'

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
    } else {
      toast(msg, 'error')
    }
    return Promise.reject(err)
  }
)

export function errMsg(e: any): string {
  return e?.response?.data?.error || e?.message || '请求失败'
}
