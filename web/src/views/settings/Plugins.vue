<template>
  <div class="flex flex-col max-w-4xl gap-4">
    <div class="flex items-start justify-between gap-4 flex-wrap">
      <div>
        <h3 class="font-bold text-lg">{{ t('plugin.title') }}</h3>
        <p class="text-xs text-base-content/50">{{ t('plugin.desc') }}</p>
      </div>
      <DeniedButton class="btn btn-primary btn-sm" :denied="!canWrite" :denied-reason="deniedText" @click="openAdd">{{ t('plugin.addSource') }}</DeniedButton>
    </div>

    <div ref="tablistEl" role="tablist" class="tabs tabs-bordered" @keydown="onTablistKeydown">
      <button role="tab" :aria-selected="tab === 'installed'" class="tab" :class="{ 'tab-active': tab === 'installed' }" @click="tab = 'installed'">{{ t('plugin.tabInstalled') }}</button>
      <button role="tab" :aria-selected="tab === 'market'" class="tab" :class="{ 'tab-active': tab === 'market' }" @click="enterMarket">{{ t('plugin.tabMarket') }}</button>
    </div>

    <!-- Installed: paged server-side; background install rows render immediately -->
    <div v-if="tab === 'installed'">
      <div class="p-0">
        <div class="p-3 flex items-center gap-2 flex-wrap">
          <input
            v-model="installedQuery"
            class="input input-bordered input-sm min-w-48"
            :aria-label="t('plugin.searchInstalled')"
            :placeholder="t('plugin.searchInstalled')"
            @keyup.enter="applyInstalledFilter"
          />
          <button class="btn btn-sm" @click="applyInstalledFilter">{{ t('common.search') }}</button>
        </div>
        <PageSkeleton v-if="loadingPlugins" variant="table" :count="4" />
        <ErrorState v-else-if="loadError" :error="loadError" :title="t('plugin.loadFailed')" @retry="loadAll" />
        <div v-else class="overflow-x-auto table-card-rows">
          <table class="table table-zebra">
            <thead>
              <tr>
                <th>{{ t('plugin.colName') }}</th>
                <th>{{ t('plugin.colSource') }}</th>
                <th>{{ t('plugin.colVersion') }}</th>
                <th>{{ t('plugin.colStatus') }}</th>
                <th class="text-right">{{ t('plugin.colActions') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-if="!installed.length">
                <td colspan="5" class="text-center text-base-content/50 py-8">
                  {{ t('plugin.emptyInstalled') }}
                  <button class="btn btn-xs btn-ghost text-primary" @click="enterMarket">{{ t('plugin.goMarket') }}</button>
                </td>
              </tr>
              <tr v-for="p in installed" :key="p.id">
                <td>
                  <div class="flex items-center gap-2 flex-wrap">
                    <span class="font-semibold">{{ p.name }}</span>
                    <span v-if="p.origin_run_id > 0" class="badge badge-warning badge-sm">{{ t('plugin.agentInstalled') }}</span>
                  </div>
                </td>
                <td>
                  <span
                    class="badge badge-sm"
                    :class="sourceBadge(p.source_type).cls"
                    :title="sourceTitle(p)"
                  >{{ sourceBadge(p.source_type).label }}</span>
                </td>
                <td><span class="font-mono text-xs">{{ p.version || '—' }}</span></td>
                <td>
                  <div class="flex flex-col gap-2">
                    <span class="badge badge-sm" :class="statusBadge(p.status).cls" :title="p.error || statusLabel(p.status)">
                      {{ statusLabel(p.status) }}
                    </span>
                    <label class="flex items-center gap-2 cursor-pointer" :class="p.status !== 'ready' ? 'opacity-50' : ''">
                      <input
                        type="checkbox"
                        class="toggle toggle-success toggle-sm"
                        :checked="p.enabled"
                        :disabled="p.status !== 'ready'"
                        :aria-label="p.enabled ? t('plugin.disableAria', { name: p.name }) : t('plugin.enableAria', { name: p.name })"
                        @change="(e: Event) => onToggle(p, e)"
                      />
                      <span class="text-xs" :class="p.enabled ? 'text-success' : 'text-base-content/50'">{{ p.enabled ? t('plugin.enabledLabel') : t('plugin.disabledLabel') }}</span>
                    </label>
                  </div>
                </td>
                <td class="text-right">
                  <DeniedButton class="btn btn-ghost btn-xs text-error" :denied="!canWrite" :denied-reason="deniedText" @click="onUninstall(p)">{{ t('plugin.uninstall') }}</DeniedButton>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <div class="px-3 pb-2">
          <PaginationBar
            :total="installedTotal"
            :page="installedPage"
            :page-size="installedPageSize"
            :loading="loadingPlugins"
            @update:page="v => installedPage = v"
            @update:page-size="v => installedPageSize = v"
          />
        </div>
      </div>
    </div>

    <!-- Marketplace: catalog pages come from the persisted background sync -->
    <div v-else class="flex flex-col gap-3">
      <div v-if="registries.length" class="flex items-center gap-2 flex-wrap">
        <select v-model="registryId" class="select select-bordered select-sm min-w-48" :aria-label="t('plugin.sourceAria')">
          <option v-for="r in registries" :key="r.id" :value="r.id">{{ r.name }}</option>
        </select>
        <span class="badge badge-sm" :class="statusBadge(selectedRegistry?.status || 'pending').cls">
          {{ statusLabel(selectedRegistry?.status || 'pending') }}
        </span>
        <button class="btn btn-sm" :disabled="!registryId || refreshing" @click="refreshCatalog">
          <span v-if="refreshing" class="loading loading-spinner loading-sm"></span>
          {{ refreshing ? t('plugin.refreshingBtn') : t('plugin.refreshBtn') }}
        </button>
        <DeniedButton class="btn btn-ghost btn-xs" :denied="!canWrite" :denied-reason="deniedText" :disabled="!registryId || refreshing" @click="onRemoveRegistry">{{ t('plugin.removeSourceTitle') }}</DeniedButton>
      </div>

      <div v-if="!registries.length" class="card bg-base-100 shadow-sm">
        <div class="card-body p-8 text-center">
          <h4 class="font-bold">{{ t('plugin.noSourceTitle') }}</h4>
          <p class="text-sm text-base-content/50">{{ t('plugin.noSourceDesc') }}</p>
          <div><DeniedButton class="btn btn-primary btn-sm btn-outline min-h-10" :denied="!canWrite" :denied-reason="deniedText" @click="openAdd">{{ t('plugin.addSource') }}</DeniedButton></div>
        </div>
      </div>

      <template v-else>
        <div v-if="selectedRegistry?.error" class="alert alert-error text-xs py-2" role="alert">
          <span>{{ t('plugin.catalogFailed') }}：{{ selectedRegistry.error }}</span>
          <button class="btn btn-xs btn-ghost" @click="refreshCatalog">{{ t('plugin.retrySync') }}</button>
        </div>
        <div class="flex items-center gap-2 flex-wrap">
          <input
            v-model="catalogQuery"
            class="input input-bordered input-sm min-w-48"
            :aria-label="t('plugin.searchMarket')"
            :placeholder="t('plugin.searchMarket')"
            @keyup.enter="applyCatalogFilter"
          />
          <button class="btn btn-sm" @click="applyCatalogFilter">{{ t('common.search') }}</button>
          <span v-if="catalogLoading || selectedRegistry?.status === 'pending' || selectedRegistry?.status === 'downloading'" class="text-xs text-base-content/50 inline-flex items-center gap-2">
            <span class="loading loading-spinner loading-xs"></span>{{ t('plugin.refreshHint') }}
          </span>
        </div>

        <div v-if="!catalog.length" class="card bg-base-100 shadow-sm">
          <div class="card-body p-8 text-center text-base-content/50">
            <p class="text-sm">
              {{ catalogLoading || selectedRegistry?.status !== 'ready'
                ? t('plugin.fetchingCatalog')
                : catalogQuery ? t('plugin.catalogNoMatch') : t('plugin.catalogEmpty') }}
            </p>
          </div>
        </div>
        <div v-else class="grid md:grid-cols-12 md:cols-2 gap-3">
          <div v-for="item in catalog" :key="item.name" class="card bg-base-100 shadow-sm">
            <div class="card-body p-4">
              <div class="flex items-start justify-between gap-2">
                <div class="min-w-0">
                  <div class="flex items-center gap-2 flex-wrap">
                    <span class="font-semibold">{{ item.name }}</span>
                    <KeyBadge>{{ item.version || '—' }}</KeyBadge>
                    <span v-if="summaryMap.has(item.name)" class="badge badge-sm" :class="updatable(item) ? 'badge-warning' : 'badge-neutral'">
                      {{ updatable(item) ? t('plugin.installedUpdatable', { version: item.version || 'HEAD' }) : t('plugin.installed') }}
                    </span>
                  </div>
                  <p class="text-xs text-base-content/60 mt-1">{{ item.description || t('plugin.noDesc') }}</p>
                </div>
                <DeniedButton class="btn btn-primary shrink-0 btn-outline btn-sm min-h-10" :denied="!canWrite" :denied-reason="deniedText" @click="openInstall(item)">{{ t('plugin.installBtn') }}</DeniedButton>
              </div>
            </div>
          </div>
        </div>
        <PaginationBar
          :total="catalogTotal"
          :page="catalogPage"
          :page-size="catalogPageSize"
          :loading="catalogLoading"
          @update:page="v => catalogPage = v"
          @update:page-size="v => catalogPageSize = v"
        />
      </template>
    </div>

    <AppModal :open="addDlg" :title="t('plugin.addSourceTitle')" @close="addDlg = false">
      <div class="flex flex-col gap-3">
        <p class="text-xs text-base-content/40 -mt-2">{{ t('plugin.requiredHint') }}</p>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('plugin.gitUrlLegend') }}<span class="text-error" aria-hidden="true">*</span></legend>
          <input
            v-model="addForm.git_url"
            class="input input-bordered w-full"
            :class="{ 'input-error': addErrors.git_url }"
            placeholder="https://github.com/example/marketplace.git"
            :aria-invalid="!!addErrors.git_url"
            :aria-describedby="addErrors.git_url ? 'err-git_url' : undefined"
          />
          <p v-if="addErrors.git_url" id="err-git_url" class="text-error text-xs mt-1" role="alert">{{ t('plugin.errGitUrl') }}</p>
        </fieldset>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('plugin.colName') }}<span class="text-error" aria-hidden="true">*</span></legend>
          <input
            v-model="addForm.name"
            class="input input-bordered w-full"
            :class="{ 'input-error': addErrors.name }"
            placeholder="mindforge"
            :aria-invalid="!!addErrors.name"
            :aria-describedby="addErrors.name ? 'err-name' : undefined"
          />
          <p v-if="addErrors.name" id="err-name" class="text-error text-xs mt-1" role="alert">{{ t('plugin.errName') }}</p>
        </fieldset>
        <p class="text-xs text-base-content/40">{{ t('plugin.addSourceHint') }}</p>
      </div>
      <div class="modal-action">
        <button class="btn" :disabled="adding" @click="addDlg = false">{{ t('common.cancel') }}</button>
        <button class="btn btn-primary" :disabled="adding" @click="submitAdd">
          <span v-if="adding" class="loading loading-spinner loading-sm"></span>{{ t('plugin.addBtn') }}
        </button>
      </div>
    </AppModal>

    <AppModal :open="installDlg" :title="t('plugin.installTitle', { name: installTarget?.name || '' })" @close="installDlg = false">
      <div v-if="installTarget" class="flex flex-col gap-2 text-sm">
        <div class="flex gap-2"><span class="text-base-content/50 shrink-0 w-16">{{ t('plugin.colVersion') }}</span><span class="font-mono">{{ installTarget.version || '—' }}</span></div>
        <div class="flex gap-2"><span class="text-base-content/50 shrink-0 w-16">{{ t('plugin.colSource') }}</span><span>{{ t('plugin.srcMarket') }}：{{ registryName(registryId) }}</span></div>
        <div class="flex gap-2"><span class="text-base-content/50 shrink-0 w-16">{{ t('plugin.descLegend') }}</span><span>{{ installTarget.description || t('plugin.noDesc') }}</span></div>
        <div class="rounded-lg bg-warning/10 border border-warning/30 p-3 text-xs leading-relaxed">
          {{ t('plugin.installWarn') }}
        </div>
      </div>
      <div class="modal-action">
        <button class="btn" :disabled="installing" @click="installDlg = false">{{ t('common.cancel') }}</button>
        <button class="btn btn-primary" :disabled="installing" @click="confirmInstall">
          <span v-if="installing" class="loading loading-spinner loading-sm"></span>{{ t('plugin.confirmInstall') }}
        </button>
      </div>
    </AppModal>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  addRegistry, deleteRegistry, getCatalog, installPlugin, listPluginSummaries, listPlugins,
  listRegistries, refreshRegistry, togglePlugin, uninstallPlugin,
} from '../../api/plugins'
import type {
  CatalogPage, PluginCatalogItem, PluginItem, PluginJobStatus, PluginRegistry, PluginSummary,
} from '../../api/plugins'
import { confirmDialog, toast } from '../../ui/feedback'
import AppModal from '../../ui/AppModal.vue'
import DeniedButton from '../../ui/DeniedButton.vue'
import KeyBadge from '../../ui/KeyBadge.vue'
import PageSkeleton from '../../ui/PageSkeleton.vue'
import ErrorState from '../../ui/ErrorState.vue'
import PaginationBar from '../../ui/PaginationBar.vue'
import { useForm } from '../../ui/useForm'
import { rbacDeniedText } from '../../ui/labels'
import { useAuth } from '../../stores/auth'

