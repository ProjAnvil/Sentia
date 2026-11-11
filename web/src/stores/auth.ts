import { defineStore } from 'pinia'
import { api } from '../api/http'

// 权限矩阵条目（GET /matrix），用于前端 can(action) 提前 affordance（P2-2）。
interface RoleMatrixEntry {
  role: string
  action: string
  allowed: boolean
}

export const useAuth = defineStore('auth', {
  state: () => ({
    user: null as any,
    groups: [] as string[],
    llmAvailable: false,
    matrix: [] as RoleMatrixEntry[],
  }),
  getters: {
    loggedIn: () => !!localStorage.getItem('sentia_token'),
    // can(action)：admin 直通；否则用户所属组 ∩ matrix(role=组, action).allowed。
    // 置灰/拦截只影响写操作 affordance，读浏览不受限（与后端 403 行为一致）。
    can(state) {
      return (action: string): boolean => {
        if (state.user?.is_admin) return true
        if (!state.groups.length || !state.matrix.length) return false
        return state.groups.some((g) =>
          state.matrix.some((m) => m.role === g && m.action === action && m.allowed),
        )
      }
    },
  },
  actions: {
    async login(email: string, password: string) {
      const { data } = await api.post('/auth/login', { email, password })
      localStorage.setItem('sentia_token', data.token)
      await this.fetchMe()
    },
    async logout() {
      try { await api.post('/auth/logout') } catch { /* ignore */ }
      localStorage.removeItem('sentia_token')
      this.user = null
      this.groups = []
      this.matrix = []
    },
    async fetchMe() {
      // /auth/me 与 /matrix 并行（读侧全员可读）；matrix 失败不阻塞登录态
      const [me, matrix] = await Promise.all([
        api.get('/auth/me'),
        api.get('/matrix', { _silent: true }).catch(() => ({ data: [] as RoleMatrixEntry[] })),
      ])
      this.user = me.data.user
      this.groups = me.data.groups
      this.llmAvailable = me.data.llm_available
      this.matrix = matrix.data || []
    },
    async switchGroup(group: string) {
      await api.put(`/users/${this.user.id}`, {
        name: this.user.name,
        is_admin: this.user.is_admin,
        active_group: group,
      })
      this.user.active_group = group
    },
  },
})
