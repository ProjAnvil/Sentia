<template>
  <!-- 原生 <dialog>.showModal()：Esc 关闭 + top-layer + 焦点困住由浏览器提供（B1/P2-1）。
       @cancel 阻止原生关闭改为 emit close，父组件翻 open 状态后由 watch 调 dialog.close()，
       保证「单一数据源」：open=false 与 dialog 关闭不会脱钩。 -->
  <dialog
    ref="dlg"
    class="modal"
    :aria-label="title"
    @cancel.prevent="$emit('close')"
  >
    <div class="modal-box" :class="maxW">
      <h3 ref="titleEl" class="font-bold text-lg mb-3" tabindex="-1">{{ title }}</h3>
      <slot></slot>
    </div>
    <form method="dialog" class="modal-backdrop" @click="$emit('close')"><button>close</button></form>
  </dialog>
</template>

<script setup lang="ts">
import { nextTick, ref, watch } from 'vue'

const props = withDefaults(
  defineProps<{
    open: boolean
    title: string
    maxW?: string // 附加到 modal-box 的宽度类，如 'max-w-2xl'
  }>(),
  { maxW: '' },
)

const emit = defineEmits<{ close: [] }>()

const dlg = ref<HTMLDialogElement>()
const titleEl = ref<HTMLHeadingElement>()
let triggerEl: HTMLElement | null = null

// 打开时聚焦首个可交互元素（无则标题）；关闭后焦点还原触发元素
// （复用 FeedbackHost.vue 已验证的 watch 模式）。
function firstFocusable(): HTMLElement | null {
  const box = dlg.value?.querySelector('.modal-box')
  if (!box) return null
  return box.querySelector<HTMLElement>('input, select, textarea, button:not([disabled]), [href], [tabindex]:not([tabindex="-1"])')
}

watch(
  () => props.open,
  async (open) => {
    if (open) {
      triggerEl = (document.activeElement as HTMLElement) || null
      await nextTick()
      if (!dlg.value) return
      if (!dlg.value.open) dlg.value.showModal()
      const el = firstFocusable()
      if (el) el.focus()
      else titleEl.value?.focus()
    } else {
      // open=false 同步关闭（含父组件直接置 false 的路径）
      if (dlg.value?.open) dlg.value.close()
      await nextTick()
      triggerEl?.focus?.()
      triggerEl = null
    }
  },
  { immediate: true },
)
</script>
