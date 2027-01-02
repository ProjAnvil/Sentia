<template>
    <div class="flex flex-col gap-4 break-words" data-testid="case-detail-body">
      <!-- Identity: key + result + created -->
      <div class="flex items-center gap-2 flex-wrap">
        <KeyBadge>{{ row.key || `#${row.id}` }}</KeyBadge>
        <span class="text-xs text-base-content/60">{{ t('tc.colResult') }}</span>
        <StatusBadge size="sm" :name="testResultName(row.result)" :cls="testResultBadgeClass(row.result)" />
        <span class="text-xs text-base-content/60">{{ t('tc.createdAt') }} · {{ fmtDate(row.created_at) }}</span>
      </div>

      <!-- Trace: requirement entry (B6 shard cases carry the system requirement too) -->
      <dl class="grid gap-3 sm:grid-cols-12 sm:cols-2 text-sm">
        <div>
          <dt class="text-xs text-base-content/60 mb-1">{{ t('tcdialog.feature') }}</dt>
          <dd><slot name="feature">{{ row.feature_id ? `#${row.feature_id}` : t('fd.none') }}</slot></dd>
        </div>
        <div>
          <dt class="text-xs text-base-content/60 mb-1">{{ t('tcdialog.requirement') }}</dt>
          <dd>{{ row.requirement_title || (row.requirement_id ? `#${row.requirement_id}` : t('fd.none')) }}</dd>
        </div>
        <div>
          <dt class="text-xs text-base-content/60 mb-1">{{ t('tc.systemRequirement') }}</dt>
          <dd>{{ row.system_requirement_title || (row.system_requirement_id ? `#${row.system_requirement_id}` : t('fd.none')) }}</dd>
        </div>
        <div>
          <dt class="text-xs text-base-content/60 mb-1">{{ t('tc.colEnv') }}</dt>
          <dd class="font-mono text-xs whitespace-pre-wrap">{{ row.env_runtime || t('fd.none') }}</dd>
        </div>
      </dl>

      <!-- The content the panel exists for: preconditions / steps / expected -->
      <div>
        <p class="text-xs text-base-content/50 mb-1">{{ t('tcdialog.preconditions') }}</p>
        <p class="text-sm whitespace-pre-wrap rounded border border-base-200 bg-base-200/40 p-3">{{ row.preconditions || t('fd.none') }}</p>
      </div>
      <div>
        <p class="text-xs text-base-content/50 mb-1">{{ t('tcdialog.steps') }}</p>
        <p class="text-sm whitespace-pre-wrap rounded border border-base-200 bg-base-200/40 p-3">{{ row.steps || t('fd.none') }}</p>
      </div>
      <div>
        <p class="text-xs text-base-content/50 mb-1">{{ t('tcdialog.expected') }}</p>
        <p class="text-sm whitespace-pre-wrap rounded border border-base-200 bg-base-200/40 p-3">{{ row.expected || t('fd.none') }}</p>
      </div>

      <!-- Edit rides the shared dialog (write entry is a DeniedButton, disabled-semantics matrix) -->
      <div class="flex gap-2 flex-wrap pt-2 border-t border-base-200">
        <DeniedButton class="btn btn-sm btn-outline" :disabled="busy" :denied="!canWrite" :denied-reason="deniedText" @click="emit('edit', row)">{{ t('tc.edit') }}</DeniedButton>
        <slot name="actions" />
      </div>
    </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { TestCaseRow } from '../api/testCases'
import StatusBadge from '../ui/StatusBadge.vue'
import KeyBadge from '../ui/KeyBadge.vue'
import DeniedButton from '../ui/DeniedButton.vue'
import { testResultName, testResultBadgeClass, rbacDeniedText } from '../ui/labels'
import { fmtDate } from '../ui/format'
import { useAuth } from '../stores/auth'
import { computed } from 'vue'

const { t } = useI18n()
const auth = useAuth()
const canWrite = computed(() => auth.can('testcase:write'))
const deniedText = rbacDeniedText(['testcase:write'])

defineProps<{ row: TestCaseRow; busy?: boolean }>()
const emit = defineEmits<{ edit: [row: TestCaseRow] }>()
</script>
