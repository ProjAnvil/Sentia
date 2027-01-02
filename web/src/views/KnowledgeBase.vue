<template>
  <div>
    <PageSkeleton v-if="loading" variant="table" />
    <ErrorState v-else-if="error" :error="error" @retry="reload" />

    <div v-else-if="!project.projectId" class="alert alert-info">{{ t('kb.manage.selectProject') }}</div>

    <template v-else>
      <section :aria-label="t('kb.manage.title')">
        <div class="p-4 flex flex-col gap-4">
          <div>
            <h2 class="text-base font-semibold">{{ t('kb.manage.title') }}</h2>
            <p class="text-xs text-base-content/50">{{ t('kb.manage.subtitle') }}</p>
          </div>

          <div class="grid grid-cols-12 cols-1 lg:grid-cols-12 lg:cols-2 gap-4 items-start">
            <section class="card bg-base-200/40" :aria-label="t('kb.manage.listTitle')">
              <div class="card-body p-3 gap-2">
                <h3 class="text-sm font-semibold">{{ t('kb.manage.listTitle') }}</h3>
                <p v-if="!baseRows.length" class="text-xs text-base-content/50">{{ t('kb.manage.empty') }}</p>
                <div v-else class="overflow-x-auto table-card-rows">
                  <table class="table table-sm">
                    <thead>
                      <tr>
                        <th>{{ t('kb.manage.colName') }}</th>
                        <th>{{ t('kb.manage.colOrigin') }}</th>
                        <th>{{ t('kb.manage.colStatus') }}</th>
                        <th>{{ t('kb.manage.colUpdated') }}</th>
                        <th>{{ t('kb.manage.colActions') }}</th>
                      </tr>
                    </thead>
                    <tbody>
                      <tr
                        v-for="b in baseRows"
                        :key="b.id"
                        :data-kb-id="b.id"
                        :data-evidence-selected="evidenceBase?.id === b.id ? 'true' : undefined"
                        :class="{ 'ring-1 ring-primary': evidenceBase?.id === b.id }"
                      >
                        <td class="max-w-40 truncate">{{ b.name }}</td>
                        <td>{{ b.origin }}</td>
                        <td>
                          <span class="badge badge-sm" :class="statusBadgeClass(statusFor(b).status)">
                            {{ t(statusKey(statusFor(b).status)) }}
                          </span>
                          <span class="block text-xs text-base-content/50">{{ statusHint(statusFor(b).status) }}</span>
                        </td>
                        <td class="text-xs">{{ formatTime(statusFor(b).built_at) }}</td>
                        <td class="whitespace-nowrap">
                          <DeniedButton
                            class="btn btn-primary btn-outline btn-sm min-h-10"
                            :denied="!canKbWrite"
                            :denied-reason="writeDeniedText"
                            :disabled="kbBusy === b.id"
                            @click="doIndex(b)"
                          >{{ t('kb.manage.index') }}</DeniedButton>
                          <DeniedButton
                            v-if="!isDocsBase(b)"
                            class="btn btn-ghost btn-xs"
                            :denied="!canKbWrite"
                            :denied-reason="writeDeniedText"
                            :disabled="kbBusy === b.id"
                            @click="doSync"
                          >{{ t('kb.manage.update') }}</DeniedButton>
                          <DeniedButton
                            class="btn btn-ghost btn-xs"
                            :denied="!canKbWrite"
                            :denied-reason="writeDeniedText"
                            :disabled="kbBusy === b.id"
                            @click="doRebuild(b)"
                          >{{ t('kb.manage.rebuild') }}</DeniedButton>
                          <DeniedButton
                            v-if="!isDocsBase(b)"
                            class="btn btn-ghost btn-xs text-error"
                            :denied="!canRemoveKB"
                            :denied-reason="removeDeniedText"
                            :disabled="kbBusy === b.id"
                            @click="doRemove(b)"
                          >{{ t('kb.manage.remove') }}</DeniedButton>
                          <button class="btn btn-ghost btn-xs" @click="openDetail(b)">{{ t('kb.manage.details') }}</button>
                        </td>
                      </tr>
                    </tbody>
                  </table>
                </div>
              </div>
            </section>

            <section class="card bg-base-200/40" :aria-label="t('kb.add.title')">
              <div class="card-body p-3 gap-3">
                <h3 class="text-sm font-semibold">{{ t('kb.add.title') }}</h3>
                <div>
                  <p class="text-xs font-medium">{{ t('kb.add.scvTitle') }}</p>
                  <p class="text-xs text-base-content/50">{{ t('kb.add.scvHint') }}</p>
                  <ul v-if="scvAnalysis.length" class="menu menu-sm w-full">
                    <li v-for="analysis in scvAnalysis" :key="analysis">
                      <div class="flex items-center gap-2">
                        <span class="truncate text-xs flex-1" :title="analysis">{{ analysis }}</span>
                        <DeniedButton
                          class="btn btn-ghost btn-xs"
                          :denied="!canAddKB"
                          :denied-reason="addDeniedText"
                          @click="addBase(analysis, analysis.split('/').filter(Boolean).pop() || 'scv', 'scv')"
                        >{{ t('kb.add.scvAdd') }}</DeniedButton>
                      </div>
                    </li>
                  </ul>
                  <p v-else class="text-xs text-base-content/40">{{ t('kb.add.scvEmpty') }}</p>
                </div>

                <div class="border-t border-base-200 pt-3 flex flex-wrap items-end gap-2">
                  <fieldset class="fieldset flex-1 min-w-40">
                    <legend class="fieldset-legend">{{ t('kb.add.standaloneNameLabel') }}</legend>
                    <input
                      v-model.trim="newStandaloneName"
                      class="input input-bordered input-sm w-full"
                      :aria-label="t('kb.add.standaloneNameLabel')"
                      data-testid="standalone-kb-name"
                    />
                  </fieldset>
                  <DeniedButton
                    class="btn btn-outline btn-primary btn-sm"
                    :denied="!canAddKB"
                    :denied-reason="addDeniedText"
                    :disabled="creating"
                    data-testid="standalone-kb-create"
                    @click="createStandaloneBase"
                  >{{ t('kb.add.standaloneSubmit') }}</DeniedButton>
                </div>
                <p class="text-xs text-base-content/50">{{ t('kb.add.standaloneHint') }}</p>

                <div class="grid grid-cols-12 cols-1 sm:grid-cols-12 sm:cols-2 gap-2">
                  <fieldset class="fieldset">
                    <legend class="fieldset-legend">{{ t('kb.add.localPathLabel') }}</legend>
                    <input
                      v-model.trim="newKbRoot"
                      class="input input-bordered input-sm w-full"
                      :aria-label="t('kb.add.localPathLabel')"
                      :placeholder="t('kb.add.localPathPlaceholder')"
                    />
                  </fieldset>
                  <fieldset class="fieldset">
                    <legend class="fieldset-legend">{{ t('kb.add.localNameLabel') }}</legend>
                    <input
                      v-model.trim="newKbName"
                      class="input input-bordered input-sm w-full"
                      :aria-label="t('kb.add.localNameLabel')"
                    />
                  </fieldset>
                </div>
                <DeniedButton
                  class="btn btn-primary btn-sm w-fit"
                  :denied="!canAddKB"
                  :denied-reason="addDeniedText"
                  :disabled="adding"
                  @click="addLocalBase"
                >{{ t('kb.add.submit') }}</DeniedButton>
              </div>
            </section>
          </div>

          <section class="card bg-base-200/40" :aria-label="t('kb.discover.title')">
            <div class="card-body p-3 gap-2">
              <div class="flex items-center gap-2">
                <h3 class="text-sm font-semibold">{{ t('kb.discover.title') }}</h3>
                <button class="btn btn-ghost btn-xs" @click="reload">{{ t('kb.discover.refresh') }}</button>
              </div>
              <p class="text-xs text-base-content/50">{{ t('kb.discover.subtitle') }} {{ t('kb.discover.readOnlyNote') }}</p>
              <p v-if="!discovered.length" class="text-xs text-base-content/40">{{ t('kb.discover.empty') }}</p>
              <table v-else class="table table-sm">
                <thead><tr><th>{{ t('kb.discover.colPath') }}</th><th>{{ t('kb.discover.colSource') }}</th><th>{{ t('kb.discover.colAction') }}</th></tr></thead>
                <tbody>
                  <tr v-for="c in discovered" :key="c.path">
                    <td class="text-xs">{{ c.path }}</td>
                    <td>{{ c.source }}</td>
                    <td>
                      <DeniedButton
                        class="btn btn-ghost btn-xs"
                        :denied="!canAddKB"
                        :denied-reason="addDeniedText"
                        @click="addBase(c.path, c.path.split('/').filter(Boolean).pop() || 'kb', 'scv')"
                      >{{ t('kb.discover.add') }}</DeniedButton>
                    </td>
                  </tr>
                </tbody>
              </table>
            </div>
          </section>

          <section class="card bg-base-200/40" :aria-label="t('kb.status.title')">
            <div class="card-body p-3 gap-2">
              <h3 class="text-sm font-semibold">{{ t('kb.status.title') }}</h3>
              <p v-if="!kbStatuses.length" class="text-xs text-base-content/50">{{ t('kb.status.empty') }}</p>
              <template v-else>
                <p class="text-xs">
                  {{ t('kb.status.summary', { ready: countByStatus('ready'), changed: countByStatus('has_updates'), failed: countByStatus('failed') }) }}
                </p>
                <div class="grid grid-cols-12 cols-1 md:grid-cols-12 md:cols-2 gap-2">
                  <div v-for="s in kbStatuses" :key="s.kb" class="text-xs rounded border border-base-200 p-2">
                    <div class="flex items-center gap-2">
                      <span class="font-medium truncate">{{ s.kb }}</span>
                      <span class="badge badge-sm" :class="statusBadgeClass(s.status)">{{ t(statusKey(s.status)) }}</span>
                    </div>
                    <p class="text-base-content/60">{{ statusHint(s.status) }}</p>
                    <p v-if="s.built_at" class="text-base-content/60">{{ t('kb.status.builtAt', { time: formatTime(s.built_at) }) }}</p>
                    <p v-if="s.changed_files" class="text-warning">{{ t('kb.status.changedFiles', { n: s.changed_files }) }}</p>
                    <p v-if="s.last_error" class="text-error" role="alert">{{ t('kb.status.lastError', { msg: s.last_error }) }}</p>
                  </div>
                </div>
              </template>
              <div class="flex flex-wrap items-center gap-2 border-t border-base-200 pt-2">
                <fieldset class="fieldset">
                  <legend class="fieldset-legend">{{ t('kb.manage.schedule') }}</legend>
                  <input
                    v-model.number="scheduleMinutes"
                    type="number"
                    min="1"
                    class="input input-bordered input-sm w-24"
                    :aria-label="t('kb.manage.schedule')"
                    :disabled="statusBusy"
                  />
                </fieldset>
                <DeniedButton
                  class="btn btn-sm"
                  :denied="!canKbWrite"
                  :denied-reason="writeDeniedText"
                  :disabled="statusBusy"
                  @click="doSaveSchedule"
                >{{ t('kb.manage.saveSchedule') }}</DeniedButton>
                <DeniedButton
                  class="btn btn-sm"
                  :denied="!canKbWrite"
                  :denied-reason="writeDeniedText"
                  :disabled="statusBusy"
                  @click="doVerify"
                >{{ t('kb.manage.verify') }}</DeniedButton>
                <DeniedButton
                  class="btn btn-sm"
                  :denied="!canKbWrite"
                  :denied-reason="writeDeniedText"
                  :disabled="statusBusy"
                  @click="doMaterialize"
                >{{ t('kb.manage.materialize') }}</DeniedButton>
              </div>
            </div>
          </section>
        </div>
      </section>

      <DetailPanel :open="detailOpen" :title="t('kb.manage.detailTitle', { name: detailBase?.name || '' })" @close="detailOpen = false">
        <template v-if="detailBase">
          <dl class="grid grid-cols-12 cols-dl gap-y-2 text-sm">
            <dt class="text-base-content/50">{{ t('kb.manage.detailRoot') }}</dt><dd class="break-all">{{ detailBase.root }}</dd>
            <dt class="text-base-content/50">{{ t('kb.manage.detailIndexPath') }}</dt><dd class="break-all">{{ detailStatus.kb }} · #{{ detailBase.index_id }}</dd>
            <dt class="text-base-content/50">{{ t('kb.manage.detailRevision') }}</dt><dd>{{ detailStatus.chunks }} {{ t('kb.docUnit') }}</dd>
            <dt class="text-base-content/50">{{ t('kb.manage.detailChunks') }}</dt><dd>{{ detailStatus.chunks }}</dd>
            <dt class="text-base-content/50">{{ t('kb.manage.detailBuiltAt') }}</dt><dd>{{ formatTime(detailStatus.built_at) }}</dd>
            <dt class="text-base-content/50">{{ t('kb.manage.detailChangedFiles') }}</dt><dd>{{ detailStatus.changed_files }}</dd>
            <dt class="text-base-content/50">{{ t('kb.manage.detailLastError') }}</dt><dd>{{ detailStatus.last_error || '—' }}</dd>
            <dt class="text-base-content/50">{{ t('kb.manage.detailMaterialHash') }}</dt><dd class="break-all">{{ detailStatus.material_hash || '—' }}</dd>
          </dl>
        </template>
      </DetailPanel>

      <DetailPanel
        :open="evidenceOpen"
        :title="t('kb.evidence.title', { kb: evidenceBase?.name || evidenceKb })"
        @close="evidenceOpen = false"
      >
        <template v-if="evidenceBase">
          <dl class="grid grid-cols-12 cols-dl gap-y-2 text-sm">
            <dt class="text-base-content/50">{{ t('kb.evidence.kb') }}</dt>
            <dd class="break-all">{{ evidenceBase.name }} <span class="badge badge-ghost badge-xs">{{ evidenceBase.origin }}</span></dd>
            <dt class="text-base-content/50">{{ t('kb.evidence.path') }}</dt>
            <dd class="break-all font-mono" data-testid="evidence-path">{{ evidencePath }}</dd>
            <dt class="text-base-content/50">{{ t('kb.evidence.root') }}</dt>
            <dd class="break-all">{{ evidenceBase.root }}</dd>
            <dt class="text-base-content/50">{{ t('kb.evidence.status') }}</dt>
            <dd>{{ t(statusKey(statusFor(evidenceBase).status)) }}</dd>
          </dl>
        </template>
      </DetailPanel>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { api } from '../api/http'
