<template>
  <div>
    <!-- Live banner: contents keep changing while the agent codes -->
    <div
      v-if="isLive && files.length"
      role="status"
      class="text-xs text-info bg-info/10 rounded px-3 py-2 mb-2"
    >{{ t('pd.fileLiveBanner') }}</div>

    <div class="grid grid-cols-12 gap-3">
      <!-- Left: file list (live growth while coding; authoritative stat once terminal) -->
      <div class="rounded border border-base-200 bg-base-100 min-w-0 col-span-12 lg:col-span-3" role="listbox" :aria-label="t('pd.tabFiles')">
        <div class="px-3 py-2 border-b border-base-200 text-xs text-base-content/50 flex items-center gap-2">
          {{ live ? t('pd.filesLive') : t('pd.filesFinal', { n: files.length }) }}
          <span v-if="live" class="loading loading-spinner loading-xs ml-auto"></span>
        </div>
        <div class="max-h-[30rem] overflow-y-auto p-1">
          <button
            v-for="f in files"
            :key="f.path"
            role="option"
            :aria-selected="selected === f.path"
            class="w-full text-left rounded px-2 py-2 flex items-center gap-2"
            :class="selected === f.path ? 'bg-primary/10' : 'hover:bg-base-200/50'"
            :title="f.path"
            @click="select(f.path)"
          >
            <span
              class="badge badge-xs badge-ghost font-mono shrink-0"
              :class="statusOf(f.path) === 'A' ? 'text-success' : statusOf(f.path) === 'D' ? 'text-error' : 'text-warning'"
              :aria-label="statusName(f.path)"
            >{{ statusOf(f.path) }}</span>
            <span class="flex-1 min-w-0 truncate font-mono text-xs">{{ f.path }}</span>
            <span v-if="writingPath === f.path" class="loading loading-spinner loading-xs shrink-0" :title="t('pd.fileWriting')"></span>
            <span v-else class="text-xs shrink-0 whitespace-nowrap">
              <span class="text-success">+{{ f.add }}</span> <span class="text-error">−{{ f.del }}</span>
            </span>
          </button>
          <p v-if="!files.length" class="text-xs text-base-content/40 text-center py-8">{{ t('pd.fileEmptyList') }}</p>
        </div>
      </div>

      <!-- Right: per-file viewer (diff / new / old) -->
      <div class="rounded border border-base-200 bg-base-100 min-w-0 col-span-12 lg:col-span-9 flex flex-col">
        <div class="px-3 py-2 border-b border-base-200 flex items-center gap-2 flex-wrap">
          <span class="font-mono text-xs truncate flex-1 min-w-0" :title="selected">{{ selected || '—' }}</span>
          <div v-if="body && !body.unavailable && !body.binary" class="flex items-center gap-2">
            <div class="join">
              <button
                v-for="m in (['diff', 'new', 'old'] as const)"
                :key="m"
                class="btn btn-xs join-item"
                :class="view === m ? 'btn-primary' : 'btn-ghost'"
                :disabled="m === 'new' && body.status === 'D' || m === 'old' && body.status === 'A'"
                @click="view = m"
              >{{ t(`pd.fileView${VIEW_LABEL[m]}`) }}</button>
            </div>
            <!-- Monaco diff editor is the default; the button falls back to the
                 lightweight line diff for quick scanning or slow connections. -->
            <button
              class="btn btn-xs"
              :class="immersive ? 'btn-secondary' : 'btn-ghost'"
              :aria-pressed="immersive"
              :title="immersive ? t('pd.fileTextDiffTitle') : t('pd.fileImmersiveTitle')"
              @click="immersive = !immersive"
            >{{ immersive ? t('pd.fileTextDiff') : t('pd.fileImmersive') }}</button>
          </div>
        </div>
        <div class="p-3 flex-1 overflow-auto">
          <p v-if="!selected" class="text-sm text-base-content/40 py-12 text-center">{{ t('pd.filePickHint') }}</p>
          <div v-else-if="loading" class="flex flex-col gap-2">
            <div v-for="i in 8" :key="i" class="skeleton h-5 w-full"></div>
          </div>
          <template v-else-if="body">
            <div v-if="body.unavailable" role="status" class="alert py-3 text-sm">
              <span>{{ t('pd.fileGone') }}</span>
            </div>
            <div v-else-if="body.binary" role="status" class="alert py-3 text-sm">
              <span>{{ t('pd.fileBinary') }}</span>
            </div>
            <template v-else>
              <div v-if="body.truncated" class="text-xs text-warning mb-2">{{ t('pd.fileTruncated') }}</div>
              <MonacoView
                v-if="immersive"
                :mode="view === 'diff' ? 'diff' : 'code'"
                :old="body.old"
                :new="body.new"
                :value="view === 'new' ? body.new : body.old"
                :language="monacoLangOf(selected)"
              />
              <DiffView v-else :lines="lines" />
            </template>
          </template>
          <div v-else-if="loadError" role="alert" class="alert alert-error py-3 text-sm">
            <span>{{ t('pd.fileLoadFailed') }}</span>
            <button class="btn btn-xs" @click="loadBody">{{ t('sysreq.retry') }}</button>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