const { t } = useI18n()
const auth = useAuth()
const canWrite = computed(() => auth.can('entity:write'))
const deniedText = rbacDeniedText(['entity:write'])

const tab = ref<'installed' | 'market'>('installed')

// Installed: server pagination; pending rows are visible before clone/resolve ends.
const installed = ref<PluginItem[]>([])
const installedTotal = ref(0)
const installedPage = ref(1)
const installedPageSize = ref(20)
const installedQuery = ref('')
const loadingPlugins = ref(false)
const loadError = ref<any>(null)

// Sources, catalog page and compact install badges.
const registries = ref<PluginRegistry[]>([])
const registryId = ref(0)
const summaries = ref<PluginSummary[]>([])
const catalog = ref<PluginCatalogItem[]>([])
const catalogTotal = ref(0)
const catalogPage = ref(1)
const catalogPageSize = ref(20)
const catalogQuery = ref('')
const catalogLoading = ref(false)
const refreshing = ref(false)
const marketVisited = ref(false)

const addDlg = ref(false)
const adding = ref(false)
const { form: addForm, errors: addErrors, run: runAdd, reset: resetAdd } = useForm(
  {
    git_url: [{ type: 'required', msg: 'git_url' }],
    name: [{ type: 'required', msg: 'name' }],
  },
  { name: '', git_url: '' },
)

