<template>
  <div class="max-w-4xl space-y-4">
    <div class="flex items-start justify-between gap-4 flex-wrap">
      <div>
        <h3 class="font-bold text-lg">{{ t('plugin.title') }}</h3>
        <p class="text-xs text-base-content/50">{{ t('plugin.desc') }}</p>
      </div>
      <DeniedButton class="btn btn-primary btn-sm" :denied="!canWrite" :denied-reason="deniedText" @click="openAdd">{{ t('plugin.addSource') }}</DeniedButton>
    </div>

    <!-- B1: tab arrow-key switching -->
    <div ref="tablistEl" role="tablist" class="tabs tabs-bordered" @keydown="onTablistKeydown">
      <button role="tab" :aria-selected="tab === 'installed'" class="tab" :class="{ 'tab-active': tab === 'installed' }" @click="tab = 'installed'">{{ t('plugin.tabInstalled') }}</button>
      <button role="tab" :aria-selected="tab === 'market'" class="tab" :class="{ 'tab-active': tab === 'market' }" @click="enterMarket">{{ t('plugin.tabMarket') }}</button>
    </div>

    <!-- Tab: installed (E2: four-state integration, table skeleton / ErrorState / copy-style empty state) -->
    <div v-if="tab === 'installed'" class="card bg-base-100 shadow-sm">
      <div class="card-body p-0">
        <PageSkeleton v-if="loadingPlugins" variant="table" :count="4" />
        <ErrorState v-else-if="loadError" :error="loadError" :title="t('plugin.loadFailed')" @retry="loadAll" />
        <div v-else class="overflow-x-auto">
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
            <tr v-if="!plugins.length">
              <td colspan="5" class="text-center text-base-content/50 py-10">
                {{ t('plugin.emptyInstalled') }}
                <button class="btn btn-xs btn-ghost text-primary" @click="enterMarket">{{ t('plugin.goMarket') }}</button>
              </td>
            </tr>
            <tr v-for="p in plugins" :key="p.id">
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
              <td>
                <span class="font-mono text-xs">{{ p.version || '—' }}</span>
              </td>
              <td>
                <label class="flex items-center gap-2 cursor-pointer">
                  <input
                    type="checkbox"
                    class="toggle toggle-success toggle-sm"
                    :checked="p.enabled"
                    :aria-label="p.enabled ? t('plugin.disableAria', { name: p.name }) : t('plugin.enableAria', { name: p.name })"
                    @change="(e: Event) => onToggle(p, e)"
                  />
                  <span class="text-xs" :class="p.enabled ? 'text-success' : 'text-base-content/50'">{{ p.enabled ? t('plugin.enabledLabel') : t('plugin.disabledLabel') }}</span>
                </label>
              </td>
              <td class="text-right">
                <DeniedButton class="btn btn-ghost btn-xs text-error" :denied="!canWrite" :denied-reason="deniedText" @click="onUninstall(p)">{{ t('plugin.uninstall') }}</DeniedButton>
              </td>
            </tr>
          </tbody>
        </table>
        </div>
      </div>
    </div>

    <!-- Tab: marketplace -->
    <div v-else class="space-y-3">
      <div v-if="registries.length" class="flex items-center gap-2 flex-wrap">
        <select v-model="registryId" class="select select-bordered select-sm min-w-48" :aria-label="t('plugin.sourceAria')">
          <option v-for="r in registries" :key="r.id" :value="r.id">{{ r.name }}</option>
        </select>
        <button class="btn btn-sm" :disabled="!registryId || refreshing" @click="refreshCatalog">
          <span v-if="refreshing" class="loading loading-spinner loading-sm"></span>
          {{ refreshing ? t('plugin.refreshingBtn') : t('plugin.refreshBtn') }}
        </button>
        <DeniedButton class="btn btn-ghost btn-xs" :denied="!canWrite" :denied-reason="deniedText" :disabled="!registryId || refreshing" @click="onRemoveRegistry">{{ t('plugin.removeSourceTitle') }}</DeniedButton>
        <span v-if="refreshing" class="text-xs text-base-content/50 inline-flex items-center gap-1">
          <span class="loading loading-spinner loading-xs"></span>{{ t('plugin.refreshHint') }}
        </span>
      </div>

      <!-- No-source guide -->
      <div v-if="!registries.length" class="card bg-base-100 shadow-sm">
        <div class="card-body p-10 text-center">
          <h4 class="font-bold">{{ t('plugin.noSourceTitle') }}</h4>
          <p class="text-sm text-base-content/50">{{ t('plugin.noSourceDesc') }}</p>
          <div><DeniedButton class="btn btn-primary btn-sm" :denied="!canWrite" :denied-reason="deniedText" @click="openAdd">{{ t('plugin.addSource') }}</DeniedButton></div>
        </div>
      </div>

      <template v-else>
        <div v-if="refreshing" class="card bg-base-100 shadow-sm">
          <div class="card-body p-10 text-center text-base-content/50">
            <span class="loading loading-spinner loading-md mx-auto"></span>
            <p class="text-sm">{{ t('plugin.fetchingCatalog') }}</p>
          </div>
        </div>
        <template v-else>
          <div v-if="!catalog.length" class="card bg-base-100 shadow-sm">
            <div class="card-body p-10 text-center text-base-content/50">
              <p class="text-sm">{{ catalogLoaded ? t('plugin.catalogEmpty') : t('plugin.catalogHint') }}</p>
            </div>
          </div>
          <div v-else class="grid md:grid-cols-2 gap-3">
            <div v-for="item in catalog" :key="item.name" class="card bg-base-100 shadow-sm">
              <div class="card-body p-4">
                <div class="flex items-start justify-between gap-2">
                  <div class="min-w-0">
                    <div class="flex items-center gap-2 flex-wrap">
                      <span class="font-semibold">{{ item.name }}</span>
                      <KeyBadge>{{ item.version || '—' }}</KeyBadge>
                      <span v-if="installedMap.has(item.name)" class="badge badge-sm" :class="updatable(item) ? 'badge-warning' : 'badge-neutral'">
                        {{ updatable(item) ? t('plugin.installedUpdatable', { version: item.version || 'HEAD' }) : t('plugin.installed') }}
                      </span>
                    </div>
                    <p class="text-xs text-base-content/60 mt-1">{{ item.description || t('plugin.noDesc') }}</p>
                  </div>
                  <DeniedButton class="btn btn-primary btn-xs shrink-0" :denied="!canWrite" :denied-reason="deniedText" @click="openInstall(item)">{{ t('plugin.installBtn') }}</DeniedButton>
                </div>
              </div>
            </div>
          </div>
        </template>
      </template>
    </div>

    <!-- Add-source modal (AppModal + useForm field-level validation) -->
    <AppModal :open="addDlg" :title="t('plugin.addSourceTitle')" @close="addDlg = false">
      <div class="space-y-3">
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

    <!-- Install confirmation modal (AppModal) -->
    <AppModal :open="installDlg" :title="t('plugin.installTitle', { name: installTarget?.name || '' })" @close="installDlg = false">
      <div v-if="installTarget" class="space-y-2 text-sm">
        <div class="flex gap-2"><span class="text-base-content/50 shrink-0 w-16">{{ t('plugin.colVersion') }}</span><span class="font-mono">{{ installTarget.version || '—' }}</span></div>
        <div class="flex gap-2"><span class="text-base-content/50 shrink-0 w-16">{{ t('plugin.colSource') }}</span><span>market：{{ registryName(registryId) }}</span></div>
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
import { computed, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  addRegistry, deleteRegistry, installPlugin, listPlugins, listRegistries,
  refreshRegistry, togglePlugin, uninstallPlugin,
} from '../../api/plugins'
import type { PluginCatalogItem, PluginItem, PluginRegistry } from '../../api/plugins'
import { confirmDialog, toast } from '../../ui/feedback'
import AppModal from '../../ui/AppModal.vue'
import DeniedButton from '../../ui/DeniedButton.vue'
import KeyBadge from '../../ui/KeyBadge.vue'
import PageSkeleton from '../../ui/PageSkeleton.vue'
import ErrorState from '../../ui/ErrorState.vue'
import { useForm } from '../../ui/useForm'
import { rbacDeniedText } from '../../ui/labels'
import { useAuth } from '../../stores/auth'