import { useAsyncPage } from '../ui/useAsyncPage'
import {
  createKBBase, discoverKBs, getKBStatus, indexKB, listKBBases, listSCVRepos, materializeKB, rebuildKB,
  removeKBBase, setKBSchedule, syncKB, verifyKB,
  type KBBase, type KBStatusView, type KBDiscoverCandidate, type SCVResponse,
} from '../api/kb'
import { confirmDialog, toast } from '../ui/feedback'
import { rbacDeniedText } from '../ui/labels'
import { useProject } from '../stores/project'
import { useAuth } from '../stores/auth'
import PageSkeleton from '../ui/PageSkeleton.vue'
import ErrorState from '../ui/ErrorState.vue'
import DeniedButton from '../ui/DeniedButton.vue'
import DetailPanel from '../ui/DetailPanel.vue'

const { t } = useI18n()
const route = useRoute()
const project = useProject()
const auth = useAuth()
onMounted(() => project.ensureLoaded())

const { data, loading, error, reload } = useAsyncPage(async () => {
  const projectId = project.projectId || 0
  const [bases, status, discovered, scv] = await Promise.all([
    projectId
      ? listKBBases(projectId).catch(() => ({ data: [] as KBBase[] }))
      : Promise.resolve({ data: [] as KBBase[] }),
    projectId
      ? getKBStatus(projectId).catch(() => ({ data: { statuses: [] as KBStatusView[], interval_minutes: 5 } }))
      : Promise.resolve({ data: { statuses: [] as KBStatusView[], interval_minutes: 5 } }),
    discoverKBs().catch(() => ({ data: { candidates: [] as KBDiscoverCandidate[] } })),
    listSCVRepos().catch(() => ({ data: null as SCVResponse | null })),
  ])
  return {
    bases: bases.data || [],
    statuses: status.data?.statuses || [],
    interval: status.data?.interval_minutes || 5,
    candidates: discovered.data?.candidates || [],
    scv: scv.data,
  }
}, { watchDeps: () => project.projectId })

