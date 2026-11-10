import { defineStore } from 'pinia'
import { api } from '../api/http'

export const useAuth = defineStore('auth', {
  state: () => ({
    user: null as any,
    groups: [] as string[],
    llmAvailable: false,
  }),
  getters: {
    loggedIn: () => !!localStorage.getItem('sentia_token'),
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
    },
    async fetchMe() {
      const { data } = await api.get('/auth/me')
      this.user = data.user
      this.groups = data.groups
      this.llmAvailable = data.llm_available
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