const installDlg = ref(false)
const installTarget = ref<PluginCatalogItem | null>(null)
const installing = ref(false)

const tablistEl = ref<HTMLDivElement>()
function onTablistKeydown(e: KeyboardEvent) {
  if (e.key !== 'ArrowRight' && e.key !== 'ArrowLeft') return
  e.preventDefault()
  const btns = Array.from(tablistEl.value?.querySelectorAll<HTMLButtonElement>('button[role="tab"]:not([disabled])') || [])
  if (!btns.length) return
  const idx = btns.indexOf(document.activeElement as HTMLButtonElement)
  const next = e.key === 'ArrowRight' ? (idx + 1 + btns.length) % btns.length : (idx - 1 + btns.length) % btns.length
  btns[next]?.focus()
  btns[next]?.click()
}

const selectedRegistry = computed(() => registries.value.find((r) => r.id === registryId.value))
const summaryMap = computed(() => new Map(summaries.value.map((p) => [p.name, p])))
const runningJobs = computed(() =>
  registries.value.some((r) => r.status === 'pending' || r.status === 'downloading') ||
  installed.value.some((p) => p.status === 'pending' || p.status === 'downloading'))

function statusLabel(s: PluginJobStatus) {
  const map: Record<PluginJobStatus, string> = {
    pending: t('plugin.statusPending'), downloading: t('plugin.statusDownloading'),
    ready: t('plugin.statusReady'), failed: t('plugin.statusFailed'),
  }
  return map[s] || s
}
function statusBadge(s: PluginJobStatus) {
  if (s === 'ready') return { cls: 'badge-success' }
  if (s === 'failed') return { cls: 'badge-error' }
  return { cls: 'badge-warning' }
}
const updatable = (item: PluginCatalogItem) => {
  const p = summaryMap.value.get(item.name)
  return !!p && p.status === 'ready' && p.version !== item.version
}
function sourceBadge(s: string): { cls: string; label: string } {
  if (s === 'market') return { cls: 'badge-info', label: t('plugin.srcMarket') }
  if (s === 'git') return { cls: 'badge-ghost', label: t('plugin.srcGit') }
  return { cls: 'badge-ghost', label: t('plugin.srcLocal') }
}
function sourceTitle(p: PluginItem): string {
  const reg = registries.value.find((r) => r.id === p.registry_id)
  if (p.source_type === 'local') return t('plugin.localSrcTitle')
  return reg ? `${reg.name}：${reg.git_url}` : p.source_type
}
const registryName = (id: number) => registries.value.find((r) => r.id === id)?.name || '—'

