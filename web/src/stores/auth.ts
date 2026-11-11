import { defineStore } from 'pinia'
import { api } from '../api/http'

// 权限矩阵条目（GET /matrix），用于前端 can(action) 提前 affordance（P2-2）。
interface RoleMatrixEntry {
  role: string
  action: string
  allowed: boolean
}

// 菜单注册表行（GET /menus，RBAC v2 DR1）：key ↔ 路由映射在前端，服务端只发
// key/label/group/scope——菜单可见性的唯一事实源是后端按矩阵推导的结果。
export interface MenuRow {
  key: string
  label: string
  group: 'main' | 'settings'
  scope: 'global' | 'project'
  required_action: string
  sort: number
}

export const useAuth = defineStore('auth', {
  state: () => ({
    user: null as any,
    groups: [] as string[],
    llmAvailable: false,
    matrix: [] as RoleMatrixEntry[],
    menus: [] as MenuRow[],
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
    mainMenus(state): MenuRow[] {
      return state.menus.filter((m) => m.group === 'main')
    },
    settingMenus(state): MenuRow[] {
      return state.menus.filter((m) => m.group === 'settings')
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
      this.menus = []
    },
    async fetchMe() {
      // /auth/me、/matrix、/menus 并行；matrix/menus 失败不阻塞登录态
      const [me, matrix, menus] = await Promise.all([
        api.get('/auth/me'),
        api.get('/matrix', { _silent: true }).catch(() => ({ data: [] as RoleMatrixEntry[] })),
        api.get('/menus', { _silent: true }).catch(() => ({ data: [] as MenuRow[] })),
      ])
      this.user = me.data.user
      this.groups = me.data.groups
      this.llmAvailable = me.data.llm_available
      this.matrix = matrix.data || []
      this.menus = menus.data || []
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
