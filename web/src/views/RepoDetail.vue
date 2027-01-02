<template>
  <div>
    <PageSkeleton v-if="loading" variant="detail" />
    <ErrorState v-else-if="error" :error="error" :title="t('repoDetail.loadFailed')" @retry="reload" />
    <!-- Unresolvable :key (deleted repo / mistyped key) is 404 semantics, same contract as ProjectDetail -->
    <NotFoundState
      v-else-if="!repo"
      :title="t('repoDetail.notFoundTitle')"
      :desc="t('repoDetail.notFoundDesc', { key: keyParam })"
      :back-to="{ to: '/materials/repos', text: t('repoDetail.backToList') }"
    />
    <template v-else>
      <div class="breadcrumbs text-sm mb-3">
        <ul>
          <li><router-link to="/materials/repos">{{ t('menu.repos') }}</router-link></li>
          <li class="opacity-60" aria-current="page"><KeyBadge>{{ repo.key }}</KeyBadge> {{ repo.name }}</li>
        </ul>
      </div>

      <!-- Header card: key (copyable) + name + project + URL + counts + write actions.
           Edit/delete live here only — the list page has no per-row actions. -->
      <div class="card bg-base-100 shadow-sm mb-4">
        <div class="card-body p-4 gap-3">
          <div class="flex items-center gap-2 flex-wrap min-w-0">
            <button
              class="badge badge-ghost badge-sm font-mono cursor-pointer"
              :title="t('common.copyKey', { key: repo.key })"
              :aria-label="t('common.copyKey', { key: repo.key })"
              @click="copyKey"
            >{{ repo.key }}</button>
            <h3 class="text-lg font-bold">{{ repo.name }}</h3>
            <span v-if="repo.project_name" class="badge badge-sm badge-outline">{{ repo.project_name }}</span>
            <span v-else class="badge badge-sm badge-ghost">{{ t('label.unlinkedProject') }}</span>
            <div class="ml-auto flex items-center gap-2">
              <DeniedButton
                class="btn btn-sm"
                :denied="!canWrite"
                :denied-reason="deniedText"
                @click="openEdit"
              >{{ t('repoDetail.edit') }}</DeniedButton>
              <DeniedButton
                class="btn btn-sm btn-ghost text-error"
                :denied="!canWrite"
                :denied-reason="deniedText"
                @click="del"
              >{{ t('repoDetail.del') }}</DeniedButton>
              <router-link class="btn btn-sm btn-ghost" to="/materials/repos">{{ t('repoDetail.backToList') }}</router-link>
            </div>
          </div>

          <div>
            <div class="text-xs text-base-content/50">{{ t('repoDetail.metaUrl') }}</div>
            <div class="w-full max-w-full break-all whitespace-normal font-mono text-xs" :title="repo.url">{{ repo.url }}</div>
          </div>

          <div class="stats stats-vertical sm:stats-horizontal shadow-sm bg-base-200/50">
            <div class="stat">
              <div class="stat-title text-xs">{{ t('repoDetail.metaFiles') }}</div>
              <div class="stat-value text-2xl text-primary">{{ repo.file_count ?? 0 }}</div>
            </div>
            <div class="stat">
              <div class="stat-title text-xs">{{ t('repoDetail.metaApis') }}</div>
              <div class="stat-value text-2xl text-primary">{{ repo.api_count ?? 0 }}</div>
            </div>
            <div class="stat">
              <div class="stat-title text-xs">{{ t('repoDetail.metaDatabases') }}</div>
              <div class="stat-value text-2xl">{{ repo.db_count ?? 0 }}</div>
            </div>
          </div>
        </div>
      </div>

      <!-- Two tabs: repository knowledge (replaces the old KB modal) and browse code
           (replaces the right-hand drawer). ?tab= is shareable and mirrored into the URL. -->
      <div class="card bg-base-100 shadow-sm">
        <div class="card-body p-4 gap-3">
          <div
            ref="tablistEl"
            role="tablist"
            class="tabs tabs-bordered"
            :aria-label="t('repoDetail.tablistAria')"
            @keydown="onTablistKeydown"
          >
            <button
              id="tab-knowledge"
              role="tab"
              class="tab"
              aria-controls="panel-knowledge"
              :class="{ 'tab-active': tab === 'knowledge' }"
              :aria-selected="tab === 'knowledge' ? 'true' : 'false'"
              @click="setTab('knowledge')"
            >{{ t('repoDetail.tabKnowledge') }}</button>
            <button
              id="tab-code"
              role="tab"
              class="tab"
              aria-controls="panel-code"
              :class="{ 'tab-active': tab === 'code' }"
              :aria-selected="tab === 'code' ? 'true' : 'false'"
              @click="setTab('code')"
            >{{ t('repoDetail.tabBrowse') }}</button>
          </div>

          <section
            v-if="tab === 'knowledge'"
            id="panel-knowledge"
            role="tabpanel"
            aria-labelledby="tab-knowledge"
            :aria-label="t('repoDetail.knowledgePanelAria')"
          >
            <div v-if="docsLoading" class="py-8 flex items-center justify-center gap-2" role="status">
              <span class="loading loading-spinner"></span><span class="text-sm text-base-content/50">{{ t('common.loading') }}</span>
            </div>
            <ErrorState
              v-else-if="docsError"
              :error="docsError"
              :title="t('repoDetail.knowledgeLoadFailed')"
              @retry="loadDocs"
            />
            <template v-else-if="docs.length">
              <div role="tablist" class="tabs tabs-bordered mb-2" :aria-label="t('repoDetail.docTabs')">
                <button
                  v-for="d in docs"
                  :key="d.kind"
                  role="tab"
                  class="tab"
                  :class="{ 'tab-active': activeKind === d.kind }"
                  :aria-selected="activeKind === d.kind ? 'true' : 'false'"
                  @click="activeKind = d.kind"
                >{{ kindLabel(d.kind) }}</button>
              </div>
              <pre class="text-xs whitespace-pre-wrap bg-base-200 rounded p-3 max-h-[60vh] overflow-auto">{{ activeDoc?.content }}</pre>
            </template>
            <div v-else class="alert alert-info flex-col items-start gap-2">
              <span class="text-sm">{{ t('repoDetail.knowledgeEmpty') }}</span>
              <button class="btn btn-sm" @click="goSelect">{{ t('repoDetail.knowledgeEmptyCta') }}</button>
            </div>
          </section>

          <section
            v-else
            id="panel-code"
            role="tabpanel"
            aria-labelledby="tab-code"
            :aria-label="t('repoDetail.browsePanelAria')"
          >
            <div v-if="!Number(repo.file_count || 0)" class="alert alert-info flex-col items-start gap-2 mb-3">
              <span class="text-sm">{{ t('repoDetail.browseEmpty') }}</span>
              <button class="btn btn-sm" @click="goSelect">{{ t('repoDetail.browseEmptyCta') }}</button>
            </div>
            <!-- The inline panel needs a definite height: the drawer used to get it from .modal-box. -->
            <div class="h-[70vh] min-h-[28rem] rounded-box border border-base-200 overflow-hidden">
              <RepoBrowser
                :open="true"
                inline
                :repo-id="repo.id"
                :repo-name="repo.name"
                :initial-path="queryPath"
                :initial-line="queryLine"
              />
            </div>
          </section>
        </div>
      </div>
    </template>

    <!-- Edit form: reuse the list's register/edit contract (useForm + AppModal + FolderPicker).
         The token is never sent back in clear text; leaving it empty keeps the stored value. -->
    <AppModal :open="editDlg" :title="t('repoDetail.editTitle')" max-w="max-w-xl" @close="editDlg = false">
      <div class="flex flex-col gap-3">
        <p class="text-xs text-base-content/40 -mt-2">{{ t('repo.requiredHint') }}</p>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('repo.colProject') }}</legend>
          <select v-model="form.project_id" class="select select-bordered w-full">
            <option v-for="p in projects" :key="p.id" :value="p.id">{{ p.name }}</option>
          </select>
        </fieldset>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('repo.colName') }}<span class="text-error" aria-hidden="true">*</span></legend>
          <input
            v-model="form.name"
            class="input input-bordered w-full"
            :class="{ 'input-error': errors.name }"
            :aria-invalid="!!errors.name"
          />
          <p v-if="errors.name" class="text-xs text-error mt-1" role="alert">{{ t('repo.errName') }}</p>
        </fieldset>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('repo.urlLegend') }}<span class="text-error" aria-hidden="true">*</span></legend>
          <div class="join w-full">
            <input
              v-model="form.url"
              class="input input-bordered join-item w-full"
              :placeholder="t('repo.urlPh')"
              :class="{ 'input-error': errors.url }"
              :aria-invalid="!!errors.url"
            />
            <button class="btn join-item" type="button" :title="t('repo.browseTitle')" @click="browseDlg = true">{{ t('scan.browse') }}</button>
          </div>
          <p v-if="errors.url" class="text-xs text-error mt-1" role="alert">{{ t(errors.url) }}</p>
        </fieldset>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('repoDetail.tokenLegend') }}</legend>
          <input v-model="form.token" type="password" class="input input-bordered w-full" :placeholder="t('repoDetail.tokenPh')" />
        </fieldset>
        <div class="grid grid-cols-12 cols-1 sm:cols-2 gap-3">
          <fieldset class="fieldset">
            <legend class="fieldset-legend">{{ t('repoDetail.branchLegend') }}</legend>
            <input v-model="form.branch_strategy" class="input input-bordered w-full" placeholder="trunk-based / gitflow" />
          </fieldset>
          <fieldset class="fieldset">
            <legend class="fieldset-legend">{{ t('repoDetail.defaultBranchLegend') }}</legend>
            <input v-model="form.default_branch" class="input input-bordered w-full" placeholder="main" />
          </fieldset>
        </div>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('repoDetail.descLegend') }}</legend>
          <textarea v-model="form.description" class="textarea textarea-bordered w-full"></textarea>
        </fieldset>
      </div>
      <div class="modal-action">
        <button class="btn" @click="editDlg = false">{{ t('common.cancel') }}</button>
        <button class="btn btn-primary" :disabled="saving" @click="save">
          <span v-if="saving" class="loading loading-spinner loading-sm"></span>{{ t('repo.save') }}
        </button>
      </div>
      <FolderPicker :open="browseDlg" :initial="form.url" @close="browseDlg = false" @pick="form.url = $event" />
    </AppModal>
  </div>
