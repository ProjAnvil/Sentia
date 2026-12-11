<template>
  <div class="card bg-base-100 shadow-sm" data-testid="agent-auto-review-card">
    <div class="card-body p-5">
      <fieldset class="fieldset">
        <legend class="fieldset-legend">{{ t('settings.agentAutoReview.legend') }}</legend>
        <p class="text-xs text-base-content/50 mb-3">{{ t('settings.agentAutoReview.hint') }}</p>

        <div
          v-if="loadError"
          data-testid="agent-auto-review-load-error"
          class="alert alert-error text-sm mb-3"
          role="alert"
        >{{ loadError }}</div>

        <label class="label cursor-pointer justify-start gap-3 py-1">
          <input
            type="checkbox"
            class="toggle toggle-primary"
            data-testid="agent-auto-review-toggle"
            :checked="enabled"
            :disabled="!canEdit || loading || saving"
            :aria-label="t('settings.agentAutoReview.toggleAria')"
            @change="toggle"
          />
          <span class="label-text">
            {{ enabled ? t('settings.agentAutoReview.on') : t('settings.agentAutoReview.off') }}
          </span>
        </label>

        <p
          v-if="!canEdit"
          data-testid="agent-auto-review-readonly"
          class="text-xs text-base-content/50 mt-2"
        >{{ t('settings.agentAutoReview.readonlyHint') }}</p>
        <p class="text-[11px] text-base-content/45 mt-2">{{ t('settings.agentAutoReview.scopeHint') }}</p>
      </fieldset>
    </div>
  </div>
</template>

<script setup lang="ts">
// AgentAutoReviewCard: instant-apply org-wide switch on Settings → General.
// The server reports can_edit, so the UI never reimplements the RBAC decision.
// A failed PUT rolls the optimistic toggle back to the previous value.
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { errMsg } from '../../api/http'
import { getAgentAutoReview, putAgentAutoReview } from '../../api/agentAutoReview'
import { toast } from '../feedback'

const { t } = useI18n()
const enabled = ref(false)
const canEdit = ref(false)
const loading = ref(false)
const saving = ref(false)
const loadError = ref('')

async function load() {
  loading.value = true
  loadError.value = ''
  try {
    const view = await getAgentAutoReview()
    enabled.value = view.enabled === true
    canEdit.value = view.can_edit === true
  } catch (e) {
    loadError.value = errMsg(e)
  } finally {
    loading.value = false
  }
}

async function toggle(e: Event) {
  const next = (e.target as HTMLInputElement).checked
  if (!canEdit.value || saving.value) return
  const previous = enabled.value
  enabled.value = next
  saving.value = true
  try {
    const res = await putAgentAutoReview(next)
    enabled.value = res.enabled === true
    toast(t('settings.agentAutoReview.savedToast'), 'success')
  } catch (err) {
    enabled.value = previous
    toast(errMsg(err), 'error')
  } finally {
    saving.value = false
  }
}

onMounted(() => { void load() })
</script>
