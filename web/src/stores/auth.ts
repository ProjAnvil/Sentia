import { defineStore } from 'pinia'
import { api } from '../api/http'

// Permission-matrix entries (GET /matrix), used by the frontend can(action) for early affordances (P2-2).
interface RoleMatrixEntry {
  role: string
  action: string
  allowed: boolean
}

// Menu-registry rows (GET /menus, RBAC v2 DR1): the key ↔ route mapping lives in the frontend; the server only sends
// key/label/group/scope — the single source of truth for menu visibility is the backend's matrix-derived result.
// Group value domain (sidebar IA §2/§3, S1): main.flow | main.design | main.materials | main.kb for the sidebar and
// settings.ai | settings.env for settings sections. Legacy flat main/settings rows are count-compatible only
// (mainMenus/settingMenus still tally them so totals stay stable) — Layout bucket-filters match main.*/settings.*
// subgroups exactly, so flat rows render in no bucket; menu rows must carry main.* grouping.
export interface MenuRow {
  key: string
  label: string
  group: string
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
    // granted_actions (GET /auth/me): global matrix ∪ any-project overlay through effective
    // roles (owner + implicit "lead", 2026-11-20 project-owner ruling). Project-derived
    // rights (template:write for owners/function leads) only surface here — the plain
    // matrix above carries global-group rows alone.
    grantedActions: null as string[] | null,
    // Onboarding gates (spec §4.1): first_run = no non-admin member exists yet;
    // the user object itself carries credential_state.
    firstRun: false,
  }),
  getters: {
    loggedIn: () => !!localStorage.getItem('sentia_token'),
    // can(action): admin passes through; granted_actions (when loaded) decides; the plain
    // global matrix stays as the pre-me-load fallback. Graying out/blocking affects only
    // write affordances; read browsing is unrestricted (consistent with backend 403 behavior).
    can(state) {
      return (action: string): boolean => {
        if (state.user?.is_admin) return true
        if (state.grantedActions) return state.grantedActions.includes(action)
        if (!state.groups.length || !state.matrix.length) return false
        return state.groups.some((g) =>
          state.matrix.some((m) => m.role === g && m.action === action && m.allowed),
        )
      }
    },
    // Sidebar rows: the flat `main` group plus every main.* subgroup (flow/design/materials).
    mainMenus(state): MenuRow[] {
      return state.menus.filter((m) => m.group === 'main' || m.group.startsWith('main.'))
    },
    // Settings-section rows: flat `settings` plus settings.ai / settings.env subgroups.
    settingMenus(state): MenuRow[] {
      return state.menus.filter((m) => m.group === 'settings' || m.group.startsWith('settings.'))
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
      this.grantedActions = null
      this.firstRun = false
    },
    async fetchMe() {
      // /auth/me, /matrix, /menus in parallel; matrix/menus failures don't block the logged-in state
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
      this.grantedActions = me.data.granted_actions || null
      this.firstRun = !!me.data.first_run
      // Compensating redirect (Review Focus 1): a fresh reload navigates before the
      // session user is loaded, so the guard had null state. Once it arrives, an
      // init-state user is pulled onto /first-login here. The router module has a
      // default export; dynamic import keeps this module free of a static cycle.
      if (this.user?.credential_state === 'init') {
        const { default: router } = await import('../router')
        if (router.currentRoute.value.path !== '/first-login') router.replace('/first-login')
      }
    },
    // First-login self-setup (spec §5.4): display name + own password; the
    // backend clears the init state and wipes the initial-password stash.
    async completeFirstLogin(name: string, newPassword: string) {
      await api.post('/users/me/credentials', { name, new_password: newPassword })
      await this.fetchMe()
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
