<template>
  <!-- Scan import (RepoScan P0): phase A enter a directory path → phase B preview with checkboxes → each entry reuses
       POST /repos to register (post-registration auto perception runs asynchronously on the backend). Two light phases, no step indicator. -->
  <AppModal :open="open" :title="t('scan.title')" max-w="max-w-3xl" @close="$emit('close')">
    <!-- Phase A: path input + owning project -->
    <div v-if="stage === 'input'" class="flex flex-col gap-3">
      <p class="text-xs text-base-content/40 -mt-2">
        {{ t('scan.desc') }}
      </p>
      <fieldset class="fieldset">
        <legend class="fieldset-legend">{{ t('scan.pathLabel') }}<span class="text-error" aria-hidden="true">*</span></legend>
        <div class="join w-full">
          <input
            v-model="path"
            class="input input-bordered join-item w-full"
            :placeholder="t('scan.pathPh')"
            :class="{ 'input-error': pathErr }"
            :aria-invalid="!!pathErr"
            :aria-describedby="pathErr ? 'err-scan-path' : undefined"
            @keydown.enter="scan"
          />
          <button class="btn join-item" :disabled="scanRunning" @click="browseDlg = true">{{ t('scan.browse') }}</button>
        </div>
        <p v-if="pathErr" id="err-scan-path" class="text-xs text-error mt-1" role="alert">{{ pathErr }}</p>
        <label class="label cursor-pointer justify-start gap-2 py-1">
          <input v-model="recursive" type="checkbox" class="checkbox checkbox-sm" :disabled="scanRunning" />
          <span class="text-sm">{{ t('scan.recursive') }}</span>
        </label>
      </fieldset>
      <fieldset class="fieldset">
        <legend class="fieldset-legend">{{ t('scan.project') }}</legend>
        <select v-model="projectId" class="select select-bordered w-full">
          <option :value="0">{{ t('scan.noProject') }}</option>
          <option v-for="p in projects" :key="p.id" :value="p.id">{{ p.name }}</option>
        </select>
      </fieldset>
    </div>

    <!-- Phase B: results preview -->
    <div v-else>
      <p class="text-xs text-base-content/50 mb-2">
        {{ t('scan.summary', { root, found: items.length, selected: selectedCount }) }}
        <span v-if="scanHint" class="ml-2 text-base-content/40">{{ scanHint }}</span>
      </p>
      <div v-if="!items.length" class="text-sm text-base-content/40 py-6 text-center">{{ t('scan.empty') }}</div>
      <div v-else class="max-h-[55vh] overflow-y-auto table-card-rows">
        <table class="table table-zebra table-sm">
          <thead>
            <tr>
              <th class="w-8"></th>
              <th>{{ t('scan.colName') }}</th>
              <th>{{ t('scan.colRemote') }}</th>
              <th>{{ t('scan.colBranch') }}</th>
              <th>{{ t('scan.colStatus') }}</th>
              <th v-if="hasResult"></th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="(it, i) in items" :key="it.path" :class="{ 'opacity-60': it.registered || it.duplicate }">
              <td>
                <input
                  type="checkbox"
                  class="checkbox checkbox-sm"
                  :checked="picked[i]"
                  :disabled="it.registered || it.duplicate || it._done || importing"
                  :title="it.registered ? t('scan.registeredTitle') : undefined"
                  @change="toggle(i)"
                />
              </td>
              <td>
                <input
                  v-if="!it.registered && !it.duplicate"
                  v-model="it.name"
                  class="input input-bordered input-sm w-36"
                  :class="{ 'input-warning': it.name_conflict }"
                  :title="it.name_conflict ? t('scan.nameConflictTitle') : t('scan.nameTitle')"
                />
                <template v-else>{{ it.name }}</template>
              </td>
              <td class="max-w-56">
                <div class="text-xs truncate" :title="it.remote_url || it.path">{{ it.remote_url || it.path }}</div>
                <div v-if="it.remote_url" class="text-xs text-base-content/40 truncate" :title="it.path">{{ it.path }}</div>
              </td>
              <td class="text-xs whitespace-nowrap">{{ it.branch ? `${it.branch} · ${it.head.slice(0, 8)}` : '—' }}</td>
              <td class="whitespace-nowrap">
                <span v-if="it.registered" class="badge badge-ghost badge-sm">{{ scanRowStatusName('registered') }}</span>
                <span v-else-if="it.duplicate" class="badge badge-ghost badge-sm">{{ scanRowStatusName('duplicate') }}</span>
                <span v-else class="badge badge-success badge-sm">{{ scanRowStatusName('fresh') }}</span>
                <span v-if="it.is_root" class="badge badge-info badge-sm ml-1">{{ scanRowStatusName('root') }}</span>
                <span v-if="it.stack" class="badge badge-ghost badge-sm ml-1">{{ it.stack }}</span>
                <span
                  v-if="!it.has_git && !it.registered && !it.duplicate"
                  class="badge badge-warning badge-sm ml-1"
                  :title="t('scan.noGitTitle')"
                >{{ scanRowStatusName('noGit') }}</span>
                <span
                  v-else-if="!it.remote_url && !it.registered && !it.duplicate"
                  class="badge badge-warning badge-sm ml-1"
                  :title="t('scan.noRemoteTitle')"
                >{{ scanRowStatusName('noRemote') }}</span>
              </td>
              <td v-if="hasResult" class="text-xs whitespace-nowrap">
                <span v-if="it._done" class="text-success">{{ t('scan.done') }}</span>
                <span v-else-if="it._err" class="text-error" :title="it._err">{{ t('scan.failed') }}</span>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>

    <!-- Directory browsing (Browse): pick a directory from the server's perspective -->
    <FolderPicker :open="browseDlg" :initial="path" @close="browseDlg = false" @pick="path = $event" />

    <div class="modal-action">
      <template v-if="stage === 'input'">
        <button class="btn" @click="$emit('close')">{{ t('common.cancel') }}</button>
        <button class="btn btn-primary" :disabled="scanRunning || !path.trim()" @click="scan">
          <span v-if="scanRunning" class="loading loading-spinner loading-sm"></span>{{ t('scan.start') }}
        </button>
      </template>
      <template v-else>
        <button class="btn" :disabled="importing" @click="stage = 'input'">{{ t('scan.back') }}</button>
        <button class="btn" :disabled="importing" @click="toggleAll">{{ t('scan.selectAll') }}</button>
        <button class="btn btn-primary" :disabled="importing || selectedCount === 0" @click="importSelected">
          <span v-if="importing" class="loading loading-spinner loading-sm"></span>
          {{ importing ? t('scan.importingBtn', { done: progress, total: selectedTotalAtStart }) : t('scan.importBtn', { count: selectedCount }) }}
        </button>
      </template>
    </div>
  </AppModal>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, errMsg } from '../api/http'
