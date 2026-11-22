<template>
  <!-- URL-addressable case detail (2026-11-22 ruling): clicking a case row opens this
       right DetailPanel instead of forcing the edit dialog just to READ the content.
       The page owns the ?case=<key> query; opening/closing syncs it so the view is
       shareable (same pattern as ?release=). Read-only view — edit stays in the dialog. -->
  <DetailPanel :open="open" :title="row ? row.title : t('tc.detailTitle')" @close="emit('close')">
    <div v-if="row" class="space-y-4" data-testid="case-detail-body">
      <!-- Identity: key + result + created -->
      <div class="flex items-center gap-2 flex-wrap">
        <KeyBadge v-if="row.key">{{ row.key }}</KeyBadge>
        <StatusBadge size="sm" :name="testResultName(row.result)" :cls="testResultBadgeClass(row.result)" />
        <span class="text-xs text-base-content/50">{{ fmtDate(row.created_at) }}</span>
      </div>

      <!-- Trace: requirement entry (B6 shard cases carry the system requirement too) -->
      <div v-if="row.requirement_title || row.system_requirement_title" class="text-sm">
        <p class="text-xs text-base-content/50 mb-1">{{ t('tc.colRequirement') }}</p>
        <p>{{ row.requirement_title || row.system_requirement_title }}</p>
      </div>

      <!-- Env runtime (B6 tags the runtime it was generated against) -->
      <div v-if="row.env_runtime" class="text-sm">
        <p class="text-xs text-base-content/50 mb-1">{{ t('tc.colEnv') }}</p>
        <p class="font-mono text-xs">{{ row.env_runtime }}</p>
      </div>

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
      <div class="pt-2 border-t border-base-200">
        <DeniedButton class="btn btn-sm btn-outline" :denied="!canWrite" :denied-reason="deniedText" @click="emit('edit', row)">{{ t('tc.edit') }}</DeniedButton>
      </div>
    </div>
  </DetailPanel>
</template>

<script setup lang="ts">
// Read-only projection of a list row: /test-cases has no per-id GET — the enriched
// list row (store join: requirement_title/system_requirement_title) already carries
// every field the panel shows, so the page passes the row it clicked.
import { useI18n } from 'vue-i18n'
import DetailPanel from '../ui/DetailPanel.vue'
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

defineProps<{ open: boolean; row: any }>()
const emit = defineEmits<{ close: []; edit: [row: any] }>()
</script>
