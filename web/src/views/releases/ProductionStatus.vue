<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAuth } from '../../stores/auth'
import { api, errMsg } from '../../api/http'
import { confirmDialog, toast } from '../../ui/feedback'

const props = defineProps<{ release: any }>()
const emit = defineEmits<{ changed: [] }>()
const { t } = useI18n()
const auth = useAuth()
const canDeploy = computed(() => auth.user?.is_admin || (auth.groups.includes('operations') && auth.can('gate:confirm')))
const busy = ref(false)
const next = computed(() => {
  if (props.release.production_status === 'pending') return 'deploying'
  if (props.release.production_status === 'deploying') return 'released'
  return ''
})

async function confirm() {
  const { id, version } = props.release
  const status = next.value
  if (!status || !canDeploy.value || busy.value) return
  const title = t(`rel.confirm.${status}`, { version })
  if (!await confirmDialog(t(`rel.warning.${status}`), title, { tone: 'danger', confirmText: title })) return
  busy.value = true
  try {
    await api.post(`/releases/${id}/production`, { status })
    emit('changed')
  } catch (e) { toast(errMsg(e), 'error') }
  finally { busy.value = false }
}
</script>

<template>
  <section class="flex flex-col rounded bg-base-200/60 p-3 text-xs gap-2">
    <div class="flex flex-wrap items-center gap-2">
      <strong>{{ t('rel.production') }} · {{ t(`rel.state.${release.production_status}`) }}</strong>
      <button v-if="next && canDeploy" class="btn btn-primary btn-outline btn-sm min-h-10" :disabled="busy" @click="confirm">
        {{ t(`rel.confirm.${next}`, { version: release.version }) }}
      </button>
    </div>
    <p v-if="release.started_at">{{ t('rel.started') }} · {{ release.started_by }} · {{ new Date(release.started_at).toLocaleString() }}</p>
    <p v-if="release.released_at">{{ t('rel.completed') }} · {{ release.released_by }} · {{ new Date(release.released_at).toLocaleString() }}</p>
    <p v-if="next" class="text-base-content/70">{{ t('rel.opsHint') }}</p>
  </section>
</template>
