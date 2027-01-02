<template>
  <div>
    <h2 class="sr-only">{{ t('org.permissionsTabs') }}</h2>
    <div class="tabs tabs-bordered mb-4" role="tablist" :aria-label="t('org.permissionsTabs')" @keydown="onTabKeydown">
      <button role="tab" class="tab" :id="TAB_IDS[0]" :aria-selected="tab === 'matrix'" :tabindex="tab === 'matrix' ? 0 : -1" :class="{ 'tab-active': tab === 'matrix' }" @click="tab = 'matrix'">{{ t('org.permissionsTab') }}</button>
      <button role="tab" class="tab" :id="TAB_IDS[1]" :aria-selected="tab === 'menuvis'" :tabindex="tab === 'menuvis' ? 0 : -1" :class="{ 'tab-active': tab === 'menuvis' }" @click="openMenuVis()">{{ t('org.menuVisTab') }}</button>
    </div>

    <div v-if="tab === 'matrix'" role="tabpanel" :aria-labelledby="TAB_IDS[0]" class="flex flex-col gap-4">
      <PageSkeleton v-if="loading" variant="table" :count="4" />
      <ErrorState v-else-if="error" :error="error" @retry="reload" />
      <div v-else-if="!roles.length" class="text-center text-base-content/40 py-8">{{ t('org.permissionsEmpty') }}</div>
      <div v-else class="p-4">
        <div class="flex flex-col gap-3 sm:flex-row sm:items-end sm:justify-between mb-4">
          <label class="form-control w-full sm:max-w-xs">
            <span class="label-text mb-1">{{ t('org.roleSelectLabel') }}</span>
            <select v-model="selectedRole" class="select select-bordered select-sm w-full" :aria-label="t('org.roleSelectAria')">
              <option v-for="role in roles" :key="role" :value="role">{{ groupName(role) }}</option>
            </select>
          </label>
          <label class="form-control w-full sm:max-w-xs">
            <span class="label-text mb-1">{{ t('org.searchPermissionsAria') }}</span>
            <input v-model="searchQuery" type="search" class="input input-bordered input-sm w-full" :placeholder="t('org.searchPermissionsPlaceholder')" :aria-label="t('org.searchPermissionsAria')" />
          </label>
        </div>

        <div v-if="!visibleGroups.length" class="text-center text-base-content/40 py-8">{{ t('org.permissionSearchEmpty') }}</div>
        <div v-else class="grid grid-cols-12 cols-1 gap-4 md:grid-cols-12 md:cols-2 xl:grid-cols-12 xl:cols-3">
          <section v-for="group in visibleGroups" :key="group.id" class="card border border-base-300 bg-base-50 shadow-sm">
            <div class="card-body p-4">
              <h3 class="card-title text-base mb-2">{{ t(group.labelKey) }}</h3>
              <div class="divide-y divide-base-200">
                <div v-for="permission in group.permissions" :key="permission.action" data-testid="permission-row" class="flex items-center justify-between gap-3 py-2">
                  <span class="text-sm">{{ t(permission.labelKey) }}</span>
                  <input
                    type="checkbox"
                    class="toggle toggle-sm"
                    :disabled="!canMatrix"
                    :title="!canMatrix ? t('org.permissionToggleDenied') : undefined"
                    :aria-label="t(permission.labelKey)"
                    :checked="isAllowed(selectedRole, permission.action)"
                    @change="(e: Event) => toggle(selectedRole, permission.action, (e.target as HTMLInputElement).checked)"
                  />
                </div>
              </div>
            </div>
          </section>
        </div>
      </div>
    </div>

    <div v-else role="tabpanel" :aria-labelledby="TAB_IDS[1]" class="card bg-base-100 shadow-sm">
      <div class="flex justify-end mb-3 px-2 pt-2">
        <DeniedButton
          class="btn btn-sm"
          :denied="!canMatrix"
          :denied-reason="matrixDeniedText"
          @click="resetMenuVis"
        >{{ t('org.resetAll') }}</DeniedButton>
      </div>
      <div class="overflow-x-auto">
        <table class="table table-zebra table-sm">
          <thead><tr><th>{{ t('org.menu') }}</th><th v-for="r in mvRoles" :key="r" class="text-center">{{ groupName(r) }}</th></tr></thead>
          <tbody>
            <template v-for="g in mvGroups" :key="g.name">
              <tr class="bg-base-200/50">
                <td :colspan="mvRoles.length + 1" class="font-semibold text-sm py-2">{{ menuGroupTitle(g.name) }}</td>
              </tr>
              <tr v-for="m in g.menus" :key="m.key">
                <td class="whitespace-nowrap">
                  <span class="ml-4">{{ menuLabel(m.key, m.label) }}</span>
                </td>
                <td v-for="r in mvRoles" :key="r" class="text-center">
                  <input
                    type="checkbox"
                    class="checkbox checkbox-sm"
                    :checked="mvCell(r, m).checked"
                    :disabled="mvCell(r, m).disabled"
                    :title="mvCell(r, m).title"
                    @change="(ev: Event) => toggleMenuVis(r, m.key, (ev.target as HTMLInputElement).checked)"
                  />
                </td>
              </tr>
            </template>
          </tbody>
        </table>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, errMsg } from '../api/http'