async function loadPlugins(silent = false) {
  loadingPlugins.value = true
  loadError.value = null
  try {
    const { data } = await listPlugins({
      page: installedPage.value, size: installedPageSize.value, q: installedQuery.value, silent,
    })
    installed.value = data.items
    installedTotal.value = data.total
  } catch (e) {
    loadError.value = e
  } finally {
    loadingPlugins.value = false
  }
}

async function loadSummaries(silent = false) {
  try {
    const { data } = await listPluginSummaries(silent)
    summaries.value = data
  } catch { /* the interceptor already toasted */ }
}

async function loadAll() {
  await Promise.all([loadPlugins(), loadRegistries(), loadSummaries()])
}

async function loadRegistries(silent = false) {
  try {
    const { data } = await listRegistries(silent)
    registries.value = data
    if (!data.some((r) => r.id === registryId.value)) registryId.value = data[0]?.id ?? 0
  } catch { /* the interceptor already toasted */ }
}

async function loadCatalog(silent = false) {
  if (!registryId.value) return
  catalogLoading.value = true
  try {
    const { data } = await getCatalog(registryId.value, {
      page: catalogPage.value, size: catalogPageSize.value, q: catalogQuery.value, silent,
    })
    catalog.value = data.items
    catalogTotal.value = data.total
  } catch {
    catalog.value = []
    catalogTotal.value = 0
  } finally {
    catalogLoading.value = false
  }
}

