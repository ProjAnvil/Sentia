<template>
  <!-- Code-browsing drawer (Task 4A): daisyUI modal-end right drawer — left file tree (built from the
       flat repo_files listing, collapsible directories, per-type file icons), right read-only Monaco
       editor with syntax highlighting (lazy chunk, Shiki fallback on load failure).
       open/close reuses AppModal's "single source of truth" pattern: @cancel blocks the native close and emits instead. -->
  <!-- inline=true renders the same tree + viewer as a page panel (no modal, no backdrop). -->
  <dialog
    ref="dlg"
    :open="inline || undefined"
    :class="inline
      ? 'relative w-full h-full max-w-none m-0 p-0 flex flex-col overflow-hidden rounded-box border border-base-200 bg-base-100 text-base-content'
      : 'modal modal-end'"
    :aria-label="t('repoBrowser.browse')"
    @cancel.prevent="emit('close')"
  >
    <div :class="inline ? 'w-full h-full p-0 flex flex-col overflow-hidden' : 'modal-box w-[min(72rem,94vw)] p-0 flex flex-col overflow-hidden'">
      <header v-if="!inline" class="h-12 px-4 flex items-center justify-between border-b border-base-200 shrink-0">
        <h3 class="font-bold truncate">{{ repoName }} · {{ t('repoBrowser.browse') }}</h3>
        <button class="btn btn-ghost btn-sm shrink-0" @click="emit('close')">{{ t('repoBrowser.close') }}</button>
      </header>
      <div class="flex flex-1 min-h-0">
        <!-- Left: file tree -->
        <aside class="w-60 shrink-0 border-r border-base-200 overflow-y-auto p-2" :aria-label="t('repoBrowser.fileTree')">
          <div v-if="listLoading" class="py-8 text-center"><span class="loading loading-spinner"></span></div>
          <div v-else-if="listErr" class="text-sm text-error p-2">
            {{ t('repoBrowser.loadFailed') }}
            <p class="text-xs opacity-70 mt-1">{{ listErr }}</p>
          </div>
          <template v-else-if="files.length">
            <p class="px-2 pb-1 text-xs text-base-content/40">{{ t('repoBrowser.fileCount', { n: files.length }) }}</p>
            <ul class="menu p-0 gap-0.5 text-sm">
              <li v-for="n in visibleNodes" :key="n.path">
                <button
                  class="min-h-8 py-1 w-full justify-start"
                  :class="{ active: !n.dir && n.path === file?.path }"
                  :style="{ paddingLeft: n.depth * 12 + 8 + 'px' }"
                  :title="n.path"
                  :aria-expanded="n.dir ? (expanded.has(n.path) ? 'true' : 'false') : undefined"
                  :aria-current="!n.dir && n.path === file?.path ? 'true' : undefined"
                  @click="n.dir ? toggle(n.path) : openFile(n.path)"
                >
                  <span v-if="n.dir" class="text-[10px] opacity-60 w-3 shrink-0" aria-hidden="true">{{ expanded.has(n.path) ? '▾' : '▸' }}</span>
                  <span v-else class="w-3 shrink-0" aria-hidden="true"></span>
                  <FileIcon :path="n.path" :dir="n.dir" :open="expanded.has(n.path)" :size="15" />
                  <span class="truncate">{{ n.name }}</span>
                </button>
              </li>
            </ul>
          </template>
          <div v-else class="text-sm text-base-content/50 p-2">{{ t('repoBrowser.empty') }}</div>
        </aside>

         <!-- Right: code content -->
        <section class="flex-1 min-w-0 flex flex-col">
          <div v-if="fileLoading" class="flex-1 grid place-items-center">
            <span class="loading loading-spinner"></span>
          </div>
          <div v-else-if="fileErr" class="m-3 alert alert-error text-sm py-2" role="alert">{{ fileErr }}</div>
          <template v-else-if="file">
            <div class="h-10 px-4 flex items-center gap-3 border-b border-base-200 shrink-0 text-xs text-base-content/60">
              <span class="truncate font-mono" :title="file.path">{{ file.path }}</span>
              <span v-if="revealLine" class="badge badge-sm badge-outline shrink-0" :title="t('repoBrowser.jumpLineHint')">
                {{ t('repoBrowser.jumpLine', { n: revealLine }) }}
              </span>
              <span class="ml-auto shrink-0 whitespace-nowrap">
                {{ (file.language || '?').toUpperCase() }} · {{ t('repoBrowser.lines', { n: file.total_lines }) }}
              </span>
            </div>
            <!-- Truncation notice (file API truncates at 1MB) -->
            <div v-if="file.truncated" class="alert alert-warning text-xs mx-3 mt-3 py-2 shrink-0" role="status">
              {{ t('repoBrowser.truncated') }}
            </div>
            <div class="flex-1 min-h-0 p-3 flex flex-col">
              <!-- Monaco is the primary read-only editor (lazy chunk). If the engine chunk fails
                   to load, fall back to the lightweight Shiki highlighter instead of raw text. -->
              <CodeEditor
                v-if="!editorFailed"
                :model-value="file.content"
                :language="editorLanguage"
                :read-only="true"
                :minimap="true"
                :reveal-line="revealLine"
                fill
                @error="onEditorError"
              />
              <CodeViewer v-else :path="file.path" :content="file.content" :language="file.language" />
            </div>
          </template>
          <div v-else class="flex-1 grid place-items-center text-sm text-base-content/40 p-6 text-center">
            {{ t('repoBrowser.noFileSelected') }}
          </div>
        </section>
      </div>
    </div>
    <form v-if="!inline" method="dialog" class="modal-backdrop" @click="emit('close')"><button>close</button></form>
  </dialog>