const canKbWrite = computed(() => auth.can('kb:write'))
const canAddKB = computed(() => auth.can('kb:add') || auth.can('material:write'))
const canRemoveKB = computed(() => auth.can('material:write'))
const writeDeniedText = rbacDeniedText(['kb:write'])
const addDeniedText = rbacDeniedText(['kb:add', 'material:write'])
const removeDeniedText = rbacDeniedText(['material:write'])

const kbBases = computed(() => data.value?.bases || [])
const isDocsBase = (b: KBBase) => b.kind === 'docs' || b.id < 0
const baseRows = computed(() => {
  const docs = kbBases.value.filter(isDocsBase)
  return [...kbBases.value.filter((b) => !isDocsBase(b)), ...docs]
})

const evidenceKb = computed(() => String(route.query.kb || ''))
const evidencePath = computed(() => String(route.query.path || ''))
const evidenceBase = ref<KBBase | null>(null)
const evidenceOpen = ref(false)
watch(
  [data, evidenceKb, evidencePath],
  () => {
    const kb = evidenceKb.value
    if (!kb || !evidencePath.value) {
      evidenceBase.value = null
      evidenceOpen.value = false
      return
    }
    const base = baseRows.value.find((b) =>
      (kb === 'docs' && isDocsBase(b)) || kb === `base-${b.id}` || b.name === kb,
    )
    if (!base) return
    evidenceBase.value = base
    evidenceOpen.value = true
  },
  { immediate: true },
)

