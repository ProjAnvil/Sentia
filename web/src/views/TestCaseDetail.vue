<template>
  <div class="max-w-5xl mx-auto">
    <router-link to="/test-cases" class="btn btn-sm btn-ghost mb-3">← {{ t('tc.backToList') }}</router-link>
    <PageSkeleton v-if="loading" variant="detail" />
    <ErrorState v-else-if="error" :error="error" :title="t('tc.loadFailed')" @retry="reload" />
    <NotFoundState v-else-if="notFound || !data" :title="t('tc.notFound')" :desc="t('tc.unavailable')" />
    <article v-else class="card bg-base-100 shadow-sm">
      <div class="card-body p-5">
        <h1 class="text-lg font-bold break-words">{{ data.row.title || t('tc.detailTitle') }}</h1>
        <TestCaseDetailBody :row="data.row" :busy="busy" @edit="editing = true">
          <template #feature>
            <a v-if="data.href" :href="data.href" class="link link-primary" target="_blank" rel="noopener"
              :title="t('common.opensInNewTab')">{{ data.label }}</a>
            <span v-else>{{ data.label || t('fd.none') }}</span>
          </template>
          <template #actions>
            <DeniedButton class="btn btn-sm btn-outline btn-success" :denied="!canWrite" :denied-reason="deniedText"
              :disabled="busy" @click="apply('pass')">{{ t('tc.bulkPass') }}</DeniedButton>
            <DeniedButton class="btn btn-sm btn-outline btn-error" :denied="!canWrite" :denied-reason="deniedText"
              :disabled="busy" @click="apply('fail')">{{ t('tc.bulkFail') }}</DeniedButton>
            <DeniedButton class="btn btn-sm btn-ghost text-error ml-auto" :denied="!canWrite" :denied-reason="deniedText"
              :disabled="busy" @click="apply('delete')">{{ t('tc.del') }}</DeniedButton>
          </template>
        </TestCaseDetailBody>
      </div>
      <TestCaseDialog v-if="canWrite" :open="editing" :case-id="data.row.id" @close="editing = false" @saved="editing = false; reload()" />
    </article>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { getFeature, updateTestCaseResult } from '../api/features'
import { api } from '../api/http'
import { getTestCase } from '../api/testCases'
import { useAuth } from '../stores/auth'
import DeniedButton from '../ui/DeniedButton.vue'
import ErrorState from '../ui/ErrorState.vue'
import NotFoundState from '../ui/NotFoundState.vue'
import PageSkeleton from '../ui/PageSkeleton.vue'
import TestCaseDialog from '../ui/TestCaseDialog.vue'
import { projectKeyOf } from '../ui/entityKeys'
import { confirmDialog, toast } from '../ui/feedback'
import { rbacDeniedText } from '../ui/labels'
import { useAsyncPage } from '../ui/useAsyncPage'
import TestCaseDetailBody from './TestCaseDetailBody.vue'

const { t } = useI18n()
const auth = useAuth()
const canWrite = computed(() => auth.can('testcase:write'))
const deniedText = rbacDeniedText(['testcase:write'])
const router = useRouter()
const route = useRoute()
const key = computed(() => String(route.params.tkey))
const editing = ref(false)
const busy = ref(false)
watch(key, () => { editing.value = false })

const { data, error, loading, notFound, reload } = useAsyncPage(async () => {
  const row = await getTestCase(key.value)
  if (!row) return null
  const feature = row.feature_id ? await getFeature(row.feature_id).then(r => r.data).catch(() => null) : null
  const pkey = feature?.project_id && feature.key ? await projectKeyOf(feature.project_id) : null
  const label = [feature?.key, feature?.title].filter(Boolean).join(' ') || (row.feature_id ? `#${row.feature_id}` : '')
  return { row, label, href: pkey ? `/projects/${pkey}/features/${feature.key}` : null }
}, { watchDeps: () => key.value })

async function apply(action: 'pass' | 'fail' | 'delete') {
  const row = data.value?.row
  if (!row || !canWrite.value || busy.value) return
  busy.value = true
  try {
    if (action === 'delete') {
      const ok = await confirmDialog(t('tc.deleteConfirm', { title: row.title }), t('tc.del'),
        { confirmText: t('tc.del'), tone: 'danger' })
      if (!ok || row !== data.value?.row || !canWrite.value) return
      await api.delete(`/test-cases/${row.id}`)
      if (row === data.value?.row) await router.replace('/test-cases')
    } else {
      await updateTestCaseResult(row.id, { ...row, result: action })
      row.result = action
      toast(t('fd.savedToast'), 'success')
    }
  } catch {
    // The HTTP interceptor reports failed writes; keep the last saved result.
  } finally {
    busy.value = false
  }
}
</script>