let pollTimer: number | undefined
let polling = false
function schedulePoll() {
  if (pollTimer !== undefined) window.clearTimeout(pollTimer)
  pollTimer = window.setTimeout(async () => {
    pollTimer = undefined
    if (polling) { schedulePoll(); return }
    polling = true
    try {
      await Promise.all([loadPlugins(true), loadRegistries(true), loadSummaries(true)])
      if (tab.value === 'market') await loadCatalog(true)
    } finally {
      polling = false
      if (runningJobs.value) schedulePoll()
    }
  }, 1500)
}
watch(runningJobs, (running) => {
  if (running) schedulePoll()
  else if (pollTimer !== undefined) {
    window.clearTimeout(pollTimer)
    pollTimer = undefined
  }
})
onUnmounted(() => {
  if (pollTimer !== undefined) window.clearTimeout(pollTimer)
})

watch([installedPage, installedPageSize], () => { loadPlugins() })
watch([catalogPage, catalogPageSize], () => { loadCatalog() })
watch(registryId, () => {
  catalogPage.value = 1
  loadCatalog()
})
function applyInstalledFilter() {
  installedPage.value = 1
  loadPlugins()
}
function applyCatalogFilter() {
  catalogPage.value = 1
  loadCatalog()
}

function enterMarket() {
  tab.value = 'market'
  if (!marketVisited.value) {
    marketVisited.value = true
    loadCatalog()
  }
}