const kbStatuses = computed(() => data.value?.statuses || [])
const discovered = computed(() => data.value?.candidates || [])
const scvAnalysis = computed(() => {
  const out: string[] = []
  for (const source of data.value?.scv?.sources || []) {
    if (source.analysis && !out.includes(source.analysis)) out.push(source.analysis)
  }
  return out
})

const emptyStatus = (): KBStatusView => ({
  kb: '', status: 'not_built', chunks: 0, built_at: '', changed_files: 0, hash_mismatch: false,
})
const statusOf = (baseId: number): KBStatusView =>
  kbStatuses.value.find((s) => s.kb === `base-${baseId}`) || emptyStatus()
const statusFor = (b: KBBase): KBStatusView =>
  isDocsBase(b)
    ? kbStatuses.value.find((s) => s.kb === 'docs') || { ...emptyStatus(), kb: 'docs', status: b.status || 'not_built' }
    : statusOf(b.id)
const countByStatus = (status: string) => kbStatuses.value.filter((s) => s.status === status).length
const statusKey = (status: string) => `kb.status.${({
  not_built: 'notBuilt', has_updates: 'hasUpdates', needs_rebuild: 'needsRebuild',
}[status] || status)}`
const statusHint = (status: string) => t(`kb.status.hint${({
  not_built: 'NotBuilt', building: 'Building', updating: 'Updating', ready: 'Ready',
  has_updates: 'HasUpdates', needs_rebuild: 'NeedsRebuild', failed: 'Failed',
}[status] || 'NotBuilt')}`)
const statusBadgeClass = (status: string) => ({
  ready: 'badge-success', has_updates: 'badge-warning', needs_rebuild: 'badge-warning',
  failed: 'badge-error', building: 'badge-info', updating: 'badge-info',
}[status] || 'badge-ghost')
const formatTime = (value: string) => (value ? new Date(value).toLocaleString() : '—')

