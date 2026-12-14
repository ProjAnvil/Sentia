<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { completeSysreq } from '../../api/features'
import { errMsg } from '../../api/http'
import { confirmDialog, toast } from '../../ui/feedback'

const props = defineProps<{
  row: { id: number; title: string; delivery_complete?: boolean; latest_pipeline_status?: string }
  state?: string
  allowed: boolean
}>()
const emit = defineEmits<{ delivered: [] }>()
const { t } = useI18n()
const busy = ref(false)
const canComplete = computed(() => props.allowed &&
  (props.state === 'planned' || props.state === 'implementing' || props.state === 'in_test') &&
  ['', 'failed', 'cancelled', 'rejected'].includes(props.row.latest_pipeline_status || ''))

async function complete() {
  if (busy.value) return
  busy.value = true
  try {
    const { id, title } = props.row
    if (!await confirmDialog(t('fd.completeSysreqConfirm', { title }), t('fd.completeSysreq'))) return
    await completeSysreq(id)
    toast(t('fd.deliveredSysreq'), 'success')
    emit('delivered')
  } catch (e) { toast(errMsg(e), 'error') }
  finally { busy.value = false }
}
</script>

<template>
  <span v-if="row.delivery_complete" class="badge badge-xs badge-success">{{ t('fd.deliveredSysreq') }}</span>
  <button v-else-if="canComplete" class="btn btn-xs btn-ghost text-primary" :disabled="busy" @keydown.enter.stop @click.stop="complete">
    {{ t('fd.completeSysreq') }}
  </button>
</template>
