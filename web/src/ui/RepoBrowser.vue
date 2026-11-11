<template>
  <!-- 代码浏览 drawer（Task 4A）：daisyUI modal-end 右侧抽屉——左文件树（由
       repo_files 平铺清单构建、目录可折叠）、右 CodeViewer 高亮代码。
       open/close 复用 AppModal 的「单一数据源」模式：@cancel 阻止原生关闭改 emit。 -->
  <dialog
    ref="dlg"
    class="modal modal-end"
    :aria-label="t('repoBrowser.browse')"
    @cancel.prevent="emit('close')"
  >
    <div class="modal-box w-[min(72rem,94vw)] p-0 flex flex-col overflow-hidden">
      <header class="h-12 px-4 flex items-center justify-between border-b border-base-200 shrink-0">
        <h3 class="font-bold truncate">{{ repoName }} · {{ t('repoBrowser.browse') }}</h3>
        <button class="btn btn-ghost btn-sm shrink-0" @click="emit('close')">{{ t('repoBrowser.close') }}</button>
      </header>
      <div class="flex flex-1 min-h-0">
        <!-- 左：文件树 -->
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
                  @click="n.dir ? toggle(n.path) : openFile(n.path)"
                >
                  <span v-if="n.dir" class="text-xs opacity-60" aria-hidden="true">{{ expanded.has(n.path) ? '▾' : '▸' }}</span>
                  <span v-else class="text-xs opacity-40" aria-hidden="true">▪</span>
                  <span class="truncate">{{ n.name }}</span>
                </button>
              </li>
            </ul>
          </template>
          <div v-else class="text-sm text-base-content/50 p-2">{{ t('repoBrowser.empty') }}</div>
        </aside>

        <!-- 右：代码内容 -->
        <section class="flex-1 min-w-0 flex flex-col">
          <div v-if="fileLoading" class="flex-1 grid place-items-center">
            <span class="loading loading-spinner"></span>
          </div>
          <div v-else-if="fileErr" class="m-3 alert alert-error text-sm py-2" role="alert">{{ fileErr }}</div>
          <template v-else-if="file">
            <div class="h-10 px-4 flex items-center gap-3 border-b border-base-200 shrink-0 text-xs text-base-content/60">
              <span class="truncate font-mono" :title="file.path">{{ file.path }}</span>
              <span class="ml-auto shrink-0 whitespace-nowrap">
                {{ (file.language || '?').toUpperCase() }} · {{ t('repoBrowser.lines', { n: file.total_lines }) }}
              </span>
            </div>
            <!-- 截断提示（file API 1MB 截断） -->
            <div v-if="file.truncated" class="alert alert-warning text-xs mx-3 mt-3 py-2 shrink-0" role="status">
              {{ t('repoBrowser.truncated') }}
            </div>
            <div class="flex-1 min-h-0 overflow-auto p-3">
              <CodeViewer :path="file.path" :content="file.content" :language="file.language" />
            </div>
          </template>
          <div v-else class="flex-1 grid place-items-center text-sm text-base-content/40 p-6 text-center">
            {{ t('repoBrowser.noFileSelected') }}
          </div>
        </section>
      </div>
    </div>
    <form method="dialog" class="modal-backdrop" @click="emit('close')"><button>close</button></form>
  </dialog>
</template>

<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, errMsg } from '../api/http'
import CodeViewer from './CodeViewer.vue'

const props = withDefaults(
  defineProps<{
    /** open/close 由父控（同 AppModal 约定） */
    open: boolean
    repoId: number
    repoName?: string
  }>(),
  { repoName: '' },
)

const emit = defineEmits<{ close: [] }>()
const { t } = useI18n()

// ---------- dialog 开关（单一数据源：props.open ↔ dialog.open，同 AppModal） ----------
const dlg = ref<HTMLDialogElement>()
watch(
  () => props.open,
  async (open) => {
    await nextTick()
    if (open && dlg.value && !dlg.value.open) dlg.value.showModal()
    if (!open && dlg.value?.open) dlg.value.close()
  },
  { immediate: true },
)

// ---------- 文件清单 → 树（目录折叠；清单量级 ≤5000，全量构建即可） ----------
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

// 折叠态拍平成带缩进深度的行列表（目录仅在其展开时纳入子节点）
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

// ---------- 单文件内容（GET /repos/:id/file?path=，Task 3） ----------
const file = ref<{ path: string; content: string; language: string; truncated: boolean; total_lines: number } | null>(null)
const fileLoading = ref(false)
const fileErr = ref('')

// ---------- 数据加载：打开即拉文件清单（GET /repos/:id/files） ----------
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
    } catch (e) {
      listErr.value = errMsg(e)
    } finally {
      listLoading.value = false
    }
  },
  { immediate: true },
)

async function openFile(path: string) {
  fileLoading.value = true
  file.value = null
  fileErr.value = ''
  try {
    const { data } = await api.get(`/repos/${props.repoId}/file`, { params: { path }, _silent: true })
    file.value = data
  } catch (e) {
    fileErr.value = errMsg(e) // 415 二进制 / 404 不存在等由后端语义化返回
  } finally {
    fileLoading.value = false
  }
}
</script>
