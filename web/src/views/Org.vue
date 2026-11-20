<template>
  <div>
    <!-- ARIA tabs (review #15): arrow keys roam focus, roving tabindex follows the
         daisyUI tab-active styling. First tab = the org management tree page (the old
         users/groups checkbox table was removed wholesale in the 2026-11-20 redo);
         matrix + menu visibility tabs are unchanged. -->
    <div class="tabs tabs-bordered mb-4" role="tablist" :aria-label="t('org.tabsLabel')" @keydown="onTabKeydown">
      <button role="tab" class="tab" :class="{ 'tab-active': tab === 'tree' }" :aria-selected="tab === 'tree'" :tabindex="tab === 'tree' ? 0 : -1" @click="tab = 'tree'">{{ t('org.treeTab') }}</button>
      <button role="tab" class="tab" :class="{ 'tab-active': tab === 'matrix' }" :aria-selected="tab === 'matrix'" :tabindex="tab === 'matrix' ? 0 : -1" @click="tab = 'matrix'">{{ t('org.matrixTab') }}</button>
      <button role="tab" class="tab" :class="{ 'tab-active': tab === 'menuvis' }" :aria-selected="tab === 'menuvis'" :tabindex="tab === 'menuvis' ? 0 : -1" @click="openMenuVis()">{{ t('org.menuVisTab') }}</button>
    </div>

    <!-- Org management: dual-pane drag tree (members ↔ org nodes) -->
    <OrgManage v-if="tab === 'tree'" />

    <div v-else-if="tab === 'matrix'" class="card bg-base-100 shadow-sm overflow-x-auto">
      <!-- Four-state contract (review M-4): a failed page load renders the error state,
           never a header-only empty matrix. -->
      <PageSkeleton v-if="loading" variant="table" :count="4" />
      <ErrorState v-else-if="error" :error="error" @retry="reload" />
      <div v-else-if="!actions.length" class="text-center text-base-content/40 py-8">{{ t('org.matrixEmpty') }}</div>
      <table v-else class="table table-zebra table-sm">
        <thead><tr><th>{{ t('org.action') }}</th><th v-for="g in roles" :key="g" class="text-center">{{ groupName(g) }}</th></tr></thead>
        <tbody>
          <tr v-for="action in actions" :key="action">
            <td class="font-mono text-xs">{{ action }}<span class="text-xs text-base-content/50 ml-1">{{ actionName(action) }}</span></td>
            <td v-for="g in roles" :key="g" class="text-center">
              <input
                type="checkbox"
                class="toggle toggle-sm"
                :disabled="!canMatrix"
                :checked="isAllowed(g, action)"
                @change="(e: Event) => toggle(g, action, (e.target as HTMLInputElement).checked)"
              />
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <!-- Menu visibility (sidebar IA spec §12/D11): deny-only checkbox matrix — rows are registry menus
         grouped with separator header rows, columns the role universe; three-state cells per spec. -->
    <div v-else class="card bg-base-100 shadow-sm">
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
                <td :colspan="mvRoles.length + 1" class="font-semibold text-sm py-1.5">{{ menuGroupTitle(g.name) }}</td>
              </tr>
              <tr v-for="m in g.menus" :key="m.key">
                <td class="whitespace-nowrap">
                  <span class="ml-4">{{ menuLabel(m.key, m.label) }}</span>
                  <span class="text-xs text-base-content/40 ml-1 font-mono">{{ m.key }}</span>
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
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, errMsg } from '../api/http'
import { toast, confirmDialog } from '../ui/feedback'
import PageSkeleton from '../ui/PageSkeleton.vue'
import ErrorState from '../ui/ErrorState.vue'
import DeniedButton from '../ui/DeniedButton.vue'
import { useAsyncPage } from '../ui/useAsyncPage'
import { actionName, rbacDeniedText, groupName, menuLabel } from '../ui/labels'
import { useAuth } from '../stores/auth'
import OrgManage from './org/OrgManage.vue'

const { t } = useI18n()
const auth = useAuth()
const canMatrix = computed(() => auth.can('matrix:write'))
const matrixDeniedText = rbacDeniedText(['matrix:write'])