import { toast } from './feedback'
import AppModal from './AppModal.vue'
import FolderPicker from './FolderPicker.vue'
import { useLongTask } from './useLongTask'
import { scanRowStatusName } from './labels'

const { t } = useI18n()

const props = defineProps<{
  open: boolean
  projects: { id: number; name: string }[]
  defaultProjectId: number | null
}>()
const emit = defineEmits<{ close: []; imported: [count: number] }>()

// Remember the last scan path (frequent repeat-scan scenario)
const PATH_KEY = 'sentia.scanPath'
const stage = ref<'input' | 'preview'>('input')
const path = ref('')
const recursive = ref(false)
const pathErr = ref('')
const projectId = ref<number | null>(null)
const root = ref('')
const items = ref<any[]>([])
const picked = ref<boolean[]>([])
const importing = ref(false)
const browseDlg = ref(false)
const progress = ref(0)
const selectedTotalAtStart = ref(0)

const selectedCount = computed(() => picked.value.filter(Boolean).length)
const hasResult = computed(() => items.value.some((it) => it._done || it._err))

const { run: runScan, running: scanRunning, hint: scanHint } = useLongTask(async () => {
  pathErr.value = ''
  try {
    const { data } = await api.post('/repos/scan-disk', { path: path.value, recursive: recursive.value }, { _silent: true })
    root.value = data.root
    items.value = (data.items || []).map((it: any) => ({ ...it, _done: false, _err: '' }))
    picked.value = items.value.map((it: any) => !it.registered && !it.duplicate)
    localStorage.setItem(PATH_KEY, path.value)
    stage.value = 'preview'
  } catch (e) {
    pathErr.value = errMsg(e)
  }
}, { label: t('scan.taskLabel') })

async function scan() {
  if (!path.value.trim() || scanRunning.value) return
  await runScan()
}

function toggle(i: number) {
  if (items.value[i].registered || items.value[i].duplicate || items.value[i]._done) return
  picked.value[i] = !picked.value[i]
}

function toggleAll() {
  const idx = items.value.map((it, i) => ({ it, i })).filter(({ it }) => !it.registered && !it.duplicate && !it._done)
  const all = idx.length > 0 && idx.every(({ i }) => picked.value[i])
  idx.forEach(({ i }) => (picked.value[i] = !all))
}

// Each entry reuses POST /repos: post-registration auto perception runs asynchronously on the backend; partial failures stay on the preview page marked as errors, no rollback
async function importSelected() {
  if (importing.value || selectedCount.value === 0) return
  importing.value = true
  progress.value = 0
  selectedTotalAtStart.value = selectedCount.value
  let ok = 0
  for (let i = 0; i < items.value.length; i++) {
    if (!picked.value[i] || items.value[i]._done) continue
    const it = items.value[i]
    try {
      await api.post(
        '/repos',
        { project_id: projectId.value || 0, name: it.name, url: it.remote_url || it.path, default_branch: it.branch || 'main' },
        { _silent: true },
      )
      it._done = true
      picked.value[i] = false
      ok++
    } catch (e) {
      it._err = errMsg(e)
    }
    progress.value++
  }
  importing.value = false
  if (ok) {
    toast(t('scan.toast', { count: ok }), 'success')
    emit('imported', ok)
  }
  if (!items.value.some((it) => it._err)) emit('close')
}

watch(
  () => props.open,
  (open) => {
    if (!open) return
    stage.value = 'input'
    pathErr.value = ''
    items.value = []
    picked.value = []
    path.value = localStorage.getItem(PATH_KEY) || ''
    projectId.value = props.defaultProjectId || props.projects[0]?.id || 0
  },
  { immediate: true },
)
</script>