</template>

<script setup lang="ts">
// RepoDetail (/materials/repos/:key): the shareable repository home. The route addresses
// the repo by its human key; repoByKey resolves it against the cached bare /repos rows
// (_skipProject so a repo outside the selected project still resolves). Two tabs replace
// the old KB modal and the code-browsing drawer; edit/delete live only in the header.
import { computed, defineAsyncComponent, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { api, errMsg } from '../api/http'
import { toast, confirmDialog } from '../ui/feedback'
import { copyText } from '../ui/clipboard'
import { repoByKey } from '../ui/entityKeys'
import { useAsyncPage } from '../ui/useAsyncPage'
import { useForm } from '../ui/useForm'
import { useAuth } from '../stores/auth'
import { rbacDeniedText } from '../ui/labels'
import PageSkeleton from '../ui/PageSkeleton.vue'
import ErrorState from '../ui/ErrorState.vue'
import NotFoundState from '../ui/NotFoundState.vue'
import KeyBadge from '../ui/KeyBadge.vue'
import AppModal from '../ui/AppModal.vue'
import DeniedButton from '../ui/DeniedButton.vue'
import FolderPicker from '../ui/FolderPicker.vue'

// Keep shiki in the detail route's async chunk (same code-splitting shape as the old drawer).
const RepoBrowser = defineAsyncComponent(() => import('../ui/RepoBrowser.vue'))

const route = useRoute()
const router = useRouter()
const { t, te } = useI18n()

const auth = useAuth()
const canWrite = computed(() => auth.can('material:write'))
const deniedText = rbacDeniedText(['material:write'])

const keyParam = computed(() => String(route.params.key || ''))
const { data: pageData, loading, error, reload } = useAsyncPage(async () => {
  const row = await repoByKey(keyParam.value)
  return row ? { repo: row } : null
}, { watchDeps: () => keyParam.value })
const repo = computed(() => pageData.value?.repo || null)

// ---------- Tab state (?tab=knowledge|code, mirrored for sharing) ----------
// Code-jump deep links add ?path=<repo-relative>&line=<n>. A path forces the
// browse tab so a link opened in a new tab lands on the code immediately.
type Tab = 'knowledge' | 'code'
const normalizeTab = (v: unknown): Tab => v === 'code' ? 'code' : 'knowledge'
const queryPath = computed(() => {
  const v = route.query.path
  return typeof v === 'string' ? v : Array.isArray(v) ? String(v[0] ?? '') : ''
})
const queryLine = computed(() => {
  const v = route.query.line
  const n = Number(Array.isArray(v) ? v[0] : v)
  return Number.isSafeInteger(n) && n > 0 ? n : 0
})
const tab = ref<Tab>(queryPath.value ? 'code' : normalizeTab(route.query.tab))
watch(queryPath, (v) => { if (v) tab.value = 'code' })
const tablistEl = ref<HTMLElement>()
function setTab(next: Tab) {
  tab.value = next
}
watch(tab, (v) => {
  router.replace({ query: { ...route.query, tab: v === 'knowledge' ? undefined : 'code' } })
})
watch(() => route.query.tab, (v) => {
  const next = normalizeTab(Array.isArray(v) ? v[0] : v)
  if (next !== tab.value) tab.value = next
})
// Arrow-key switching: the tablist owns focus movement, the click handler owns state.
function onTablistKeydown(e: KeyboardEvent) {
  if (e.key !== 'ArrowRight' && e.key !== 'ArrowLeft') return
  e.preventDefault()
  const btns = Array.from(tablistEl.value?.querySelectorAll<HTMLButtonElement>('button[role="tab"]') || [])
  if (!btns.length) return
  const idx = btns.indexOf(document.activeElement as HTMLButtonElement)
  const next = e.key === 'ArrowRight' ? (idx + 1 + btns.length) % btns.length : (idx - 1 + btns.length) % btns.length
  btns[next]?.focus()
  btns[next]?.click()
}

// ---------- Knowledge docs (GET /repos/:id/kb), loaded per resolved repo ----------
interface Doc { kind: string; content: string }
const docs = ref<Doc[]>([])
const docsLoading = ref(false)
const docsError = ref<any>(null)
const activeKind = ref('')
let docsSeq = 0

async function loadDocs() {
  const id = repo.value?.id
  if (!id) {
    docs.value = []
    return
  }
  const my = ++docsSeq
  docsLoading.value = true
  docsError.value = null
  try {
    const { data } = await api.get(`/repos/${id}/kb`, { _silent: true })
    if (my !== docsSeq) return
    docs.value = Array.isArray(data) ? data : []
    activeKind.value = docs.value[0]?.kind || ''
  } catch (e) {
    if (my === docsSeq) docsError.value = e
  } finally {
    if (my === docsSeq) docsLoading.value = false
  }
}
watch(() => repo.value?.id, () => { void loadDocs() }, { immediate: true })
const activeDoc = computed(() => docs.value.find((d) => d.kind === activeKind.value) || docs.value[0])
function kindLabel(kind: string) {
  const key = `repoDetail.kind.${kind}`
  return te(key) ? t(key) : kind
}

// Empty-state CTA: return to the list with the repo preselected so the bulk bar opens.
// No per-row action is reintroduced on the list (the unified-interaction ruling).
function goSelect() {
  router.push({ path: '/materials/repos', query: { select: keyParam.value } })
}

async function copyKey() {
  if (!repo.value?.key) return
  const ok = await copyText(repo.value.key)
  toast(ok ? t('common.copied') : t('common.copyFailed'), ok ? 'success' : 'error')
}

// ---------- Header edit / delete (material:write only) ----------
const projects = ref<any[]>([])
onMounted(() => {
  api.get('/projects', { _silent: true }).then(({ data }: any) => {
    projects.value = data || []
  }).catch(() => { /* the project select degrades to the values already on the row */ })
})

const editDlg = ref(false)
const browseDlg = ref(false)
const { form, errors, submitting: saving, run, reset } = useForm(
  {
    name: [{ type: 'required', msg: 'name' }],
    url: [
      { type: 'required', msg: 'repo.errUrl' },
      { type: 'pattern', value: /^(https?:\/\/|\/|\w)/, msg: 'repo.urlPh' },
    ],
  },
  { id: null as number | null, project_id: null as number | null, name: '', url: '', token: '', branch_strategy: '', default_branch: 'main', description: '' },
)

function openEdit() {
  const r = repo.value
  if (!r) return
  reset({
    id: r.id,
    project_id: r.project_id ?? null,
    name: r.name || '',
    url: r.url || '',
    token: '',
    branch_strategy: r.branch_strategy || '',
    default_branch: r.default_branch || 'main',
    description: r.description || '',
  })
  editDlg.value = true
}

async function save() {
  if (!canWrite.value || !repo.value) return
  await run(async () => {
    try {
      await api.put(`/repos/${repo.value!.id}`, form)
      editDlg.value = false
      toast(t('repoDetail.savedToast'), 'success')
      await reload()
    } catch (e) {
      toast(errMsg(e), 'error')
    }
  })
}

async function del() {
  if (!canWrite.value || !repo.value) return
  const name = repo.value.name
  if (!(await confirmDialog(t('repoDetail.deleteConfirm', { name }), undefined, { tone: 'danger' }))) return
  try {
    await api.delete(`/repos/${repo.value.id}`)
    await router.push('/materials/repos')
  } catch (e) {
    toast(errMsg(e), 'error')
  }
}
</script>
