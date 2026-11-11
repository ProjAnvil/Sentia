<template>
  <!-- 目录选择器（Browse，Finder 布局）：左侧 sidebar 收藏快捷根，右侧列表视图
       展示所选目录内容；进入即默认展开一层，行箭头可继续展开（懒加载子目录）。 -->
  <AppModal :open="open" title="选择目录" max-w="max-w-2xl" @close="$emit('close')">
    <div class="flex gap-2 min-h-[320px]">
      <!-- sidebar：快捷根收藏（fs/browse 无 path 时返回） -->
      <ul class="menu w-36 shrink-0 bg-base-200 rounded-box p-1 self-start gap-0.5">
        <li v-for="r in roots" :key="r.path">
          <button
            class="text-sm"
            :class="{ active: root === r.path }"
            :title="r.path"
            @click="jump(r.path)"
          >{{ rootIcon(r.name) }} {{ r.name }}</button>
        </li>
      </ul>

      <!-- 右侧：当前目录列表视图 -->
      <div class="flex-1 min-w-0 flex flex-col gap-1">
        <div class="flex items-center gap-2 text-xs text-base-content/50">
          <span class="truncate flex-1" :title="root">{{ root }}</span>
          <button class="btn btn-xs" :disabled="!parent || rootLoading" title="上一级" @click="jump(parent!)">↑ 上级</button>
        </div>
        <div v-if="listErr" class="text-sm text-error py-6 text-center">{{ listErr }}</div>
        <div v-else class="flex-1 max-h-[52vh] overflow-y-auto rounded-box bg-base-200 p-1">
          <div v-if="rootLoading" class="py-8 text-center"><span class="loading loading-spinner"></span></div>
          <ul v-else-if="visible.length" class="menu p-0">
            <li v-for="n in visible" :key="n.path">
              <div
                class="flex items-center gap-1 w-full rounded"
                :class="{ 'bg-primary/15': selected === n.path }"
                :style="{ paddingLeft: (n.depth - 1) * 14 + 'px' }"
                @click="selected = n.path"
              >
                <button
                  class="btn btn-ghost btn-xs w-6 min-h-0 px-0"
                  :aria-label="n.open ? '收起' : '展开'"
                  @click.stop="toggle(n)"
                >
                  <span v-if="n.loading" class="loading loading-spinner loading-xs"></span>
                  <span v-else class="text-xs opacity-60">{{ n.open ? '▾' : '▸' }}</span>
                </button>
                <span class="truncate flex-1" :title="n.path">📁 {{ n.name }}</span>
                <span
                  class="text-xs opacity-50 hover:opacity-100 hover:text-primary shrink-0"
                  @click.stop="pick(n.path)"
                >选它</span>
              </div>
            </li>
          </ul>
          <div v-else class="text-sm text-base-content/40 py-6 text-center">没有子目录</div>
        </div>
      </div>
    </div>

    <div class="modal-action items-center">
      <span class="text-xs text-base-content/50 truncate flex-1 mr-2 text-left" :title="selected">
        {{ selected || '点击目录行选中，箭头展开子目录' }}
      </span>
      <button class="btn" @click="$emit('close')">取消</button>
      <button class="btn btn-primary" :disabled="!selected" @click="pick(selected)">选择</button>
    </div>
  </AppModal>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { api } from '../api/http'
import AppModal from './AppModal.vue'

const props = defineProps<{ open: boolean; initial?: string }>()
const emit = defineEmits<{ close: []; pick: [path: string] }>()

interface Node {
  path: string
  name: string
  depth: number
  open: boolean
  loading: boolean
  loaded: boolean
}

const ROOT_ICONS: Record<string, string> = { 主目录: '🏠', Desktop: '🖥', Documents: '📄', Downloads: '⬇' }
const rootIcon = (name: string) => ROOT_ICONS[name] || '📁'

const roots = ref<{ name: string; path: string }[]>([])
const root = ref('')
const parent = ref('')
const nodes = ref<Record<string, Node>>({})
const kids = ref<Record<string, string[]>>({})
const selected = ref('')
const rootLoading = ref(false)
const listErr = ref('')

// 可见行 = 当前根的内容（根自身不渲染；depth 1 起）。进入目录默认展开一层，
// 子目录按 open 逐级缩进懒加载。
const visible = computed(() => {
  const out: Node[] = []
  const walk = (p: string, depth: number) => {
    const n = nodes.value[p]
    if (!n) return
    if (depth > 0) out.push({ ...n, depth })
    if (n.open || depth === 0) (kids.value[p] || []).forEach((c) => walk(c, depth + 1))
  }
  walk(root.value, 0)
  return out
})

async function load(p: string) {
  const n = nodes.value[p]
  if (n) n.loading = true
  try {
    const { data } = await api.get('/fs/browse', { params: { path: p }, _silent: true })
    kids.value[p] = (data.dirs || []).map((d: any) => d.path)
    for (const d of data.dirs || []) {
      if (!nodes.value[d.path]) {
        nodes.value[d.path] = { path: d.path, name: d.name, depth: 0, open: false, loading: false, loaded: false }
      }
    }
    parent.value = data.parent || ''
    if (n) n.loaded = true
    return true
  } catch {
    listErr.value = '目录不可读取，可点左侧收藏或上级切换'
    return false
  } finally {
    if (n) n.loading = false
  }
}

function toggle(n: Node) {
  if (n.loading) return
  if (!n.loaded && !n.open) {
    void load(n.path).then(() => {
      const target = nodes.value[n.path]
      if (target) target.open = true
    })
    return
  }
  const target = nodes.value[n.path]
  if (target) target.open = !target.open
}

// jump：切根/上级通用——建根节点、默认选中并展开一层
function jump(p: string) {
  root.value = p
  selected.value = p
  listErr.value = ''
  if (!nodes.value[p]) {
    nodes.value[p] = { path: p, name: p === '/' ? '/' : p.split('/').filter(Boolean).pop() || p, depth: 0, open: true, loading: false, loaded: false }
  }
  if (!nodes.value[p].loaded) {
    rootLoading.value = true
    void load(p).finally(() => (rootLoading.value = false))
  }
}

function pick(p: string) {
  if (!p) return
  emit('pick', p)
  emit('close')
}

watch(
  () => props.open,
  async (open) => {
    if (!open) return
    roots.value = []
    nodes.value = {}
    kids.value = {}
    selected.value = ''
    listErr.value = ''
    let home = ''
    try {
      const { data } = await api.get('/fs/browse', { _silent: true })
      roots.value = data.roots || []
      home = data.home || data.path
    } catch {
      listErr.value = '目录服务不可用'
      return
    }
    const start = props.initial && props.initial.startsWith('/') && !props.initial.includes('://') ? props.initial : home
    jump(start)
  },
)
</script>
