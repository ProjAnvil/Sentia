<template>
  <div>
    <PageSkeleton v-if="loading" variant="detail" />
    <ErrorState v-else-if="error" :error="error" :title="t('designDetail.loadFailed')" @retry="load" />
    <NotFoundState
      v-else-if="!meta"
      :title="t('designDetail.notFoundTitle')"
      :desc="t('designDetail.notFoundDesc', { id: designId })"
      :back-to="{ to: listPath, text: t('designDetail.backToList') }"
    />
    <template v-else>
      <div class="breadcrumbs text-sm mb-3">
        <ul>
          <li>{{ t('menu.design') }}</li>
          <li><router-link :to="listPath">{{ t(listTitleKey) }}</router-link></li>
          <li class="opacity-60" aria-current="page">{{ meta.design_id }}</li>
        </ul>
      </div>

      <!-- Identity card: DS id, title, kind, status, source -->
      <div class="card bg-base-100 shadow-sm mb-4">
        <div class="card-body p-4 gap-3">
          <div class="flex items-center gap-2 flex-wrap min-w-0">
            <button
              class="badge badge-ghost badge-sm font-mono cursor-pointer"
              :title="t('designDetail.copyId')"
              :aria-label="t('designDetail.copyId')"
              data-testid="design-id"
              @click="copyId"
            >{{ meta.design_id }}</button>
            <h3 class="text-lg font-bold">{{ title || '—' }}</h3>
            <span class="badge badge-sm badge-outline">{{ t(KIND_LABEL_KEY[meta.kind]) }}</span>
            <span class="badge badge-sm" :class="STATUS_BADGE_CLASS[status]">{{ t(STATUS_LABEL_KEY[status]) }}</span>
            <div class="ml-auto flex items-center gap-2">
              <router-link class="btn btn-sm btn-ghost" :to="listPath">{{ t('designDetail.backToList') }}</router-link>
            </div>
          </div>
          <div class="grid grid-cols-12 cols-1 sm:cols-2 md:grid-cols-12 md:cols-4 gap-3 text-xs">
            <div><div class="text-base-content/50">{{ t('designDetail.kind') }}</div><div>{{ t(KIND_LABEL_KEY[meta.kind]) }}</div></div>
            <div><div class="text-base-content/50">{{ t('designDetail.source') }}</div><div>{{ meta.source === 'ai' ? t('designDetail.sourceAi') : t('designDetail.sourceManual') }}</div></div>
            <div><div class="text-base-content/50">{{ t('designDetail.createdAt') }}</div><div>{{ fmtTime(meta.created_at) }}</div></div>
            <div><div class="text-base-content/50">{{ t('designDetail.updatedAt') }}</div><div>{{ fmtTime(meta.updated_at) }}</div></div>
          </div>
        </div>
      </div>

      <!-- Status card: one status per design, with the enum's allowed transitions -->
      <div class="card bg-base-100 shadow-sm mb-4">
        <div class="card-body p-4 gap-3">
          <h4 class="font-semibold text-sm">{{ t('designDetail.statusTitle') }}</h4>
          <p class="text-xs text-base-content/60">{{ t(STATUS_HINT_KEY[status]) }}</p>
          <div class="flex items-center gap-2 flex-wrap">
            <DeniedButton
              v-for="next in STATUS_TRANSITIONS[status]"
              :key="next"
              class="btn btn-sm"
              :class="next === 'confirmed' ? 'btn-primary' : 'btn-outline'"
              :denied="!canWrite"
              :denied-reason="deniedText"
              :disabled="statusBusy"
              @click="changeStatus(next)"
            >{{ t(`designDetail.action.${next}`) }}</DeniedButton>
            <span v-if="statusBusy" class="loading loading-spinner loading-sm"></span>
          </div>
        </div>
      </div>

      <!-- Version iteration: one design, many versions. A new version makes the old one outdated. -->
      <div class="card bg-base-100 shadow-sm mb-4">
        <div class="card-body p-4 gap-3">
          <div class="flex items-center gap-2 flex-wrap">
            <h4 class="font-semibold text-sm">{{ t('designDetail.versionsTitle') }}</h4>
            <span class="text-xs text-base-content/50">{{ t('designDetail.versionsHint') }}</span>
            <DeniedButton
              class="btn btn-sm btn-outline ml-auto"
              :denied="!canWrite || !currentVersion"
              :denied-reason="deniedText"
              :disabled="versionBusy"
              data-testid="design-new-version"
              @click="createVersion"
            >{{ t('designDetail.newVersion') }}</DeniedButton>
          </div>
          <div v-if="!versions.length" class="text-xs text-base-content/50">{{ t('designDetail.versionsEmpty') }}</div>
          <div v-else class="overflow-x-auto">
            <table class="table table-sm" data-testid="design-version-table">
              <thead>
                <tr>
                  <th>{{ t('designDetail.versionsTitle') }}</th>
                  <th>{{ t('designs.status') }}</th>
                  <th>{{ t('designDetail.versionCreatedAt') }}</th>
                  <th></th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="v in versions" :key="v.id" :class="viewingRefId === v.ref_id ? 'bg-base-200' : ''">
                  <td>
                    <span class="font-mono text-xs">{{ t('designDetail.versionLabel', { n: v.version }) }}</span>
                    <span v-if="v.is_current" class="badge badge-sm badge-success ml-2">{{ t('designDetail.versionCurrent') }}</span>
                    <span v-else class="badge badge-sm badge-ghost ml-2">{{ t('designDetail.versionOutdated') }}</span>
                    <span v-if="viewingRefId === v.ref_id" class="text-xs text-base-content/50 ml-2">{{ t('designDetail.versionViewing') }}</span>
                  </td>
                  <td><span class="badge badge-sm" :class="STATUS_BADGE_CLASS[normalizeDesignStatus(v.status)]">{{ t(STATUS_LABEL_KEY[normalizeDesignStatus(v.status)]) }}</span></td>
                  <td class="text-xs">{{ fmtTime(v.created_at) }}</td>
                  <td class="text-right">
                    <button class="btn btn-xs btn-ghost" @click="viewVersion(v)">{{ t('designDetail.versionView') }}</button>
                    <DeniedButton
                      v-if="v.status !== 'confirmed'"
                      class="btn btn-primary btn-outline btn-sm min-h-10"
                      :denied="!canWrite"
                      :denied-reason="deniedText"
                      :disabled="versionBusy"
                      data-testid="design-version-confirm"
                      @click="confirmVersion(v)"
                    >{{ t('designDetail.versionConfirm') }}</DeniedButton>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </div>
      </div>

      <!-- Metadata + content -->
      <div class="card bg-base-100 shadow-sm">
        <div class="card-body p-4 gap-4">
          <h4 class="font-semibold text-sm">{{ t('designDetail.metaTitle') }}</h4>
          <div class="grid grid-cols-12 cols-1 sm:cols-2 md:grid-cols-12 md:cols-3 gap-3 text-xs">
            <div v-if="detail?.repo_id">
              <div class="text-base-content/50">{{ t('designDetail.repo') }}</div>
              <div>{{ repoName(detail.repo_id) }}</div>
            </div>
            <div v-if="detail?.database_id">
              <div class="text-base-content/50">{{ t('designDetail.database') }}</div>
              <div>{{ dbName(detail.database_id) }}</div>
            </div>
            <div v-if="detail?.code">
              <div class="text-base-content/50">{{ t('designDetail.code') }}</div>
              <div><code>{{ detail.code }}</code></div>
            </div>
            <div v-if="detail?.key_pattern">
              <div class="text-base-content/50">{{ t('designDetail.keyPattern') }}</div>
              <div><code>{{ detail.key_pattern }}</code></div>
            </div>
            <div v-if="detail?.endpoint">
              <div class="text-base-content/50">{{ t('designDetail.endpoint') }}</div>
              <div><code>{{ detail.method }} {{ detail.endpoint }}</code></div>
            </div>
            <div class="col-span-2 md:col-span-3">
              <div class="text-base-content/50">{{ t('designDetail.description') }}</div>
              <div class="whitespace-pre-wrap">{{ detail?.description || detail?.note || t('designDetail.noDescription') }}</div>
            </div>
          </div>

          <div v-if="!detail" class="alert alert-warning text-sm">{{ t('designDetail.tombstone') }}</div>

          <!-- DB design: SQL DDL editor (Monaco, lazy, syntax highlighted, editable) -->
          <template v-else-if="meta.kind === 'db'">
            <div class="divider my-1"></div>
            <div class="flex items-center gap-2 flex-wrap">
              <h4 class="font-semibold text-sm">{{ t('designDetail.sqlTitle') }}</h4>
              <span class="text-xs text-base-content/50">{{ t('designDetail.sqlHint') }}</span>
              <button
                class="btn btn-sm btn-primary ml-auto btn-outline min-h-10"
                :disabled="saving || !canWrite"
                @click="saveContent"
              >
                <span v-if="saving" class="loading loading-spinner loading-xs"></span>{{ t('designDetail.save') }}
              </button>
            </div>
            <p v-if="sqlSeeded" class="text-xs text-warning">{{ t('designDetail.sqlSeed') }}</p>
            <p v-if="editorFailed" class="text-xs text-warning">{{ t('designDetail.editorFallback') }}</p>
            <CodeEditor
              v-model="sqlText"
              language="sql"
              :read-only="!canWrite"
              height="28rem"
              @error="editorFailed = true"
            />
            <details class="border border-base-200 rounded-box">
              <summary class="text-xs cursor-pointer select-none px-3 py-2">{{ t('designDetail.rawJsonTitle') }}</summary>
              <pre class="text-xs font-mono whitespace-pre-wrap p-3 m-0 overflow-auto min-h-32 max-h-64">{{ detail.tables_json || '—' }}</pre>
            </details>
          </template>

          <!-- Enum design: values as key/value pairs, not a raw JSON blob -->
          <template v-else-if="meta.kind === 'enum'">
            <div class="divider my-1"></div>
            <h4 class="font-semibold text-sm">{{ t('designDetail.enumTitle') }}</h4>
            <div class="overflow-x-auto border border-base-200 rounded-box">
              <table class="table table-sm" data-testid="enum-values-table">
                <thead>
                  <tr>
                    <th class="w-1/3">{{ t('designDetail.enumKey') }}</th>
                    <th>{{ t('designDetail.enumValue') }}</th>
                  </tr>
                </thead>
                <tbody>
                  <tr v-for="pair in enumPairs" :key="pair.key">
                    <td><code class="text-xs">{{ pair.key }}</code></td>
                    <td class="font-mono text-xs">{{ pair.value }}</td>
                  </tr>
                  <tr v-if="!enumPairs.length">
                    <td colspan="2" class="text-center text-base-content/50 py-6">{{ t('designDetail.enumEmpty') }}</td>
                  </tr>
                </tbody>
              </table>
            </div>
          </template>

          <!-- Cache design: structured fields (read-only detail) -->
          <template v-else-if="meta.kind === 'cache'">
            <div class="divider my-1"></div>
            <h4 class="font-semibold text-sm">{{ t('designDetail.cacheTitle') }}</h4>
            <div class="grid grid-cols-12 cols-1 sm:cols-2 md:grid-cols-12 md:cols-4 gap-3 text-xs">
              <div><div class="text-base-content/50">TTL</div><div>{{ detail.ttl || '—' }}</div></div>
              <div><div class="text-base-content/50">{{ t('designDetail.valueStruct') }}</div><div>{{ detail.value_struct || '—' }}</div></div>
              <div><div class="text-base-content/50">{{ t('designDetail.serialization') }}</div><div>{{ detail.serialization || '—' }}</div></div>
              <div><div class="text-base-content/50">{{ t('designDetail.scenario') }}</div><div>{{ detail.scenario || '—' }}</div></div>
            </div>
          </template>

          <!-- API design: parameter trees + JSON sample (shared with the list slide-over) -->
          <template v-else>
            <div class="divider my-1"></div>
            <h4 class="font-semibold text-sm">{{ t('designDetail.apiTitle') }}</h4>
            <ApiDetailContent :api-id="meta.ref_id" />
          </template>
        </div>
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
// Unified design detail page, addressed by DS design id (/design/:kind/:designId). One page for
// all four kinds: identity + status from /design/registry, content from the per-kind endpoint.
// The DB kind is the SQL answer to the JSON complaint: tables_json stays the machine-readable
// snapshot, ddl_sql is the highlighted, editable SQL DDL a human actually reads and maintains.
import { computed, defineAsyncComponent, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, errMsg } from '../../api/http'
import { toast, confirmDialog } from '../../ui/feedback'
import { copyText } from '../../ui/clipboard'
import { useAuth } from '../../stores/auth'
import { rbacDeniedText } from '../../ui/labels'
import PageSkeleton from '../../ui/PageSkeleton.vue'
import ErrorState from '../../ui/ErrorState.vue'
import NotFoundState from '../../ui/NotFoundState.vue'
import DeniedButton from '../../ui/DeniedButton.vue'
import ApiDetailContent from '../apis/ApiDetailContent.vue'
import { sqlFromTablesJson } from './sqlFromTables'
import { enumPairsOf } from './enumPairs'
import {
  DESIGN_ROUTES, KIND_LABEL_KEY, STATUS_BADGE_CLASS, STATUS_HINT_KEY, STATUS_LABEL_KEY,
  STATUS_TRANSITIONS, isDesignKind, normalizeDesignStatus,
  type DesignKind, type DesignRegistryRow, type DesignStatus, type DesignVersionRow,
} from './status'