import { toast, confirmDialog } from '../ui/feedback'
import PageSkeleton from '../ui/PageSkeleton.vue'
import ErrorState from '../ui/ErrorState.vue'
import DeniedButton from '../ui/DeniedButton.vue'
import { useAsyncPage } from '../ui/useAsyncPage'
import { groupName, menuLabel } from '../ui/labels'
import { permissionForAction, permissionGroups } from '../ui/permissionCatalog'
import { useAuth } from '../stores/auth'

const { t } = useI18n()
const auth = useAuth()
const canMatrix = computed(() => auth.can('matrix:write'))
const matrixDeniedText = t('label.rbacDenied', { names: t('org.permissionName.manageRoles') })

interface MatrixPageData { matrix: any[] }
const { data, loading, error, reload } = useAsyncPage<MatrixPageData>(async () => {
  const { data: m } = await api.get('/matrix', { _silent: true })
  return { matrix: m || [] }
})
const matrix = computed(() => data.value?.matrix || [])
const tab = ref<'matrix' | 'menuvis'>('matrix')
const TAB_IDS = ['permissions-tab-matrix', 'permissions-tab-menuvis'] as const
const TAB_ORDER = ['matrix', 'menuvis'] as const

function onTabKeydown(e: KeyboardEvent) {
  const idx = TAB_ORDER.indexOf(tab.value)
  const delta = e.key === 'ArrowRight' ? 1 : e.key === 'ArrowLeft' ? -1 : 0
  if (!delta) return
  e.preventDefault()
  const list = e.currentTarget as HTMLElement
  const next = TAB_ORDER[(idx + delta + TAB_ORDER.length) % TAB_ORDER.length]
  tab.value = next
  if (next === 'menuvis') openMenuVis()
  requestAnimationFrame(() => {
    list?.querySelector<HTMLElement>('[tabindex="0"]')?.focus()
  })
}

// Roles come from the matrix payload, so newly added roles need no page change.
const ROLE_ORDER = ['product', 'development', 'testing', 'operations', 'architect', 'project_admin', 'admin']
const roles = computed<string[]>(() => {
  const present = new Set(matrix.value.map((m: any) => m.role).filter(Boolean))
  return [...present].sort((a, b) => {
    const ai = ROLE_ORDER.indexOf(a)
    const bi = ROLE_ORDER.indexOf(b)
    return (ai < 0 ? ROLE_ORDER.length : ai) - (bi < 0 ? ROLE_ORDER.length : bi) || a.localeCompare(b)
  })
})
const selectedRole = ref('')
const searchQuery = ref('')
watch(roles, (list) => {
  if (!list.includes(selectedRole.value)) selectedRole.value = list[0] || ''
}, { immediate: true })

function permissionNameFor(action: string): string {
  const permission = permissionForAction(action)
  return permission ? t(permission.labelKey) : t('org.permissionName.unknown')
}

const visibleGroups = computed(() => {
  const term = searchQuery.value.trim().toLocaleLowerCase()
  return permissionGroups
    .map((group) => ({
      ...group,
      permissions: group.permissions.filter((permission) => {
        if (!term) return true
        const groupTitle = t(group.labelKey).toLocaleLowerCase()
        const permissionName = permissionNameFor(permission.action).toLocaleLowerCase()
        return groupTitle.includes(term) || permissionName.includes(term)
      }),
    }))
    .filter((group) => group.permissions.length > 0)
})