const { t } = useI18n()
const auth = useAuth()
const canWrite = computed(() => auth.can('entity:write'))
const deniedText = rbacDeniedText(['entity:write'])

const tab = ref<'installed' | 'market'>('installed')

// Installed list
const plugins = ref<PluginItem[]>([])
const loadingPlugins = ref(false)
// E2: four states — first-load error retryable (retry refetches everything)
const loadError = ref<any>(null)

// Sources and the marketplace catalog
const registries = ref<PluginRegistry[]>([])
const registryId = ref(0)
const catalog = ref<PluginCatalogItem[]>([])
const refreshing = ref(false)
const catalogLoaded = ref(false)
const marketVisited = ref(false) // auto-fetch the catalog once on first entry to the marketplace tab

// Add-source modal (useForm: URL/name required, field-level errors)
const addDlg = ref(false)
const adding = ref(false)
// msgs are truthy markers; display copy comes from t('plugin.err*') in the template (locale-safe)
const { form: addForm, errors: addErrors, run: runAdd, reset: resetAdd } = useForm(
  {
    git_url: [{ type: 'required', msg: 'git_url' }],
    name: [{ type: 'required', msg: 'name' }],
  },
  { name: '', git_url: '' },
)

// Install confirmation modal
const installDlg = ref(false)
const installTarget = ref<PluginCatalogItem | null>(null)
const installing = ref(false)