// Monaco stays in its own lazy chunk: neither the design list nor this page's initial render
// pulls the ~2-3MB engine until an editor is actually mounted.
const CodeEditor = defineAsyncComponent(() => import('../../ui/CodeEditor.vue'))

const props = defineProps<{ kind: string; designId: string }>()
const { t } = useI18n()
const auth = useAuth()
const canWrite = computed(() => auth.can('entity:write'))
const deniedText = rbacDeniedText(['entity:write'])

const validKind = computed(() => isDesignKind(props.kind))
const kind = computed<DesignKind>(() => (validKind.value ? props.kind as DesignKind : 'db'))
const listPath = computed(() => DESIGN_ROUTES[kind.value].listPath)
const listTitleKey = computed(() => DESIGN_ROUTES[kind.value].titleKey)

const meta = ref<DesignRegistryRow | null>(null)
const detail = ref<any>(null)
const repos = ref<any[]>([])
const databases = ref<any[]>([])
const loading = ref(false)
const error = ref<any>(null)
const saving = ref(false)
const statusBusy = ref(false)
const editorFailed = ref(false)
const sqlText = ref('')
const sqlSeeded = ref(false)
const versions = ref<DesignVersionRow[]>([])
const viewingRefId = ref(0)
const versionBusy = ref(false)