const isAllowed = (role: string, action: string) =>
  matrix.value.some((m: any) => m.role === role && m.action === action && m.allowed)

async function toggle(role: string, action: string, allowed: boolean) {
  if (!canMatrix.value) return
  try { await api.put('/matrix', { role, action, allowed }); reload() }
  catch (e) { toast(errMsg(e), 'error') }
}

const mv = ref<any>(null)
const mvRoles = computed<string[]>(() => mv.value?.roles || [])
const mvGroups = computed(() => {
  const out: { name: string; menus: any[] }[] = []
  for (const m of mv.value?.menus || []) {
    const last = out[out.length - 1]
    if (last && last.name === m.group) last.menus.push(m)
    else out.push({ name: m.group, menus: [m] })
  }
  return out
})

const MENU_GROUP_KEYS: Record<string, string> = {
  'main.flagship': 'org.menuGroup.flagship',
  'main.product': 'org.menuGroup.product', 'main.dev': 'org.menuGroup.dev',
  'main.test': 'org.menuGroup.test', 'main.ops': 'org.menuGroup.ops', 'main.meta': 'org.menuGroup.meta',
  'main.flow': 'org.menuGroup.flow', 'main.design': 'org.menuGroup.design',
  'main.kb': 'org.menuGroup.kb', 'main.materials': 'org.menuGroup.materials',
  'settings.ai': 'org.menuGroup.ai', 'settings.env': 'org.menuGroup.env',
  'settings.general': 'org.menuGroup.general',
  'settings.ai.model': 'org.menuGroup.aiModel', 'settings.ai.plugins': 'org.menuGroup.aiPlugin',
  'settings.feature.templates': 'org.menuGroup.featureTemplate',
  'settings.feature.knowledge': 'org.menuGroup.featureKnowledge',
  'settings.feature.document': 'org.menuGroup.featureDocument',
  'settings.feature.chat': 'org.menuGroup.featureChat',
  'settings.system.environment': 'org.menuGroup.systemEnvironment',
  'settings.system.access': 'org.menuGroup.systemAccess',
  'settings.system.audit': 'org.menuGroup.systemAudit',
  'settings.system.governance': 'org.menuGroup.systemGovernance',
  'settings.system.maintenance': 'org.menuGroup.systemMaintenance',
  main: 'org.menuGroup.home', settings: 'org.menuGroup.settings',
}

const menuGroupTitle = (g: string) => {
  const key = MENU_GROUP_KEYS[g]
  return key ? t(key) : g
}

const mvDerived = (role: string, key: string) =>
  (mv.value?.derived || []).some((d: any) => d.role === role && d.menu_key === key && d.visible)
const mvOverride = (role: string, key: string) =>
  (mv.value?.overrides || []).some((o: any) => o.role === role && o.menu_key === key && o.hidden)

const mvCell = (role: string, m: any): { checked: boolean; disabled: boolean; title?: string } => {
  if (role === 'admin') return { checked: true, disabled: true, title: t('org.mvAdminTitle') }
  if (!mvDerived(role, m.key)) {
    return {
      checked: false,
      disabled: true,
      title: t('org.mvDerivedHidden', { action: permissionNameFor(m.required_action) }),
    }
  }
  return { checked: !mvOverride(role, m.key), disabled: !canMatrix.value, title: !canMatrix.value ? matrixDeniedText : undefined }
}

async function loadMenuVis() {
  const { data } = await api.get('/menu-visibility')
  mv.value = data
}
function openMenuVis() {
  tab.value = 'menuvis'
  if (!mv.value) loadMenuVis().catch((e) => toast(errMsg(e), 'error'))
}

async function toggleMenuVis(role: string, key: string, checked: boolean) {
  if (!canMatrix.value) return
  try {
    if (checked) await api.delete(`/menu-visibility/${role}/${key}`)
    else await api.put('/menu-visibility', { role, menu_key: key, hidden: true })
    await loadMenuVis()
  } catch (e) {
    toast(errMsg(e), 'error')
    await loadMenuVis()
  }
}

async function resetMenuVis() {
  if (!(await confirmDialog(t('org.mvResetConfirm'), t('org.resetAll'), { tone: 'danger' }))) return
  try {
    await api.post('/menu-visibility/reset')
    toast(t('org.mvResetDone'), 'success')
    await loadMenuVis()
  } catch (e) {
    toast(errMsg(e), 'error')
  }
}
</script>