// B1: tab arrow keys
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

const installedMap = computed(() => new Map(plugins.value.map((p) => [p.name, p])))

// Switching sources discards the previous source's catalog: install requests use the current select value as registry_id;
// without clearing, you'd see source A's cards while actually installing into source B
watch(registryId, () => {
  catalog.value = []
  catalogLoaded.value = false
})
const registryName = (id: number) => registries.value.find((r) => r.id === id)?.name || '—'
const updatable = (item: PluginCatalogItem) => {
  const p = installedMap.value.get(item.name)
  return !!p && p.version !== item.version
}

function sourceBadge(s: string): { cls: string; label: string } {
  if (s === 'market') return { cls: 'badge-info', label: t('plugin.srcMarket') }
  if (s === 'git') return { cls: 'badge-ghost', label: t('plugin.srcGit') }
  return { cls: 'badge-ghost', label: t('plugin.srcLocal') }
}

// Source badge tooltip: market/git shows the source repo URL; local shows the local-directory convention
function sourceTitle(p: PluginItem): string {
  const reg = registries.value.find((r) => r.id === p.registry_id)
  if (p.source_type === 'local') return t('plugin.localSrcTitle')
  return reg ? `${reg.name}：${reg.git_url}` : p.source_type
}

async function loadPlugins() {
  loadingPlugins.value = true
  loadError.value = null
  try {
    const { data } = await listPlugins()
    plugins.value = data
  } catch (e) {
    loadError.value = e
  } finally {
    loadingPlugins.value = false
  }
}

// E2: retry = refetch everything (plugins + sources)
async function loadAll() {
  await Promise.all([loadPlugins(), loadRegistries()])
}

async function loadRegistries() {
  try {
    const { data } = await listRegistries()
    registries.value = data
    // Fall back to the first item when the selected one is deleted/missing; zero out when no sources exist (marketplace tab shows the guide card)
    if (!data.some((r) => r.id === registryId.value)) registryId.value = data[0]?.id ?? 0
  } catch { /* the interceptor already toasted */ }
}

function enterMarket() {
  tab.value = 'market'
  if (!marketVisited.value) {
    marketVisited.value = true
    if (registryId.value) refreshCatalog()
  }
}

// Enable/disable: optimistic update, rollback on failure (errors toasted by the interceptor)
async function onToggle(p: PluginItem, e: Event) {
  if (!canWrite.value) {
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

// No permission guards on the button-only handlers: their entries are DeniedButtons, which
// intercept a denied click with an explaining toast first (disabled-semantics matrix). The
// toggle/submit handlers keep theirs — the checkbox is a real :disabled and the modal opens
// only after a permitted entry.
async function onUninstall(p: PluginItem) {
  if (!(await confirmDialog(t('plugin.uninstallConfirm'), t('plugin.uninstallTitle', { name: p.name }), { tone: 'danger' }))) return
  try {
    await uninstallPlugin(p.id)
    toast(t('plugin.uninstalledToast', { name: p.name }), 'success')
    await loadPlugins()
  } catch { /* the interceptor already toasted */ }
}

async function refreshCatalog() {
  if (!registryId.value || refreshing.value) return
  refreshing.value = true
  try {
    const { data } = await refreshRegistry(registryId.value)
    catalog.value = data.plugins ?? []
    catalogLoaded.value = true
  } catch {
    catalog.value = [] // the interceptor already toasted (502 carries the clone/read reason)
    catalogLoaded.value = false
  } finally {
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
    catalogLoaded.value = false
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
      // A 502 here from a wrong URL/credentials is toasted by the interceptor (e.g. "failed to read marketplace.json")
      await refreshCatalog()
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
    const existed = installedMap.value.has(item.name)
    // rev is resolved and stored by the backend at install: version is a tag pin; empty/"HEAD" gets resolved by cloning
    // the registry for the real HEAD hash (reproducible), so version||"HEAD" is fine
    await installPlugin({
      name: item.name,
      registry_id: reg.id,
      source_type: 'market',
      version: item.version,
      rev: item.version || 'HEAD',
    })
    toast(existed ? t('plugin.updatedToast', { name: item.name, version: item.version || 'HEAD' }) : t('plugin.installedToast', { name: item.name }), 'success')
    installDlg.value = false
    await loadPlugins()
  } catch { /* the interceptor already toasted; the modal stays for retry */ } finally {
    installing.value = false
  }
}

onMounted(() => {
  loadPlugins()
  loadRegistries()
})
</script>