const currentVersion = computed(() => versions.value.find((v) => v.is_current) || null)
const viewingVersion = computed(() => versions.value.find((v) => v.ref_id === viewingRefId.value) || null)
const status = computed<DesignStatus>(() => normalizeDesignStatus(viewingVersion.value?.status || meta.value?.status))
const enumPairs = computed(() => (meta.value?.kind === 'enum' ? enumPairsOf(detail.value?.values_json) : []))
const title = computed(() => {
  const d = detail.value
  if (!d) return meta.value?.design_id || ''
  return d.name || d.key_pattern || d.code || meta.value?.design_id || ''
})

const repoName = (id: number) => repos.value.find((r) => r.id === id)?.name || `#${id}`
const dbName = (id: number) => databases.value.find((d) => d.id === id)?.name || `#${id}`
const fmtTime = (v?: string) => {
  if (!v) return '—'
  const d = new Date(v)
  return Number.isNaN(d.getTime()) ? v : d.toLocaleString()
}

function sourceUrl(m: DesignRegistryRow): string {
  return `${DESIGN_ROUTES[m.kind].apiBase}/${viewingRefId.value || m.ref_id}`
}

function initEditors() {
  const d = detail.value
  if (!d) return
  if (meta.value?.kind === 'db') {
    sqlSeeded.value = !d.ddl_sql
    sqlText.value = d.ddl_sql || sqlFromTablesJson(d.tables_json || '')
  }
}

