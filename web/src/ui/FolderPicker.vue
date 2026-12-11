<template>
  <!-- Directory picker (Browse, Finder layout): left sidebar holds favorite quick roots, the right side is a list view
       showing the selected directory's contents; entering expands one level by default, row arrows expand further (lazy-loading subdirectories). -->
  <AppModal :open="open" :title="t('picker.title')" max-w="max-w-2xl" @close="$emit('close')">
    <div class="flex gap-2 min-h-[320px]">
      <!-- sidebar: quick-root favorites (returned by fs/browse when no path is given) -->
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

      <!-- Right side: list view of the current directory -->
      <div class="flex-1 min-w-0 flex flex-col gap-1">
        <div class="flex items-center gap-2 text-xs text-base-content/50">
          <span class="truncate flex-1" :title="root">{{ root }}</span>
          <button class="btn btn-xs" :disabled="!parent || rootLoading" :title="t('picker.upTitle')" @click="jump(parent!)">{{ t('picker.up') }}</button>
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
                  :aria-label="n.open ? t('picker.collapse') : t('picker.expand')"
                  @click.stop="toggle(n)"
                >
                  <span v-if="n.loading" class="loading loading-spinner loading-xs"></span>
                  <span v-else class="text-xs opacity-60">{{ n.open ? '▾' : '▸' }}</span>
                </button>
                <span class="truncate flex-1" :title="n.path">📁 {{ n.name }}</span>
                <span
                  class="text-xs opacity-50 hover:opacity-100 hover:text-primary shrink-0"
                  @click.stop="pick(n.path)"
                >{{ t('picker.pickThis') }}</span>
              </div>
            </li>
          </ul>
          <div v-else class="text-sm text-base-content/40 py-6 text-center">{{ t('picker.noSubdirs') }}</div>
        </div>
      </div>
    </div>

    <div class="modal-action items-center">
      <span class="text-xs text-base-content/50 truncate flex-1 mr-2 text-left" :title="selected">
        {{ selected || t('picker.hint') }}
      </span>
      <button class="btn" @click="$emit('close')">{{ t('common.cancel') }}</button>
      <button class="btn btn-primary" :disabled="!selected" @click="pick(selected)">{{ t('picker.choose') }}</button>
    </div>
  </AppModal>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '../api/http'
import AppModal from './AppModal.vue'

const { t } = useI18n()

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

// The root name matches the value returned by GET /fs/browse (server data, not display copy); keep verbatim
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

// Visible rows = the current root's contents (the root itself is not rendered; depth starts at 1). Entering a directory expands one level by default,
// subdirectories lazy-load level by level, indented per open state.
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
    listErr.value = t('picker.unreadable')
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

// jump: generic switch-root/go-up — build the root node, select it by default and expand one level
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
      listErr.value = t('picker.unavailable')
      return
    }
    const start = props.initial && props.initial.startsWith('/') && !props.initial.includes('://') ? props.initial : home
    jump(start)
  },
)
</script>
