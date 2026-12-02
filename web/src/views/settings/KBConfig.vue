<template>
  <div class="flex flex-col md:flex-row gap-4 items-start">
    <!-- Left group menu: engine groups mapped to four UI buckets; "all" is the landing view. -->
    <nav class="menu menu-sm bg-base-100 border border-base-300 rounded-lg w-full md:w-48 shrink-0 p-2" :aria-label="t('kb.config.title')">
      <li>
        <button
          :class="{ active: activeGroup === 'all' }"
          @click="activeGroup = 'all'"
        >{{ t('kb.config.allGroups') }}</button>
      </li>
      <li v-for="group in GROUPS" :key="group.key">
        <button
          :class="{ active: activeGroup === group.key }"
          @click="activeGroup = group.key"
        >{{ t(group.label) }}</button>
      </li>
    </nav>

    <section class="card bg-base-100 shadow-sm flex-1 min-w-0">
      <div class="card-body p-4 gap-3">
        <div>
          <h1 class="text-base font-semibold">{{ t('kb.config.title') }}</h1>
          <p class="text-xs text-base-content/50">{{ t('kb.config.subtitle') }}</p>
        </div>

        <PageSkeleton v-if="loading" variant="table" />
        <ErrorState v-else-if="error" :error="error" @retry="reload" />
        <template v-else>
          <div class="overflow-x-auto">
            <table class="table table-sm">
              <thead>
                <tr>
                  <th>{{ t('kb.config.colSetting') }}</th>
                  <th>{{ t('kb.config.colDefault') }}</th>
                  <th>{{ t('kb.config.colOverride') }}</th>
                  <th>{{ t('kb.config.colEffective') }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="row in visibleSettings" :key="row.key">
                  <td class="max-w-56">
                    <span class="font-medium">{{ row.key }}</span>
                    <span v-if="row.index_affecting" class="badge badge-ghost badge-xs ms-2">{{ t('kb.config.indexAffecting') }}</span>
                    <div v-if="row.locked_reason" class="flex items-center gap-1 mt-1">
                      <span class="badge badge-warning badge-xs">{{ t('kb.config.locked') }}</span>
                      <span class="text-xs text-base-content/60">{{ reasonText(row.locked_reason) }}</span>
                    </div>
                  </td>
                  <td>{{ row.system_default || '—' }}</td>
                  <td>
                    <span class="font-mono text-xs">{{ row.project_override || t('kb.config.noOverride') }}</span>
                    <select
                      v-if="!row.locked_reason && ((row.options || []).length || row.kind === 'bool')"
                      v-model="draft[row.key]"
                      class="select select-bordered select-xs w-full mt-1"
                      :aria-label="t('kb.config.overrideAria', { key: row.key })"
                      :disabled="!canSave || saving"
                    >
                      <option value="">{{ t('kb.config.noOverride') }}</option>
                      <option
                        v-for="opt in (row.options || []).length ? row.options : ['on', 'off']"
                        :key="opt"
                        :value="opt"
                      >{{ opt }}</option>
                    </select>
                    <input
                      v-else-if="!row.locked_reason"
                      v-model="draft[row.key]"
                      class="input input-bordered input-xs w-full mt-1"
                      type="text"
                      :aria-label="t('kb.config.overrideAria', { key: row.key })"
                      :disabled="!canSave || saving"
                    />
                  </td>
                  <td>{{ row.effective || '—' }}</td>
                </tr>
                <!-- Host-owned capabilities with no engine field are still visible as
                     locked rows, driven by the API's lock descriptors. -->
                <tr v-for="lock in hostOnlyLocks" :key="lock.reason">
                  <td>
                    <span class="font-medium">{{ reasonText(lock.reason) }}</span>
                    <div class="flex items-center gap-1 mt-1">
                      <span class="badge badge-warning badge-xs">{{ t('kb.config.locked') }}</span>
                      <span class="text-xs text-base-content/60">{{ reasonText(lock.reason) }}</span>
                    </div>
                  </td>
                  <td>—</td>
                  <td>{{ t('kb.config.noOverride') }}</td>
                  <td>—</td>
                </tr>
              </tbody>
            </table>
          </div>
          <div class="flex items-center gap-2">
            <DeniedButton
              class="btn btn-primary btn-sm"
              :denied="!canSave"
              :denied-reason="saveDeniedText"
              :disabled="canSave && (!dirty || saving)"
              @click="save"
            >
              <span v-if="saving" class="loading loading-spinner loading-xs"></span>{{ saving ? t('kb.config.saving') : t('kb.config.save') }}
            </DeniedButton>
            <button v-if="dirty" class="btn btn-ghost btn-sm" :disabled="saving" @click="resetDraft">{{ t('kb.config.discard') }}</button>
          </div>
          <p class="text-xs text-base-content/40">{{ t('kb.config.poweredBy') }}</p>
        </template>
      </div>
    </section>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { getKBConfigSchema, setKBConfigOverrides, type KBSettingView } from '../../api/kb'
import { useAsyncPage } from '../../ui/useAsyncPage'
import { useProject } from '../../stores/project'
import { useAuth } from '../../stores/auth'
import { rbacDeniedText } from '../../ui/labels'
import { toast } from '../../ui/feedback'
import PageSkeleton from '../../ui/PageSkeleton.vue'
import ErrorState from '../../ui/ErrorState.vue'
import DeniedButton from '../../ui/DeniedButton.vue'

const { t } = useI18n()
const project = useProject()
const auth = useAuth()

// Engine group keys → four UI buckets. The catalog itself (keys, defaults,
// options) is never restated here: only grouping labels are host copy.
const GROUPS = [
  { key: 'code', label: 'kb.config.groupCode', groups: ['models', 'foundation', 'transform'] },
  { key: 'retrieval', label: 'kb.config.groupRetrieval', groups: ['retrieval'] },
  { key: 'performance', label: 'kb.config.groupPerformance', groups: ['ingest'] },
  { key: 'advanced', label: 'kb.config.groupAdvanced', groups: ['intent'] },
] as const
const activeGroup = ref<string>('all')

const { data, loading, error, reload } = useAsyncPage(async () => {
  const projectId = project.projectId || 0
  if (!projectId) return { project_id: 0, settings: [] as KBSettingView[], locks: [] as { reason: string; setting: string; managed_by: string }[] }
  const { data: schema } = await getKBConfigSchema(projectId)
  return schema
}, { watchDeps: () => project.projectId })

const visibleSettings = computed(() => {
  const rows = data.value?.settings || []
  if (activeGroup.value === 'all') return rows
  const group = GROUPS.find((g) => g.key === activeGroup.value)
  return rows.filter((row) => (group?.groups as readonly string[] || []).includes(row.group))
})
const hostOnlyLocks = computed(() => (data.value?.locks || []).filter((lock) => !lock.setting))
const reasonText = (reason: string) =>
  t(reason === 'intent_deep_rag' ? 'kb.config.lockedIntent' : 'kb.config.lockedMemory')

// ---------- Project override editors (PUT /kb/config/overrides) ----------
// The catalog stays server-owned: only the override column is editable, and a
// host-lock row keeps its typed reason without an editor. auth.can passes
// admins through; non-admin writes need kb:write in the selected project.
const canSave = computed(() => auth.can('kb:write'))
const saveDeniedText = rbacDeniedText(['kb:write'])
const saving = ref(false)
const draft = ref<Record<string, string>>({})

function resetDraft() {
  const next: Record<string, string> = {}
  for (const row of data.value?.settings || []) next[row.key] = row.project_override || ''
  draft.value = next
}
watch(data, resetDraft, { immediate: true })
const dirty = computed(() =>
  (data.value?.settings || []).some((row) =>
    (draft.value[row.key] ?? row.project_override ?? '') !== (row.project_override || ''),
  ),
)

async function save() {
  const projectId = project.projectId
  if (!projectId || !canSave.value || !dirty.value || saving.value) return
  const values: Record<string, string> = {}
  for (const row of data.value?.settings || []) {
    if (row.locked_reason) continue
    const next = draft.value[row.key] ?? row.project_override ?? ''
    if (next !== (row.project_override || '')) values[row.key] = next
  }
  if (!Object.keys(values).length) return
  saving.value = true
  try {
    await setKBConfigOverrides(projectId, values)
    toast(t('kb.config.saved'), 'success')
    await reload()
  } catch {
    // Interceptor already toasted; keep the draft so the user can retry.
  } finally {
    saving.value = false
  }
}
</script>