</template>

<script setup lang="ts">
import { computed, defineAsyncComponent, nextTick, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, errMsg } from '../api/http'
import { monacoLangOf } from './monacoLang'
import FileIcon from './FileIcon.vue'

// Lazy: neither the Monaco engine (~2-3MB) nor the Shiki fallback enters the page chunk until a
// file is opened. CodeEditor internally defers the engine further through loadMonaco().
const CodeEditor = defineAsyncComponent(() => import('./CodeEditor.vue'))
const CodeViewer = defineAsyncComponent(() => import('./CodeViewer.vue'))

const props = withDefaults(
  defineProps<{
    /** open/close is parent-controlled (same contract as AppModal) */
    open: boolean
    repoId: number
    repoName?: string
    /** Render inline inside a page instead of a modal drawer. */
    inline?: boolean
    /** Repo-relative file to open on load (code-jump deep link). */
    initialPath?: string
    /** 1-based line to reveal in that file. */
    initialLine?: number
  }>(),
  { repoName: '', inline: false, initialPath: '', initialLine: 0 },
)

const emit = defineEmits<{ close: [] }>()
const { t } = useI18n()

// ---------- Dialog toggle (single source of truth: props.open ↔ dialog.open, same as AppModal) ----------
const dlg = ref<HTMLDialogElement>()
watch(
  () => props.open,
  async (open) => {
    if (props.inline) return // inline panels stay open; showModal() would turn them modal
    await nextTick()
    if (open && dlg.value && !dlg.value.open) dlg.value.showModal()
    if (!open && dlg.value?.open) dlg.value.close()
  },
  { immediate: true },
)

// ---------- File listing → tree (collapsible directories; listing scale ≤5000, building in full is fine) ----------
interface TreeNode { name: string; path: string; dir: boolean; children: TreeNode[] }

const files = ref<{ path: string; size: number }[]>([])
const listLoading = ref(false)
const listErr = ref('')
const expanded = ref(new Set<string>())

