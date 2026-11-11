<template>
  <div class="max-w-4xl space-y-4">
    <div class="flex items-start justify-between gap-4 flex-wrap">
      <div>
        <h3 class="font-bold text-lg">插件中心</h3>
        <p class="text-xs text-base-content/50">插件在流水线运行时注入 agent 环境（skills / hooks / MCP），由 runner 物化。</p>
      </div>
      <button class="btn btn-primary btn-sm" :class="{ 'btn-disabled': !canWrite }" :title="canWrite ? undefined : deniedText" @click="openAdd">+ 添加来源</button>
    </div>

    <!-- B1: tab arrow-key switching -->
    <div ref="tablistEl" role="tablist" class="tabs tabs-bordered" @keydown="onTablistKeydown">
      <button role="tab" :aria-selected="tab === 'installed'" class="tab" :class="{ 'tab-active': tab === 'installed' }" @click="tab = 'installed'">已安装</button>
      <button role="tab" :aria-selected="tab === 'market'" class="tab" :class="{ 'tab-active': tab === 'market' }" @click="enterMarket">市场</button>
    </div>

    <!-- Tab: installed (E2: four-state integration, table skeleton / ErrorState / copy-style empty state) -->
    <div v-if="tab === 'installed'" class="card bg-base-100 shadow-sm">
      <div class="card-body p-0">
        <PageSkeleton v-if="loadingPlugins" variant="table" :count="4" />
        <ErrorState v-else-if="loadError" :error="loadError" title="插件列表加载失败" @retry="loadAll" />
        <table v-else class="table table-zebra">
          <thead>
            <tr>
              <th>插件</th>
              <th>来源</th>
              <th>版本</th>
              <th>状态</th>
              <th class="text-right">操作</th>
            </tr>
          </thead>
          <tbody>
            <tr v-if="!plugins.length">
              <td colspan="5" class="text-center text-base-content/50 py-10">
                暂无已安装插件——可到「市场」浏览并安装
                <button class="btn btn-xs btn-ghost text-primary" @click="enterMarket">去市场</button>
              </td>
            </tr>
            <tr v-for="p in plugins" :key="p.id">
              <td>
                <div class="flex items-center gap-2 flex-wrap">
                  <span class="font-semibold">{{ p.name }}</span>
                  <span v-if="p.origin_run_id > 0" class="badge badge-warning badge-sm">由 agent 安装</span>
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
                    :aria-label="`${p.enabled ? '停用' : '启用'}插件 ${p.name}`"
                    @change="(e: Event) => onToggle(p, e)"
                  />
                  <span class="text-xs" :class="p.enabled ? 'text-success' : 'text-base-content/50'">{{ p.enabled ? '启用' : '停用' }}</span>
                </label>
              </td>
              <td class="text-right">
                <button class="btn btn-ghost btn-xs text-error" :class="{ 'btn-disabled': !canWrite }" :title="canWrite ? undefined : deniedText" @click="onUninstall(p)">卸载</button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>

    <!-- Tab: marketplace -->
    <div v-else class="space-y-3">
      <div v-if="registries.length" class="flex items-center gap-2 flex-wrap">
        <select v-model="registryId" class="select select-bordered select-sm min-w-48" aria-label="插件来源">
          <option v-for="r in registries" :key="r.id" :value="r.id">{{ r.name }}</option>
        </select>
        <button class="btn btn-sm" :disabled="!registryId || refreshing" @click="refreshCatalog">
          <span v-if="refreshing" class="loading loading-spinner loading-sm"></span>
          {{ refreshing ? '拉取中…' : '刷新目录' }}
        </button>
        <button class="btn btn-ghost btn-xs" :class="{ 'btn-disabled': !canWrite }" :title="canWrite ? undefined : deniedText" :disabled="!registryId || refreshing" @click="onRemoveRegistry">删除来源</button>
        <span v-if="refreshing" class="text-xs text-base-content/50 inline-flex items-center gap-1">
          <span class="loading loading-spinner loading-xs"></span>同步克隆源仓库，可能需要十几秒
        </span>
      </div>

      <!-- No-source guide -->
      <div v-if="!registries.length" class="card bg-base-100 shadow-sm">
        <div class="card-body p-10 text-center">
          <h4 class="font-bold">先添加来源</h4>
          <p class="text-sm text-base-content/50">登记一个 marketplace git 仓库后，即可在此浏览并安装插件目录。</p>
          <div><button class="btn btn-primary btn-sm" @click="openAdd">+ 添加来源</button></div>
        </div>
      </div>

      <template v-else>
        <div v-if="refreshing" class="card bg-base-100 shadow-sm">
          <div class="card-body p-10 text-center text-base-content/50">
            <span class="loading loading-spinner loading-md mx-auto"></span>
            <p class="text-sm">正在拉取插件目录…</p>
          </div>
        </div>
        <template v-else>
          <div v-if="!catalog.length" class="card bg-base-100 shadow-sm">
            <div class="card-body p-10 text-center text-base-content/50">
              <p class="text-sm">{{ catalogLoaded ? '该来源目录为空' : '点击「刷新目录」拉取插件列表' }}</p>
            </div>
          </div>
          <div v-else class="grid md:grid-cols-2 gap-3">
            <div v-for="item in catalog" :key="item.name" class="card bg-base-100 shadow-sm">
              <div class="card-body p-4">
                <div class="flex items-start justify-between gap-2">
                  <div class="min-w-0">
                    <div class="flex items-center gap-2 flex-wrap">
                      <span class="font-semibold">{{ item.name }}</span>
                      <span class="badge badge-ghost badge-sm font-mono">{{ item.version || '—' }}</span>
                      <span v-if="installedMap.has(item.name)" class="badge badge-sm" :class="updatable(item) ? 'badge-warning' : 'badge-neutral'">
                        {{ updatable(item) ? `已安装，可更新至 ${item.version || 'HEAD'}` : '已安装' }}
                      </span>
                    </div>
                    <p class="text-xs text-base-content/60 mt-1">{{ item.description || '暂无描述' }}</p>
                  </div>
                  <button class="btn btn-primary btn-xs shrink-0" :class="{ 'btn-disabled': !canWrite }" :title="canWrite ? undefined : deniedText" @click="openInstall(item)">安装</button>
                </div>
              </div>
            </div>
          </div>
        </template>
      </template>
    </div>

    <!-- Add-source modal (AppModal + useForm field-level validation) -->
    <AppModal :open="addDlg" title="添加插件来源" @close="addDlg = false">
      <div class="space-y-3">
        <p class="text-xs text-base-content/40 -mt-2">* 为必填</p>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">Git 仓库地址<span class="text-error" aria-hidden="true">*</span></legend>
          <input
            v-model="addForm.git_url"
            class="input input-bordered w-full"
            :class="{ 'input-error': addErrors.git_url }"
            placeholder="https://github.com/example/marketplace.git"
            :aria-invalid="!!addErrors.git_url"
            :aria-describedby="addErrors.git_url ? 'err-git_url' : undefined"
          />
          <p v-if="addErrors.git_url" id="err-git_url" class="text-error text-xs mt-1" role="alert">{{ addErrors.git_url }}</p>
        </fieldset>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">名称<span class="text-error" aria-hidden="true">*</span></legend>
          <input
            v-model="addForm.name"
            class="input input-bordered w-full"
            :class="{ 'input-error': addErrors.name }"
            placeholder="mindforge"
            :aria-invalid="!!addErrors.name"
            :aria-describedby="addErrors.name ? 'err-name' : undefined"
          />
          <p v-if="addErrors.name" id="err-name" class="text-error text-xs mt-1" role="alert">{{ addErrors.name }}</p>
        </fieldset>
        <p class="text-xs text-base-content/40">来源须为含 .claude-plugin/marketplace.json 的 git 仓库；添加后立即拉取目录校验。</p>
      </div>
      <div class="modal-action">
        <button class="btn" :disabled="adding" @click="addDlg = false">取消</button>
        <button class="btn btn-primary" :disabled="adding" @click="submitAdd">
          <span v-if="adding" class="loading loading-spinner loading-sm"></span>添加
        </button>
      </div>
    </AppModal>

    <!-- Install confirmation modal (AppModal) -->
    <AppModal :open="installDlg" :title="`安装插件：${installTarget?.name || ''}`" @close="installDlg = false">
      <div v-if="installTarget" class="space-y-2 text-sm">
        <div class="flex gap-2"><span class="text-base-content/50 shrink-0 w-16">版本</span><span class="font-mono">{{ installTarget.version || '—' }}</span></div>
        <div class="flex gap-2"><span class="text-base-content/50 shrink-0 w-16">来源</span><span>market：{{ registryName(registryId) }}</span></div>
        <div class="flex gap-2"><span class="text-base-content/50 shrink-0 w-16">描述</span><span>{{ installTarget.description || '暂无描述' }}</span></div>
        <div class="rounded-lg bg-warning/10 border border-warning/30 p-3 text-xs leading-relaxed">
          安装后此插件将注入 agent 运行环境（skills/hooks/MCP），由 runner 在执行时物化。
        </div>
      </div>
      <div class="modal-action">
        <button class="btn" :disabled="installing" @click="installDlg = false">取消</button>
        <button class="btn btn-primary" :disabled="installing" @click="confirmInstall">
          <span v-if="installing" class="loading loading-spinner loading-sm"></span>确认安装
        </button>
      </div>
    </AppModal>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import {
  addRegistry, deleteRegistry, installPlugin, listPlugins, listRegistries,
  refreshRegistry, togglePlugin, uninstallPlugin,
} from '../../api/plugins'
import type { PluginCatalogItem, PluginItem, PluginRegistry } from '../../api/plugins'
import { confirmDialog, toast } from '../../ui/feedback'
import AppModal from '../../ui/AppModal.vue'
import PageSkeleton from '../../ui/PageSkeleton.vue'
import ErrorState from '../../ui/ErrorState.vue'
import { useForm } from '../../ui/useForm'
import { rbacDeniedText } from '../../ui/labels'
import { useAuth } from '../../stores/auth'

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
const { form: addForm, errors: addErrors, run: runAdd, reset: resetAdd } = useForm(
  {
    git_url: [{ type: 'required', msg: '请输入 Git 仓库地址' }],
    name: [{ type: 'required', msg: '请输入名称' }],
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
  if (s === 'market') return { cls: 'badge-info', label: '市场' }
  if (s === 'git') return { cls: 'badge-ghost', label: 'git' }
  return { cls: 'badge-ghost', label: '本地' }
}

// Source badge tooltip: market/git shows the source repo URL; local shows the local-directory convention
function sourceTitle(p: PluginItem): string {
  const reg = registries.value.find((r) => r.id === p.registry_id)
  if (p.source_type === 'local') return '本地插件（数据目录 agent/plugins/ 下）'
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
    toast(next ? `已启用 ${p.name}` : `已停用 ${p.name}`, 'success')
  } catch {
    p.enabled = prev
    el.checked = prev
  }
}

async function onUninstall(p: PluginItem) {
  if (!canWrite.value) return
  if (!(await confirmDialog('卸载将同时移除其 hooks 与 MCP 注册，确认？', `卸载 ${p.name}`))) return
  try {
    await uninstallPlugin(p.id)
    toast(`已卸载 ${p.name}`, 'success')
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
  if (!(await confirmDialog(`删除来源「${reg.name}」后将无法再从该来源浏览与安装插件（已安装插件不受影响），确认？`, '删除来源'))) return
  try {
    await deleteRegistry(reg.id)
    toast('来源已删除', 'success')
    catalog.value = []
    catalogLoaded.value = false
    await loadRegistries()
  } catch { /* the interceptor already toasted */ }
}

function openAdd() {
  if (!canWrite.value) return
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
      toast('来源已添加，正在拉取目录', 'success')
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
  const item = installTarget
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
    toast(existed ? `已更新 ${item.name} → ${item.version || 'HEAD'}` : `已安装 ${item.name}`, 'success')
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