async function onToggle(p: PluginItem, e: Event) {
  if (!canWrite.value || p.status !== 'ready') {
    ;(e.target as HTMLInputElement).checked = p.enabled
    return
  }
  const el = e.target as HTMLInputElement
  const prev = p.enabled
  const next = el.checked
  p.enabled = next
  try {
    await togglePlugin(p.id, next)
    toast(next ? t('plugin.enabledToast', { name: p.name }) : t('plugin.disabledToast', { name: p.name }), 'success')
  } catch {
    p.enabled = prev
    el.checked = prev
  }
}

async function onUninstall(p: PluginItem) {
  if (!(await confirmDialog(t('plugin.uninstallConfirm'), t('plugin.uninstallTitle', { name: p.name }), { tone: 'danger' }))) return
  try {
    await uninstallPlugin(p.id)
    toast(t('plugin.uninstalledToast', { name: p.name }), 'success')
    await Promise.all([loadPlugins(), loadSummaries()])
  } catch { /* the interceptor already toasted */ }
}

async function refreshCatalog() {
  if (!registryId.value || refreshing.value) return
  refreshing.value = true
  try {
    await refreshRegistry(registryId.value)
    toast(t('plugin.refreshQueuedToast'), 'success')
    await loadRegistries(true)
    schedulePoll()
  } catch { /* the interceptor already toasted */ } finally {
    refreshing.value = false
  }
}

async function onRemoveRegistry() {
  const reg = registries.value.find((r) => r.id === registryId.value)
  if (!reg) return
  if (!(await confirmDialog(t('plugin.removeSourceConfirm', { name: reg.name }), t('plugin.removeSourceTitle'), { tone: 'danger' }))) return
  try {
    await deleteRegistry(reg.id)
    toast(t('plugin.sourceRemovedToast'), 'success')
    catalog.value = []
    catalogTotal.value = 0
    await loadRegistries()
  } catch { /* the interceptor already toasted */ }
}

function openAdd() {
  resetAdd({ name: '', git_url: '' })
  addDlg.value = true
}

async function submitAdd() {
  if (!canWrite.value) return
  await runAdd(async () => {
    const name = addForm.name.trim()
    const gitUrl = addForm.git_url.trim()
    adding.value = true
    try {
      const { data } = await addRegistry(name, gitUrl)
      toast(t('plugin.sourceAddedToast'), 'success')
      addDlg.value = false
      await loadRegistries()
      registryId.value = data.id
      tab.value = 'market'
      marketVisited.value = true
      schedulePoll()
    } catch { /* the interceptor already toasted */ } finally {
      adding.value = false
    }
  })
}

function openInstall(item: PluginCatalogItem) {
  installTarget.value = item
  installDlg.value = true
}

async function confirmInstall() {
  const item = installTarget.value
  const reg = registries.value.find((r) => r.id === registryId.value)
  if (!item || !reg || !canWrite.value) return
  installing.value = true
  try {
    await installPlugin({
      name: item.name,
      registry_id: reg.id,
      source_type: 'market',
      version: item.version,
      rev: item.version || 'HEAD',
    })
    toast(t('plugin.installStartedToast', { name: item.name }), 'success')
    installDlg.value = false
    await Promise.all([loadPlugins(true), loadSummaries(true)])
    schedulePoll()
  } catch { /* the interceptor already toasted; the modal stays for retry */ } finally {
    installing.value = false
  }
}

onMounted(() => {
  loadAll()
})
</script>
