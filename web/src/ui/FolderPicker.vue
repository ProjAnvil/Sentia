<template>
  <!-- 目录浏览器（Browse 按钮）：浏览器沙箱拿不到绝对路径，目录选择走服务端
       /fs/browse 列一级子目录。行点击进入，行尾「选它」直接选定该子目录。 -->
  <AppModal :open="open" title="浏览目录" max-w="max-w-xl" @close="$emit('close')">
    <div class="space-y-2">
      <div class="flex items-center gap-2">
        <button class="btn btn-xs" :disabled="!parent || loading" title="上一级" @click="go(parent!)">↑ 上级</button>
        <div class="text-xs text-base-content/60 truncate flex-1" :title="cwd">{{ cwd }}</div>
      </div>
      <div v-if="loading" class="py-8 text-center"><span class="loading loading-spinner"></span></div>
      <div v-else-if="err" class="text-sm text-error py-6 text-center">{{ err }}</div>
      <div v-else-if="!dirs.length" class="text-sm text-base-content/40 py-6 text-center">没有子目录</div>
      <ul v-else class="max-h-[50vh] overflow-y-auto menu bg-base-200 rounded-box p-1">
        <li v-for="d in dirs" :key="d.path">
          <button class="w-full" :title="d.path" @click="go(d.path)">
            <span class="truncate">📁 {{ d.name }}</span>
            <span class="text-xs opacity-50 ml-auto hover:opacity-100 hover:text-primary" @click.stop="pick(d.path)">选它</span>
          </button>
        </li>
      </ul>
    </div>
    <div class="modal-action">
      <button class="btn" @click="$emit('close')">取消</button>
      <button class="btn btn-primary" @click="pick(cwd)">选择当前目录</button>
    </div>
  </AppModal>
</template>

<script setup lang="ts">
import { ref, watch } from 'vue'
import { api, errMsg } from '../api/http'
import AppModal from './AppModal.vue'

const props = defineProps<{ open: boolean; initial?: string }>()
const emit = defineEmits<{ close: []; pick: [path: string] }>()

const cwd = ref('')
const parent = ref('')
const dirs = ref<{ name: string; path: string }[]>([])
const loading = ref(false)
const err = ref('')

async function load(p: string) {
  loading.value = true
  err.value = ''
  try {
    const { data } = await api.get('/fs/browse', { params: { path: p || undefined }, _silent: true })
    cwd.value = data.path
    parent.value = data.parent || ''
    dirs.value = data.dirs || []
  } catch (e) {
    err.value = errMsg(e)
  } finally {
    loading.value = false
  }
}

function go(p: string) {
  if (loading.value) return
  load(p)
}

function pick(p: string) {
  if (!p) return
  emit('pick', p)
  emit('close')
}

watch(
  () => props.open,
  (open) => {
    if (open) load(props.initial || '')
  },
)
</script>