const kbBusy = ref<number | null>(null)
const statusBusy = ref(false)
const scheduleMinutes = ref(5)
watch(
  () => data.value?.interval,
  (minutes) => { if (minutes) scheduleMinutes.value = minutes },
  { immediate: true },
)
const adding = ref(false)
const creating = ref(false)
const newKbRoot = ref('')
const newKbName = ref('')
const newStandaloneName = ref('')

async function addBase(root: string, name: string, origin: string) {
  const projectId = project.projectId
  if (!projectId || !canAddKB.value || adding.value) return
  adding.value = true
  try {
    await api.post('/kb/bases', { project_id: projectId, name, root, origin })
    toast(t('kb.add.addedToast', { name }), 'success')
    await reload()
  } catch {
    // Interceptor already toasted
  } finally {
    adding.value = false
  }
}

async function createStandaloneBase() {
  const projectId = project.projectId
  const name = newStandaloneName.value
  if (!name) {
    toast(t('kb.add.errName'), 'error')
    return
  }
  if (!projectId || !canAddKB.value || creating.value) return
  creating.value = true
  try {
    await createKBBase(projectId, name)
    toast(t('kb.add.standaloneAddedToast', { name }), 'success')
    newStandaloneName.value = ''
    await reload()
  } catch {
    // Interceptor already toasted
  } finally {
    creating.value = false
  }
}

