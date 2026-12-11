<template>
  <!-- One review draft = one topic. Evidence cards are real anchors so a click
       opens the code browser in a new tab and keeps middle-click / copy-link. -->
  <article class="card bg-base-100 shadow-sm border border-base-200" data-testid="defect-draft-card">
    <div class="card-body p-4 gap-3">
      <header class="flex flex-wrap items-start gap-2 min-w-0">
        <StatusBadge size="sm" :name="defectSeverityName(draft.severity)" :cls="defectSeverityBadgeClass(draft.severity)" />
        <h3 class="font-semibold text-base min-w-0 flex-1">{{ draft.title }}</h3>
        <StatusBadge size="sm" :name="statusName" :cls="statusClass" />
      </header>

      <p v-if="draft.description" class="text-sm whitespace-pre-wrap text-base-content/80">{{ draft.description }}</p>

      <div class="text-xs text-base-content/50 flex flex-wrap gap-x-3 gap-y-1 font-mono">
        <span>{{ t('defectDrafts.reviewRun') }} #{{ draft.review_run_id }}</span>
        <span v-if="draft.pipeline_id">{{ t('defectDrafts.pipeline') }} #{{ draft.pipeline_id }}</span>
        <span v-if="draft.repo_id">{{ t('defectDrafts.repoId') }} #{{ draft.repo_id }}</span>
        <span v-if="draft.head_sha" :title="draft.head_sha">{{ t('defectDrafts.headSha') }} {{ shortSha(draft.head_sha) }}</span>
        <span v-if="draft.base_sha" :title="draft.base_sha">{{ t('defectDrafts.baseSha') }} {{ shortSha(draft.base_sha) }}</span>
      </div>

      <section class="min-w-0">
        <h4 class="text-xs font-semibold uppercase tracking-wide text-base-content/50 mb-2">
          {{ t('defectDrafts.evidenceTitle', { n: evidence.length }) }}
        </h4>
        <div v-if="!evidence.length" class="alert alert-warning text-xs py-2">{{ t('defectDrafts.evidenceEmpty') }}</div>
        <div v-else class="grid gap-2 md:grid-cols-2">
          <component
            :is="links[index] ? 'a' : 'div'"
            v-for="(item, index) in evidence"
            :key="`${item.file_line}-${index}`"
            :href="links[index] || undefined"
            :target="links[index] ? '_blank' : undefined"
            :rel="links[index] ? 'noopener noreferrer' : undefined"
            :aria-label="links[index] ? t('defectDrafts.openCode', { file: item.file_line }) : undefined"
            :data-testid="links[index] ? 'evidence-link' : 'evidence-plain'"
            class="rounded-box border border-base-200 bg-base-200/40 p-3 flex flex-col gap-1.5 min-w-0"
            :class="links[index] ? 'hover:border-primary hover:bg-base-200 transition-colors cursor-pointer' : 'opacity-70'"
          >
            <div class="flex items-center gap-2 min-w-0">
              <span class="font-mono text-xs truncate" :title="item.file_line">{{ item.file_line }}</span>
              <span v-if="item.rule_id" class="badge badge-ghost badge-xs shrink-0 font-mono">{{ item.rule_id }}</span>
            </div>
            <pre v-if="item.snippet" class="text-[11px] font-mono whitespace-pre-wrap break-all bg-base-100 rounded p-2 max-h-24 overflow-auto m-0">{{ item.snippet }}</pre>
            <span v-if="links[index]" class="text-[11px] text-primary">{{ t('defectDrafts.jumpHint') }} ↗</span>
            <span v-else class="text-[11px] text-base-content/50">{{ t('defectDrafts.repoUnresolved') }}</span>
          </component>
        </div>
        <p class="text-[11px] text-base-content/45 mt-2">{{ t('defectDrafts.shaNote') }}</p>
      </section>

      <footer class="flex flex-wrap items-center gap-2 pt-2 border-t border-base-200">
        <span v-if="draft.status === 'confirmed'" class="text-xs text-success">
          {{ t('defectDrafts.confirmedBy', { by: draft.confirmed_by || '—', key: draft.defect_id ? `#${draft.defect_id}` : '—' }) }}
        </span>
        <span v-else-if="draft.status === 'rejected'" class="text-xs text-base-content/50">{{ t('defectDrafts.rejected') }}</span>
        <template v-if="draft.status === 'draft'">
          <div class="ml-auto flex gap-2">
            <DeniedButton
              class="btn btn-sm btn-ghost"
              :denied="!canDecide"
              :denied-reason="deniedText"
              @click="emit('reject', draft.id)"
            >{{ t('defectDrafts.reject') }}</DeniedButton>
            <DeniedButton
              class="btn btn-sm btn-primary"
              :denied="!canDecide"
              :denied-reason="deniedText"
              @click="emit('confirm', draft.id)"
            >{{ t('defectDrafts.confirm') }}</DeniedButton>
          </div>
        </template>
      </footer>
    </div>
  </article>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { parseEvidence, type DefectDraft } from '../api/defectDrafts'
import { defectSeverityName, defectSeverityBadgeClass, rbacDeniedText } from './labels'
import StatusBadge from './StatusBadge.vue'
import DeniedButton from './DeniedButton.vue'

const props = defineProps<{
  draft: DefectDraft
  /** One href per evidence item; null = repo key unresolved, render a plain card. */
  links: (string | null)[]
  canDecide: boolean
}>()

const emit = defineEmits<{ confirm: [id: number]; reject: [id: number] }>()
const { t } = useI18n()

const evidence = computed(() => parseEvidence(props.draft.evidence))
const deniedText = rbacDeniedText(['defect:write'])

const statusName = computed(() => {
  const key = `defectDrafts.status.${props.draft.status}`
  const v = t(key)
  return v === key ? props.draft.status : v
})
const STATUS_CLASS: Record<string, string> = {
  draft: 'badge-soft badge-warning',
  confirmed: 'badge-soft badge-success',
  rejected: 'badge-soft',
}
const statusClass = computed(() => STATUS_CLASS[props.draft.status] || 'badge-soft')

const shortSha = (s: string) => (s.length > 10 ? `${s.slice(0, 10)}…` : s)
</script>