async function load() {
  if (!validKind.value) {
    meta.value = null
    return
  }
  loading.value = true
  error.value = null
  const previousRef = viewingRefId.value
  meta.value = null
  detail.value = null
  versions.value = []
  try {
    const { data: m } = await api.get(`/design/registry/${encodeURIComponent(props.designId)}`, { _silent: true })
    if (!m || m.kind !== props.kind) return // a DS id from another kind is not this page's entity
    meta.value = m
    viewingRefId.value = previousRef || m.ref_id
    const [rRes, dbRes, vRes] = await Promise.all([
      api.get('/repos', { _silent: true, _skipProject: true }).catch(() => ({ data: [] })),
      api.get('/databases', { _silent: true }).catch(() => ({ data: [] })),
      api.get(`/design/registry/${encodeURIComponent(props.designId)}/versions`, { _silent: true }).catch(() => ({ data: [] })),
    ])
    versions.value = Array.isArray(vRes.data) ? vRes.data : []
    repos.value = Array.isArray(rRes.data) ? rRes.data : []
    databases.value = Array.isArray(dbRes.data) ? dbRes.data : []
    // The registry row is the identity's source of truth: it outlives the source row
    // when a design is deleted or rejected. A 404 on the content endpoint is therefore
    // a tombstone (identity + status + warning note), not a page-level load failure.
    try {
      const dRes = await api.get(sourceUrl(m), { _silent: true })
      detail.value = dRes.data?.data || dRes.data || null
    } catch {
      detail.value = null
    }
    initEditors()
  } catch (e) {
    error.value = e
  } finally {
    loading.value = false
  }
}