function addLocalBase() {
  if (!newKbRoot.value) {
    toast(t('kb.add.errPath'), 'error')
    return
  }
  if (!newKbName.value) {
    toast(t('kb.add.errName'), 'error')
    return
  }
  void addBase(newKbRoot.value, newKbName.value, 'manual').then(() => {
    newKbRoot.value = ''
    newKbName.value = ''
  })
}

async function doIndex(b: KBBase) {
  if (kbBusy.value !== null || !canKbWrite.value) return
  kbBusy.value = b.id
  try {
    await indexKB(project.projectId, b.id)
    toast(t('kb.manage.indexToast', { name: b.name }), 'success')
    await reload()
  } catch {
    // Interceptor already toasted
  } finally {
    kbBusy.value = null
  }
}

async function doSync() {
  if (kbBusy.value !== null || !canKbWrite.value) return
  kbBusy.value = -1
  try {
    await syncKB(project.projectId)
    await reload()
  } catch {
    // Interceptor already toasted
  } finally {
    kbBusy.value = null
  }
}

async function doSaveSchedule() {
  if (statusBusy.value || !canKbWrite.value) return
  const minutes = Number(scheduleMinutes.value)
  if (!Number.isInteger(minutes) || minutes <= 0) {
    toast(t('kb.manage.errSchedule'), 'error')
    return
  }
  statusBusy.value = true
  try {
    await setKBSchedule(project.projectId, minutes)
    toast(t('kb.manage.scheduleToast'), 'success')
    await reload()
  } catch {
    // Interceptor already toasted
  } finally {
    statusBusy.value = false
  }
}

async function doVerify() {
  if (statusBusy.value || !canKbWrite.value) return
  statusBusy.value = true
  try {
    const { data: result } = await verifyKB(project.projectId)
    if (data.value && result?.statuses) data.value = { ...data.value, statuses: result.statuses }
    toast(t('kb.manage.verifyToast'), 'success')
  } catch {
    // Interceptor already toasted
  } finally {
    statusBusy.value = false
  }
}

async function doMaterialize() {
  if (statusBusy.value || !canKbWrite.value) return
  statusBusy.value = true
  try {
    const { data: result } = await materializeKB(project.projectId)
    toast(t('kb.manage.materializeToast', { features: result?.features ?? 0, files: result?.files ?? 0 }), 'success')
  } catch {
    // Interceptor already toasted
  } finally {
    statusBusy.value = false
  }
}

async function doRebuild(b: KBBase) {
  if (kbBusy.value !== null || !canKbWrite.value) return
  if (!(await confirmDialog(t('kb.manage.rebuildConfirm', { name: b.name }), t('kb.manage.title'), {
    confirmText: t('kb.manage.rebuild'), tone: 'danger',
  }))) return
  kbBusy.value = b.id
  try {
    await rebuildKB(project.projectId, b.id)
    toast(t('kb.manage.rebuildToast', { name: b.name }), 'success')
    await reload()
  } catch {
    // Interceptor already toasted
  } finally {
    kbBusy.value = null
  }
}

async function doRemove(b: KBBase) {
  if (kbBusy.value !== null || !canRemoveKB.value) return
  if (!(await confirmDialog(t('kb.manage.removeConfirm', { name: b.name }), t('kb.manage.title'), {
    confirmText: t('kb.manage.remove'), tone: 'danger',
  }))) return
  kbBusy.value = b.id
  try {
    await removeKBBase(b.id)
    toast(t('kb.manage.removeToast', { name: b.name }), 'success')
    await reload()
  } catch {
    // Interceptor already toasted
  } finally {
    kbBusy.value = null
  }
}

const detailOpen = ref(false)
const detailBase = ref<KBBase | null>(null)
function openDetail(b: KBBase) {
  detailBase.value = b
  detailOpen.value = true
}
const detailStatus = computed(() => (detailBase.value ? statusFor(detailBase.value) : emptyStatus()))
</script>