// FileWorkbench (2026-11-22): the implementation workbench's file tab — left live list
// (GET /pipelines/:id/files: worktree numstat while the worktree lives, persisted
// diff_stat after archival), right per-file viewer (GET /pipelines/:id/file → old/new
// content, client-side line diff via ui/diff). ?file=<path> rides the URL so a single
// file's diff is shareable; selection restores on deep link. While the pipeline is live
// the list refreshes on a 5s poll of its own (parent polling covers status/logs).
import { computed, defineAsyncComponent, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { pipelineFiles, pipelineFile, type PipelineFile, type PipelineFileBody } from '../../api/pipelines'
import { usePolling } from '../../ui/usePolling'
import DiffView from '../../ui/DiffView.vue'
import { lineDiff, type DiffLine } from '../../ui/diff'
import { monacoLangOf } from '../../ui/monacoLang'

// Lazy: the Monaco chunk (~2-3MB) loads only when immersive mode is first flipped on.
const MonacoView = defineAsyncComponent(() => import('../../ui/MonacoView.vue'))

const props = defineProps<{
  pid: number
  status: string
  /** latest Write/Edit target from the agent event stream ('' = none) — the "writing now" row */
  writingPath?: string
}>()

const { t } = useI18n()
const route = useRoute()
const router = useRouter()

const LIVE = ['queued', 'dispatching', 'coding', 'testing', 'reporting', 'paused']
const isLive = computed(() => LIVE.includes(props.status))

const files = ref<PipelineFile[]>([])
const live = ref(false)
const selected = ref('')
const body = ref<PipelineFileBody | null>(null)
const loading = ref(false)
const loadError = ref(false)
const view = ref<'diff' | 'new' | 'old'>('diff')
const immersive = ref(true)

const VIEW_LABEL = { diff: 'Diff', new: 'New', old: 'Old' } as const

// A/M/D per file: derived lazily from the loaded body (files list itself has no status
// column — numstat can't tell adds from rewrites); unknown until opened → treat as M
const openedStatus = ref<Record<string, string>>({})
const statusOf = (path: string) => openedStatus.value[path] || 'M'
const statusName = (path: string) =>
  ({ A: t('pd.fileStatusA'), M: t('pd.fileStatusM'), D: t('pd.fileStatusD') } as Record<string, string>)[statusOf(path)] || statusOf(path)

// ---------- list load + live poll ----------
async function loadFiles() {
  try {
    const { data } = await pipelineFiles(props.pid, true)
    files.value = (data?.files || []) as PipelineFile[]
    live.value = !!data?.live
    // drop a selection that disappeared (e.g. reverted mid-run)
    if (selected.value && !files.value.some((f) => f.path === selected.value)) selected.value = ''
    return true
  } catch {
    return false
  }
}

const polling = usePolling(async () => {
  const ok = await loadFiles()
  if (!ok) throw new Error('files poll failed')
  if (!isLive.value) polling.stop()
}, { interval: 5000 })

// ---------- selection + ?file= sync ----------
function syncFileQuery(v: string) {
  const rest: Record<string, string> = { ...route.query as Record<string, string> }
  if (v) rest.file = v
  else delete rest.file
  Promise.resolve(router.replace({ query: rest })).catch(() => {})
}

function select(path: string) {
  selected.value = path
  view.value = 'diff'
  syncFileQuery(path)
  void loadBody()
}

async function loadBody() {
  if (!selected.value) return
  loading.value = true
  loadError.value = false
  body.value = null
  try {
    const { data } = await pipelineFile(props.pid, selected.value, true)
    body.value = data as PipelineFileBody
    if (body.value?.status) openedStatus.value[selected.value] = body.value.status
  } catch {
    loadError.value = true
  } finally {
    loading.value = false
  }
}

const lines = computed<DiffLine[]>(() => {
  const b = body.value
  if (!b || b.binary || b.unavailable) return []
  if (view.value === 'new') {
    return b.new.split('\n').map((text, i) => ({ type: 'ctx' as const, text, newNo: i + 1 }))
  }
  if (view.value === 'old') {
    return b.old.split('\n').map((text, i) => ({ type: 'ctx' as const, text, oldNo: i + 1 }))
  }
  return lineDiff(b.old, b.new)
})

// live runs: refresh the open file's contents on each poll tick so the diff grows
watch(files, () => {
  if (selected.value && isLive.value) void loadBody()
})

onMounted(async () => {
  await loadFiles()
  if (isLive.value) polling.start()
  // deep link ?file=<path> — restore once the list confirms the file exists
  const q = String(Array.isArray(route.query.file) ? route.query.file[0] : route.query.file || '')
  if (q && files.value.some((f) => f.path === q)) select(q)
})

defineExpose({ refresh: loadFiles })
</script>