watch(() => [props.kind, props.designId] as const, () => { void load() }, { immediate: true })

async function copyId() {
  if (!meta.value) return
  const ok = await copyText(meta.value.design_id)
  toast(ok ? t('common.copied') : t('common.copyFailed'), ok ? 'success' : 'error')
}

async function changeStatus(next: DesignStatus) {
  const v = viewingVersion.value
  if (!v || statusBusy.value) return
  statusBusy.value = true
  try {
    if (next === 'confirmed') {
      await api.put(`/design/versions/${v.id}/confirm`, {}, { _silent: true })
    } else {
      await api.put(`/design/versions/${v.id}/status`, { status: next }, { _silent: true })
    }
    toast(t('designDetail.statusChanged', { status: t(STATUS_LABEL_KEY[next]) }), 'success')
    await load()
  } catch (e) {
    toast(errMsg(e), 'error')
  } finally {
    statusBusy.value = false
  }
}

async function saveContent() {
  if (!meta.value || !detail.value || saving.value) return
  const d = detail.value
  const m = meta.value
  saving.value = true
  try {
    if (m.kind === 'db') {
      await api.put(`${DESIGN_ROUTES.db.apiBase}/${viewingRefId.value || m.ref_id}`, {
        id: d.id, repo_id: d.repo_id, database_id: d.database_id, name: d.name,
        description: d.description, tables_json: d.tables_json, ddl_sql: sqlText.value,
        status: d.status, source: d.source,
      }, { _silent: true })
      d.ddl_sql = sqlText.value
      sqlSeeded.value = false
    }
    toast(t('designDetail.saved'), 'success')
  } catch (e) {
    toast(errMsg(e), 'error')
  } finally {
    saving.value = false
  }
}

// Version iteration: viewing a version swaps the content pane without leaving the design page.
async function viewVersion(v: DesignVersionRow) {
  if (!meta.value || viewingRefId.value === v.ref_id) return
  viewingRefId.value = v.ref_id
  detail.value = null
  try {
    const dRes = await api.get(sourceUrl(meta.value), { _silent: true })
    detail.value = dRes.data?.data || dRes.data || null
  } catch {
    detail.value = null
  }
  initEditors()
}

async function createVersion() {
  if (!meta.value || versionBusy.value) return
  const ok = await confirmDialog(
    t('designDetail.newVersionConfirmText'),
    t('designDetail.newVersionConfirmTitle'),
  )
  if (!ok) return
  versionBusy.value = true
  try {
    const { data } = await api.post(
      `/design/registry/${encodeURIComponent(meta.value.design_id)}/versions`, {}, { _silent: true },
    )
    toast(t('designDetail.newVersionDone', { n: data.version }), 'success')
    await load()
  } catch (e) {
    toast(errMsg(e), 'error')
  } finally {
    versionBusy.value = false
  }
}

// Confirmation is always a human-triggered button; the AI surface only produces drafts.
async function confirmVersion(v: DesignVersionRow) {
  if (versionBusy.value) return
  const ok = await confirmDialog(
    t('designDetail.versionConfirmText', { n: v.version }),
    t('designDetail.versionConfirmTitle'),
  )
  if (!ok) return
  versionBusy.value = true
  try {
    await api.put(`/design/versions/${v.id}/confirm`, {}, { _silent: true })
    toast(t('designDetail.versionConfirmed', { n: v.version }), 'success')
    await load()
  } catch (e) {
    toast(errMsg(e), 'error')
  } finally {
    versionBusy.value = false
  }
}
</script>