// Four-state data source for the matrix tab (review #2): page-level GET per the
// useAsyncPage contract (_silent — failures surface via ErrorState, not toasts).
// The org-management tree tab owns its own loading (inside OrgManage).
interface MatrixPageData { matrix: any[] }
const { data, loading, error, reload } = useAsyncPage<MatrixPageData>(async () => {
  const { data: m } = await api.get('/matrix', { _silent: true })
  return { matrix: m || [] }
})
const matrix = computed(() => data.value?.matrix || [])
const tab = ref<'tree' | 'matrix' | 'menuvis'>('tree')
// Roving tabindex support (review #15): ArrowLeft/Right move between the three tabs.
const TAB_ORDER = ['tree', 'matrix', 'menuvis'] as const
function onTabKeydown(e: KeyboardEvent) {
  const idx = TAB_ORDER.indexOf(tab.value)
  const delta = e.key === 'ArrowRight' ? 1 : e.key === 'ArrowLeft' ? -1 : 0
  if (!delta) return
  e.preventDefault()
  // Capture currentTarget synchronously — it is nulled after event dispatch, so reading
  // it inside rAF was always null and focus never moved (final review I-1).
  const list = e.currentTarget as HTMLElement
  const next = TAB_ORDER[(idx + delta + TAB_ORDER.length) % TAB_ORDER.length]
  tab.value = next
  if (next === 'menuvis') openMenuVis()
  // Focus the newly active tab once Vue re-renders tabindex (microtask < rAF)
  requestAnimationFrame(() => {
    list?.querySelector<HTMLElement>('[tabindex="0"]')?.focus()
  })
}

// i18n DR3: matrix columns = English group keys (existing role_matrix.role values already migrated to English); header display goes through the dictionary
const roles = ['product', 'development', 'testing', 'operations', 'architect', 'admin']
const actions = computed(() => [...new Set(matrix.value.map((m: any) => m.action))].sort())

const isAllowed = (role: string, action: string) =>
  matrix.value.some((m: any) => m.role === role && m.action === action && m.allowed)

async function toggle(role: string, action: string, allowed: boolean) {
  if (!canMatrix.value) return
  try { await api.put('/matrix', { role, action, allowed }); reload() }
  catch (e) { toast(errMsg(e), 'error') }
}

// ---------- Menu visibility tab (sidebar IA spec §12/D11, deny-only overlay) ----------
// Snapshot from GET /menu-visibility: menus (enabled registry rows), roles (column universe),
// overrides (deny-only rows), derived (pre-overlay visibility per cell — server mirrors VisibleMenus).
const mv = ref<any>(null)
const mvRoles = computed<string[]>(() => mv.value?.roles || [])
// Registry rows arrive ordered by (group, sort); bucket them into group segments for separator rows.
const mvGroups = computed(() => {
  const out: { name: string; menus: any[] }[] = []
  for (const m of mv.value?.menus || []) {
    const last = out[out.length - 1]
    if (last && last.name === m.group) last.menus.push(m)
    else out.push({ name: m.group, menus: [m] })
  }
  return out
})
// Group header labels (sidebar IA 2026-11-19 groups) ride the org.menuGroup.* dictionary keys
const MENU_GROUP_KEYS: Record<string, string> = {
  'main.flagship': 'org.menuGroup.flagship',
  'main.product': 'org.menuGroup.product', 'main.dev': 'org.menuGroup.dev',
  'main.test': 'org.menuGroup.test', 'main.ops': 'org.menuGroup.ops', 'main.meta': 'org.menuGroup.meta',
  'main.flow': 'org.menuGroup.flow', 'main.design': 'org.menuGroup.design',
  'main.kb': 'org.menuGroup.kb', 'main.materials': 'org.menuGroup.materials',
  'settings.ai': 'org.menuGroup.ai', 'settings.env': 'org.menuGroup.env',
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

// Three-state semantics (spec §12): derived-invisible → disabled with guidance to the matrix tab;
// derived-visible + override hidden → unchecked but toggleable back (DELETE); otherwise checked
// toggleable (PUT hidden). The admin column is locked — is_admin bypasses the overlay entirely.
const mvCell = (role: string, m: any): { checked: boolean; disabled: boolean; title?: string } => {
  if (role === 'admin') return { checked: true, disabled: true, title: t('org.mvAdminTitle') }
  if (!mvDerived(role, m.key)) {
    return {
      checked: false,
      disabled: true,
      title: t('org.mvDerivedHidden', { action: actionName(m.required_action) }),
    }
  }
  return { checked: !mvOverride(role, m.key), disabled: !canMatrix.value }
}

async function loadMenuVis() {
  const { data } = await api.get('/menu-visibility')
  mv.value = data
}
function openMenuVis() {
  tab.value = 'menuvis'
  if (!mv.value) loadMenuVis().catch((e) => toast(errMsg(e), 'error'))
}

// Per-cell dirty save (spec §12): checked→unchecked PUTs a hidden row, unchecked(overridden)→checked
// DELETEs it; a failed write toasts and the snapshot reload rolls the checkbox back to server truth.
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
