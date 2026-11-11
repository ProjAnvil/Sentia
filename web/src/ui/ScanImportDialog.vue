<template>
  <!-- Scan import (RepoScan P0): phase A enter a directory path → phase B preview with checkboxes → each entry reuses
       POST /repos to register (post-registration auto perception runs asynchronously on the backend). Two light phases, no step indicator. -->
  <AppModal :open="open" title="扫描接入代码库" max-w="max-w-3xl" @close="$emit('close')">
    <!-- Phase A: path input + owning project -->
    <div v-if="stage === 'input'" class="space-y-3">
      <p class="text-xs text-base-content/40 -mt-2">
        给定本地目录，探查目录本身或其一级子目录中的 git 仓库，勾选后批量接入。路径以 Sentia 服务端视角为准，支持 ~。
      </p>
      <fieldset class="fieldset">
        <legend class="fieldset-legend">目录路径<span class="text-error" aria-hidden="true">*</span></legend>
        <div class="join w-full">
          <input
            v-model="path"
            class="input input-bordered join-item w-full"
            placeholder="如 ~/projects 或 /Users/you/code"
            :class="{ 'input-error': pathErr }"
            :aria-invalid="!!pathErr"
            :aria-describedby="pathErr ? 'err-scan-path' : undefined"
            @keydown.enter="scan"
          />
          <button class="btn join-item" :disabled="scanRunning" @click="browseDlg = true">浏览</button>
        </div>
        <p v-if="pathErr" id="err-scan-path" class="text-xs text-error mt-1" role="alert">{{ pathErr }}</p>
        <label class="label cursor-pointer justify-start gap-2 py-1">
          <input v-model="recursive" type="checkbox" class="checkbox checkbox-sm" :disabled="scanRunning" />
          <span class="text-sm">包含子目录（递归，最多 3 层；已识别的项目不再下钻，跳过 node_modules 等）</span>
        </label>
      </fieldset>
      <fieldset class="fieldset">
        <legend class="fieldset-legend">归属项目</legend>
        <select v-model="projectId" class="select select-bordered w-full">
          <option :value="0">暂不关联（接入后补挂）</option>
          <option v-for="p in projects" :key="p.id" :value="p.id">{{ p.name }}</option>
        </select>
      </fieldset>
    </div>

    <!-- Phase B: results preview -->
    <div v-else>
      <p class="text-xs text-base-content/50 mb-2">
        {{ root }} · 发现 {{ items.length }} 个仓库，已选 {{ selectedCount }} 个可接入
        <span v-if="scanHint" class="ml-2 text-base-content/40">{{ scanHint }}</span>
      </p>
      <div v-if="!items.length" class="text-sm text-base-content/40 py-6 text-center">该目录下未发现 git 仓库，请确认路径</div>
      <div v-else class="max-h-[55vh] overflow-y-auto">
        <table class="table table-zebra table-sm">
          <thead>
            <tr>
              <th class="w-8"></th>
              <th>名称</th>
              <th>远程 / 路径</th>
              <th>分支 · HEAD</th>
              <th>状态</th>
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
                  :title="it.registered ? '已在代码库列表中' : undefined"
                  @change="toggle(i)"
                />
              </td>
              <td>
                <input
                  v-if="!it.registered && !it.duplicate"
                  v-model="it.name"
                  class="input input-bordered input-sm w-36"
                  :class="{ 'input-warning': it.name_conflict }"
                  :title="it.name_conflict ? '与已注册代码库同名，可修改名称后接入' : '接入名称，可直接修改'"
                />
                <template v-else>{{ it.name }}</template>
              </td>
              <td class="max-w-56">
                <div class="text-xs truncate" :title="it.remote_url || it.path">{{ it.remote_url || it.path }}</div>
                <div v-if="it.remote_url" class="text-xs text-base-content/40 truncate" :title="it.path">{{ it.path }}</div>
              </td>
              <td class="text-xs whitespace-nowrap">{{ it.branch ? `${it.branch} · ${it.head.slice(0, 8)}` : '—' }}</td>
              <td class="whitespace-nowrap">
                <span v-if="it.registered" class="badge badge-ghost badge-sm">{{ scanRowStatusNames.registered }}</span>
                <span v-else-if="it.duplicate" class="badge badge-ghost badge-sm">{{ scanRowStatusNames.duplicate }}</span>
                <span v-else class="badge badge-success badge-sm">{{ scanRowStatusNames.fresh }}</span>
                <span v-if="it.is_root" class="badge badge-info badge-sm ml-1">{{ scanRowStatusNames.root }}</span>
                <span v-if="it.stack" class="badge badge-ghost badge-sm ml-1">{{ it.stack }}</span>
                <span
                  v-if="!it.has_git && !it.registered && !it.duplicate"
                  class="badge badge-warning badge-sm ml-1"
                  title="凭构建标志识别（非 git 仓库）：可接入做物料感知，agent 流水线（worktree/推送）不可用"
                >{{ scanRowStatusNames.noGit }}</span>
                <span
                  v-else-if="!it.remote_url && !it.registered && !it.duplicate"
                  class="badge badge-warning badge-sm ml-1"
                  title="无远程地址：按本地路径接入，agent 执行不推送远端"
                >{{ scanRowStatusNames.noRemote }}</span>
              </td>
              <td v-if="hasResult" class="text-xs whitespace-nowrap">
                <span v-if="it._done" class="text-success">已接入</span>
                <span v-else-if="it._err" class="text-error" :title="it._err">失败</span>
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
        <button class="btn" @click="$emit('close')">取消</button>
        <button class="btn btn-primary" :disabled="scanRunning || !path.trim()" @click="scan">
          <span v-if="scanRunning" class="loading loading-spinner loading-sm"></span>开始扫描
        </button>
      </template>
      <template v-else>
        <button class="btn" :disabled="importing" @click="stage = 'input'">返回</button>
        <button class="btn" :disabled="importing" @click="toggleAll">全选新发现</button>
        <button class="btn btn-primary" :disabled="importing || selectedCount === 0" @click="importSelected">
          <span v-if="importing" class="loading loading-spinner loading-sm"></span>
          {{ importing ? `接入中（${progress}/${selectedTotalAtStart}）` : `接入所选（${selectedCount}）` }}
        </button>
      </template>
    </div>
  </AppModal>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { api, errMsg } from '../api/http'
import { toast } from './feedback'
import AppModal from './AppModal.vue'
import FolderPicker from './FolderPicker.vue'
import { useLongTask } from './useLongTask'
import { scanRowStatusNames } from './labels'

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
}, { label: '扫描' })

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
    toast(`已接入 ${ok} 个代码库，感知索引后台进行中`, 'success')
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