const tree = computed<TreeNode[]>(() => {
  const root: TreeNode = { name: '', path: '', dir: true, children: [] }
  for (const p of files.value) {
    const parts = p.path.split('/')
    let cur = root
    parts.forEach((part, i) => {
      const dir = i < parts.length - 1
      const path = parts.slice(0, i + 1).join('/')
      let next = cur.children.find((c) => c.name === part && c.dir === dir)
      if (!next) {
        next = { name: part, path, dir, children: [] }
        cur.children.push(next)
      }
      cur = next
    })
  }
  const sortRec = (n: TreeNode) => {
    n.children.sort((a, b) => (a.dir === b.dir ? a.name.localeCompare(b.name) : a.dir ? -1 : 1))
    n.children.forEach(sortRec)
  }
  sortRec(root)
  return root.children
})

// Flatten the collapsed state into rows with indent depth (a directory contributes children only while expanded)
const visibleNodes = computed(() => {
  const rows: { name: string; path: string; dir: boolean; depth: number }[] = []
  const walk = (nodes: TreeNode[], depth: number) => {
    for (const n of nodes) {
      rows.push({ name: n.name, path: n.path, dir: n.dir, depth })
      if (n.dir && expanded.value.has(n.path)) walk(n.children, depth + 1)
    }
  }
  walk(tree.value, 0)
  return rows
})

function toggle(path: string) {
  if (expanded.value.has(path)) expanded.value.delete(path)
  else expanded.value.add(path)
}

// ---------- Single-file content (GET /repos/:id/file?path=, Task 3) ----------
const file = ref<{ path: string; content: string; language: string; truncated: boolean; total_lines: number } | null>(null)
const fileLoading = ref(false)
const fileErr = ref('')
const editorFailed = ref(false)

// Only the deep-linked file gets the line highlight. Clicking another file in
// the tree must not carry the old line number into unrelated content.
const revealLine = computed(() =>
  file.value && props.initialPath && file.value.path === props.initialPath
    ? props.initialLine || 0
    : 0,
)

// Expand every directory on the path so the selected file is visible in the tree.
function expandAncestors(path: string) {
  const parts = path.split('/')
  const next = new Set(expanded.value)
  for (let i = 1; i < parts.length; i++) next.add(parts.slice(0, i).join('/'))
  expanded.value = next
}

// Monaco language id from the path extension, with the server-side DetectLanguage id as fallback.
const editorLanguage = computed(() => {
  const byPath = monacoLangOf(file.value?.path || '')
  if (byPath !== 'plaintext') return byPath
  return monacoLangOf(`file.${file.value?.language || ''}`)
})

function onEditorError() {
  editorFailed.value = true
}

// ---------- Data loading: fetch the file listing on open (GET /repos/:id/files) ----------
watch(
  () => [props.open, props.repoId] as const,
  async ([open, id]) => {
    if (!open || !id) return
    files.value = []
    file.value = null
    fileErr.value = ''
    expanded.value = new Set()
    listLoading.value = true
    listErr.value = ''
    try {
      const { data } = await api.get(`/repos/${id}/files`, { _silent: true })
      files.value = data || []
      // Code-jump deep link: open the target file as soon as the listing arrives.
      if (props.initialPath) {
        expandAncestors(props.initialPath)
        void openFile(props.initialPath)
      }
    } catch (e) {
      listErr.value = errMsg(e)
    } finally {
      listLoading.value = false
    }
  },
  { immediate: true },
)

// A second deep link opened in the same mounted panel re-targets the file.
watch(() => props.initialPath, (path) => {
  if (!path || !files.value.length) return
  expandAncestors(path)
  void openFile(path)
})

async function openFile(path: string) {
  fileLoading.value = true
  file.value = null
  fileErr.value = ''
  editorFailed.value = false
  try {
    const { data } = await api.get(`/repos/${props.repoId}/file`, { params: { path }, _silent: true })
    file.value = data
  } catch (e) {
    fileErr.value = errMsg(e) // 415 binary / 404 not-found etc., returned semantically by the backend
  } finally {
    fileLoading.value = false
  }
}
</script>
