<template>
  <div>
    <!-- Four-state contract: skeleton / error (retry + go back) / not found (go back) / content -->
    <PageSkeleton v-if="loading" variant="detail" />
    <ErrorState v-else-if="error" :error="error" :title="t('defect.loadFailed')">
      <button class="btn btn-sm btn-outline" @click="reload">{{ t('defect.retry') }}</button>
      <button class="btn btn-sm" @click="router.push('/defects')">{{ t('defect.backToList') }}</button>
    </ErrorState>
    <NotFoundState
      v-else-if="notFound"
      :title="t('defect.notFoundTitle')"
      :desc="t('defect.notFoundDesc')"
      :back-to="{ text: t('defect.backToList'), to: '/defects' }"
    />

    <template v-else>
      <div class="breadcrumbs breadcrumbs-text-sm mb-3">
        <ul>
          <li><router-link to="/defects">{{ t('menu.defects') }}</router-link></li>
          <li class="opacity-60" aria-current="page"><KeyBadge>{{ defect.key }}</KeyBadge> {{ defect.title }}</li>
        </ul>
      </div>

      <!-- Header card: key + title + severity/status badges + linkage chips + flow actions -->
      <div class="card bg-base-100 shadow-sm">
        <div class="card-body p-4">
          <div class="flex items-start gap-3 flex-wrap">
            <div class="flex items-center gap-2 flex-wrap min-w-0">
              <h3 class="text-lg font-bold truncate"><KeyBadge class="align-middle">{{ defect.key }}</KeyBadge> {{ defect.title }}</h3>
              <StatusBadge :name="defectSeverityName(defect.severity)" :cls="defectSeverityBadgeClass(defect.severity)" />
              <StatusBadge :name="defectStatusName(defect.status)" :cls="defectStatusBadgeClass(defect.status)" />
            </div>
            <!-- Flow button group per the state machine (spec §11): server rejects illegal edges with 409 -->
            <div class="flex items-center gap-2 ml-auto flex-wrap">
              <DeniedButton
                v-for="b in flowButtons"
                :key="b.to"
                class="btn btn-sm"
                :class="b.cls"
                :denied="!canWrite"
                :denied-reason="deniedText"
                :disabled="transitioning === b.to"
                @click="transition(b.to)"
              >
                <span v-if="transitioning === b.to" class="loading loading-spinner loading-sm"></span>
                {{ b.label }}
              </DeniedButton>
              <DeniedButton
                class="btn btn-sm btn-outline"
                :denied="!canWrite"
                :denied-reason="deniedText"
                data-testid="defect-assign-btn"
                @click="openAssign"
              >{{ t('defect.assignBtn') }}</DeniedButton>
              <DeniedButton
                v-if="defect.status === 'open' || defect.status === 'in_progress'"
                class="btn btn-sm btn-error"
                :denied="!canWrite"
                :denied-reason="deniedText"
                data-testid="defect-reject-btn"
                @click="rejectDlg = true"
              >{{ t('defect.rejectBtn') }}</DeniedButton>
            </div>
          </div>

          <!-- Linkage chips (spec §11): feature / repo always (when set); pipeline run + test case only when non-zero.
               Labels prefer the carried title/name; keys resolve through jumpEntity's cached bridges on click.
               The FEATURE chip is a parent link → NEW BROWSER TAB (ruling #2, 2026-11-20). -->
          <div class="flex items-center gap-2 mt-2 flex-wrap">
            <a
              v-if="defect.feature_id && featureHref"
              class="badge badge-ghost badge-sm hover:badge-primary"
              :href="featureHref"
              target="_blank"
              rel="noopener"
              :title="t('common.opensInNewTab')"
            >{{ defect.feature_title || `#${defect.feature_id}` }}</a>
            <span
              v-else-if="defect.feature_id"
              class="badge badge-ghost badge-sm text-base-content/60"
              :title="t('defect.viewFeature')"
            >{{ defect.feature_title || `#${defect.feature_id}` }}</span>
            <button
              v-if="defect.repo_id"
              class="badge badge-ghost badge-sm hover:badge-primary"
              :title="t('defect.viewRepo')"
              @click="jumpEntity(router, 'repo', defect.repo_id, defect.repo_name)"
            >{{ defect.repo_name || `#${defect.repo_id}` }}</button>
            <button
              v-if="defect.pipeline_run_id"
              class="badge badge-ghost badge-sm hover:badge-primary cursor-pointer"
              :title="t('defect.viewPipeline')"
              @click="goPipeline"
            >{{ t('defect.pipelineChip', { key: pipelineKey || `#${defect.pipeline_run_id}` }) }}</button>
            <button
              v-if="defect.test_case_id"
              class="badge badge-ghost badge-sm hover:badge-primary"
              :title="t('defect.viewCase')"
              @click="jumpEntity(router, 'testcase', defect.test_case_id)"
            >{{ t('defect.caseChip', { key: caseKey || `#${defect.test_case_id}` }) }}</button>
            <span v-if="defect.assignee" class="inline-flex items-center gap-2" :title="t('defect.assignee')">
              <UserAvatar :name="defect.assignee" size="xs" anonymous />
              <span class="text-xs">{{ defect.assignee }}</span>
            </span>
            <span class="text-xs text-base-content/50">{{ t('defect.metaLine', { source: sourceName(defect.source), by: defect.created_by, created: fmtTime(defect.created_at), updated: fmtTime(defect.updated_at) }) }}</span>
          </div>
          <div v-if="defect.status === 'rejected' && defect.reject_reason" role="alert" class="alert alert-error alert-soft py-2 px-3 text-sm mt-2" data-testid="defect-reject-reason">
            {{ t('defect.rejectReasonLabel', { reason: defect.reject_reason }) }}
          </div>
        </div>
      </div>

      <!-- Collaboration thread (2026-11-19): comments with images, full traceability -->
      <div class="card bg-base-100 shadow-sm mt-4">
        <div class="card-body p-4">
          <h4 class="font-semibold mb-2">{{ t('defect.commentsTitle') }}</h4>
          <ul v-if="comments.length">
            <li v-for="c in comments" :key="c.id" class="group flex gap-2 py-3 border-b border-base-200 last:border-0" :data-testid="`defect-comment-${c.id}`">
              <UserAvatar :name="c.author" size="sm" />
              <div class="flex-1 min-w-0">
                <div class="flex items-center gap-2 flex-wrap">
                  <span class="text-xs font-medium">{{ c.author }}</span>
                  <span class="text-xs text-base-content/40">{{ fmtTime(c.created_at) }}</span>
                  <span v-if="c.edited" class="badge badge-ghost badge-xs">{{ t('defect.commentEdited') }}</span>
                  <!-- Author-or-admin edit, keyed by author id (names are not unique — two users
                       sharing a name must not edit each other's comments; legacy author_id=0 rows
                       are admin-only), mirroring the server check in internal/server/defects.go -->
                  <button
                    v-if="(c.author_id !== 0 && c.author_id === auth.user?.id) || auth.user?.is_admin"
                    class="btn btn-xs btn-ghost opacity-0 group-hover:opacity-100 focus-visible:opacity-100 [@media(pointer:coarse)]:opacity-100 ml-auto"
                    @click="editingComment = c; editBody = c.body"
                  >{{ t('defect.commentEdit') }}</button>
                </div>
                <template v-if="editingComment?.id === c.id">
                  <textarea v-model="editBody" rows="3" class="textarea textarea-bordered w-full text-sm mt-1"></textarea>
                  <div class="flex justify-end gap-2 mt-1">
                    <button class="btn btn-xs" @click="editingComment = null">{{ t('defect.commentCancel') }}</button>
                    <button class="btn btn-primary btn-outline btn-sm min-h-10" :disabled="commentEditBusy" @click="saveCommentEdit">{{ t('defect.commentSave') }}</button>
                  </div>
                </template>
                <p v-else class="text-sm whitespace-pre-wrap break-words mt-0.5">{{ c.body }}</p>
                <div v-if="parseAtts(c).length" class="flex gap-2 mt-1 flex-wrap">
                  <a
                    v-for="a in parseAtts(c)"
                    :key="a.file"
                    :href="attSrc(a) || '#'"
                    target="_blank"
                    rel="noopener"
                    class="inline-block"
                    :title="a.name"
                  >
                    <img v-if="attSrc(a)" :src="attSrc(a)" class="h-24 w-24 object-cover rounded border border-base-200 cursor-zoom-in" :alt="a.name">
                    <span v-else class="badge badge-xs badge-ghost">{{ a.name }}</span>
                  </a>
                </div>
              </div>
            </li>
          </ul>
          <p v-else class="text-sm text-base-content/40 py-2">{{ t('defect.commentsEmpty') }}</p>

          <!-- Composer: textarea (paste images) + file picker + send -->
          <div class="mt-2 border-t border-base-200 pt-3">
            <textarea
              v-model="commentBody"
              rows="2"
              class="textarea textarea-bordered w-full text-sm"
              :placeholder="t('defect.commentPh')"
              :aria-label="t('defect.commentPh')"
              data-testid="defect-comment-input"
              @paste="onPaste"
            ></textarea>
            <div class="flex items-center gap-2 mt-1 flex-wrap">
              <div v-if="commentFiles.length" class="flex gap-2 flex-wrap">
                <span v-for="(f, i) in commentFiles" :key="i" class="badge badge-ghost badge-sm">
                  {{ f.name }}
                  <button class="ml-1" :aria-label="t('common.close')" @click="commentFiles.splice(i, 1)">✕</button>
                </span>
              </div>
              <label class="btn btn-xs btn-ghost cursor-pointer">
                <Icon name="image-plus" :size="14" />{{ t('defect.commentAttach') }}
                <input type="file" accept="image/*" multiple class="hidden" @change="onPickFiles">
              </label>
              <button
                class="btn btn-primary btn-sm ms-auto"
                :disabled="!commentBody.trim() || commentBusy"
                data-testid="defect-comment-send"
                @click="sendComment"
              >
                <span v-if="commentBusy" class="loading loading-spinner loading-xs"></span>{{ commentBusy ? t('defect.commentSending') : t('defect.commentSend') }}
              </button>
            </div>
          </div>
        </div>
      </div>

      <div class="grid xl:grid-cols-12 xl:cols-2 gap-4 mt-4">
        <!-- Fields card: description + reproduction trio; edit modal gated by defect:write -->
        <div class="card bg-base-100 shadow-sm">
          <div class="card-body p-4">
            <div class="flex items-center justify-between mb-2">
              <h4 class="font-semibold">{{ t('defect.detailsTitle') }}</h4>
              <DeniedButton
                class="btn btn-xs btn-ghost"
                :denied="!canWrite"
                :denied-reason="deniedText"
                @click="openEdit"
              >{{ t('defect.edit') }}</DeniedButton>
            </div>
            <dl class="flex flex-col text-sm gap-3">
              <div>
                <dt class="text-xs text-base-content/50 mb-1">{{ t('defect.description') }}</dt>
                <dd v-if="!defect.description" class="bg-base-200 rounded p-3">—</dd>
                <!-- markdown since 2026-11-21 (create/edit ride MarkdownEditor): rendered
                     pipeline + mermaid + authed hydration of relative image refs -->
                <MarkdownView
                  v-else
                  :source="defect.description"
                  :asset-url="mdAssetUrl"
                  class="bg-base-200 rounded p-3"
                  testid="defect-description-view"
                />
              </div>
              <div>
                <dt class="text-xs text-base-content/50 mb-1">{{ t('defect.preconditions') }}</dt>
                <dd class="whitespace-pre-wrap bg-base-200 rounded p-3">{{ defect.preconditions || '—' }}</dd>
              </div>
              <div>
                <dt class="text-xs text-base-content/50 mb-1">{{ t('defect.steps') }}</dt>
                <dd class="whitespace-pre-wrap bg-base-200 rounded p-3">{{ defect.steps || '—' }}</dd>
              </div>
              <div>
                <dt class="text-xs text-base-content/50 mb-1">{{ t('defect.expected') }}</dt>
                <dd class="whitespace-pre-wrap bg-base-200 rounded p-3">{{ defect.expected || '—' }}</dd>
              </div>
            </dl>
          </div>
        </div>

        <!-- Status history: simple list (badge + actor + time, spec §11 says no timeline) -->
        <div class="card bg-base-100 shadow-sm self-start">
          <div class="card-body p-4">
            <h4 class="font-semibold mb-2">{{ t('defect.historyTitle') }}</h4>
            <ul v-if="events.length" class="text-sm">
              <li
                v-for="e in events"
                :key="e.id"
                class="flex items-center gap-2 py-2 border-b border-base-200 last:border-0 flex-wrap"
              >
                <StatusBadge size="sm" :name="defectStatusName(e.from_status)" :cls="defectStatusBadgeClass(e.from_status)" />
                <span class="text-base-content/40" aria-hidden="true">→</span>
                <StatusBadge size="sm" :name="defectStatusName(e.to_status)" :cls="defectStatusBadgeClass(e.to_status)" />
                <span class="text-xs text-base-content/60">{{ e.actor }}</span>
                <span class="text-xs text-base-content/40 ms-auto">{{ fmtTime(e.at) }}</span>
              </li>
            </ul>
            <p v-else class="text-sm text-base-content/40 py-2">{{ t('defect.historyEmpty') }}</p>
          </div>
        </div>
      </div>

      <!-- Assign dialog: development-group members -->
      <AppModal :open="assignDlg" :title="t('defect.assignTitle')" @close="assignDlg = false">
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('defect.assignPick') }}</legend>
          <select v-if="assignCandidates.length" v-model="assignUserId" class="select select-bordered w-full" data-testid="defect-assign-select">
            <option v-for="u in assignCandidates" :key="u.id" :value="u.id">{{ u.name }}（{{ u.email }}）</option>
          </select>
          <p v-else class="text-xs text-warning">{{ t('defect.assignNone') }}</p>
        </fieldset>
        <div class="modal-action">
          <button class="btn" @click="assignDlg = false">{{ t('common.cancel') }}</button>
          <button class="btn btn-primary" :disabled="!assignUserId || assignBusy" data-testid="defect-assign-confirm" @click="confirmAssign">
            <span v-if="assignBusy" class="loading loading-spinner loading-sm"></span>{{ t('defect.assignConfirm') }}
          </button>
        </div>
      </AppModal>

      <!-- Reject dialog: reason required (empty reason keeps the confirm button disabled) -->
      <AppModal :open="rejectDlg" :title="t('defect.rejectTitle')" @close="rejectDlg = false">
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('defect.rejectReason') }}</legend>
          <textarea v-model="rejectReason" rows="3" class="textarea textarea-bordered w-full" data-testid="defect-reject-reason-input" :placeholder="t('defect.rejectReasonPh')"></textarea>
        </fieldset>
        <div class="modal-action">
          <button class="btn" @click="rejectDlg = false">{{ t('common.cancel') }}</button>
          <button class="btn btn-error" :disabled="!rejectReason.trim() || rejectBusy" data-testid="defect-reject-confirm" @click="confirmReject">
            <span v-if="rejectBusy" class="loading loading-spinner loading-sm"></span>{{ t('defect.rejectConfirm') }}
          </button>
        </div>
      </AppModal>

      <!-- Edit dialog (defect:write): full-replace PUT (feature required, §14.5); status never changes here (transition endpoint owns it) -->
      <AppModal :open="editDlg" :title="t('defect.editTitle')" max-w="max-w-2xl" @close="editDlg = false">
        <div class="flex flex-col gap-3">
          <p class="text-xs text-base-content/40 -mt-1">{{ t('defect.requiredHint') }}</p>
          <fieldset class="fieldset">
            <legend class="fieldset-legend">{{ t('defect.colTitle') }}<span class="text-error" aria-hidden="true">*</span></legend>
            <input
              v-model="form.title"
              class="input input-bordered w-full"
              :class="{ 'input-error': errors.title }"
              :aria-invalid="!!errors.title"
              :aria-describedby="errors.title ? 'err-dd-title' : undefined"
            />
            <p v-if="errors.title" id="err-dd-title" class="text-xs text-error mt-1" role="alert">{{ t('defect.errTitle') }}</p>
          </fieldset>
          <fieldset class="fieldset">
            <legend class="fieldset-legend">{{ t('defect.colSeverity') }}<span class="text-error" aria-hidden="true">*</span></legend>
            <select v-model="form.severity" class="select select-bordered w-full">
              <option v-for="s in DEFECT_SEVERITIES" :key="s" :value="s">{{ defectSeverityName(s) }}</option>
            </select>
          </fieldset>
          <!-- Feature is required (§14.5: backend rejects feature_id<=0 on the full-replace PUT); a
               legacy orphan row (feature_id=0) presets to the disabled placeholder and must be re-linked to save -->
          <fieldset class="fieldset">
            <legend class="fieldset-legend">{{ t('defect.colFeature') }}<span class="text-error" aria-hidden="true">*</span></legend>
            <select
              v-model="form.feature_id"
              class="select select-bordered w-full"
              :class="{ 'select-error': errors.feature_id }"
              :aria-invalid="!!errors.feature_id"
              :aria-describedby="errors.feature_id ? 'err-dd-feature' : undefined"
            >
              <option :value="0" disabled>{{ t('defect.pickFeature') }}</option>
              <option v-for="f in features" :key="f.id" :value="f.id">{{ f.key || `#${f.id}` }} {{ f.title }}</option>
            </select>
            <p v-if="errors.feature_id" id="err-dd-feature" class="text-xs text-error mt-1" role="alert">{{ t('defect.errFeature') }}</p>
          </fieldset>
          <fieldset class="fieldset">
            <legend class="fieldset-legend">{{ t('defect.colRepo') }}</legend>
            <select v-model="form.repo_id" class="select select-bordered w-full">
              <option :value="0">{{ t('defect.noRepo') }}</option>
              <option v-for="r in repos" :key="r.id" :value="r.id">{{ r.name }}</option>
            </select>
          </fieldset>
          <!-- v-if: AppModal renders its slot while closed — never mount Vditor eagerly -->
          <fieldset class="fieldset">
            <legend class="fieldset-legend">{{ t('defect.description') }}</legend>
            <MarkdownEditor v-if="editDlg" v-model="form.description" asset-ctx="defect" min-height="160px" testid="defect-edit-description-editor" />
          </fieldset>
          <fieldset class="fieldset">
            <legend class="fieldset-legend">{{ t('defect.preconditions') }}</legend>
            <textarea v-model="form.preconditions" class="textarea textarea-bordered w-full" rows="2"></textarea>
          </fieldset>
          <fieldset class="fieldset">
            <legend class="fieldset-legend">{{ t('defect.steps') }}</legend>
            <textarea v-model="form.steps" class="textarea textarea-bordered w-full" rows="3"></textarea>
          </fieldset>
          <fieldset class="fieldset">
            <legend class="fieldset-legend">{{ t('defect.expected') }}</legend>
            <textarea v-model="form.expected" class="textarea textarea-bordered w-full" rows="2"></textarea>
          </fieldset>
        </div>
        <div class="modal-action">
          <button class="btn" @click="editDlg = false">{{ t('defect.cancel') }}</button>
          <button class="btn btn-primary" :disabled="submitting" @click="save">
            <span v-if="submitting" class="loading loading-spinner loading-sm"></span>
            {{ t('defect.save') }}
          </button>
        </div>
      </AppModal>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { api } from '../api/http'
import { getDefect, updateDefect, transitionDefect, listDefectEvents, assignDefect, rejectDefect, listDefectComments, postDefectComment, editDefectComment, type Defect, type DefectEvent } from '../api/defects'
import { toast } from '../ui/feedback'
import { useAsyncPage } from '../ui/useAsyncPage'
import { useForm } from '../ui/useForm'
import PageSkeleton from '../ui/PageSkeleton.vue'
import ErrorState from '../ui/ErrorState.vue'
import NotFoundState from '../ui/NotFoundState.vue'
import AppModal from '../ui/AppModal.vue'
import MarkdownEditor from '../ui/MarkdownEditor.vue'
import MarkdownView from '../ui/MarkdownView.vue'
import DeniedButton from '../ui/DeniedButton.vue'
import StatusBadge from '../ui/StatusBadge.vue'
import KeyBadge from '../ui/KeyBadge.vue'
import { jumpEntity } from '../ui/jump'
import UserAvatar from '../ui/UserAvatar.vue'
import Icon from '../ui/Icon.vue'
import { entityKeyOf, featureUrl, pipelineUrl, resolveDefectByKeys } from '../ui/entityKeys'
import {
  DEFECT_SEVERITIES,
  defectSeverityName, defectSeverityBadgeClass, defectStatusName, defectStatusBadgeClass, rbacDeniedText,
} from '../ui/labels'
import { useAuth } from '../stores/auth'

// Relative image refs inside the markdown description (`assets/<file>`) resolve through
// the context-scoped md-files API (POST /md-assets created them; the reader needs the
// auth header, hence MarkdownView's blob hydration).
const mdAssetUrl = (ref: string) => `/md-files/${ref.replace(/^assets\//, '')}`

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const auth = useAuth()

const canWrite = computed(() => auth.can('defect:write'))
// wont_fix reopen is admin-only server-side; the affordance mirrors that flag from /auth/me
const isAdmin = computed(() => !!auth.user?.is_admin)
const deniedText = rbacDeniedText(['defect:write'])

// Human-key cutover: the route addresses the defect by /projects/:pkey/defects/:dkey; the
// numeric id resolves through the project's defect list (entityKeys), then every API call
// below keeps using it.
const id = ref(0)
const events = ref<DefectEvent[]>([])
// Linkage-chip key labels (pipeline run / test case), warmed async from the cached bridges
const pipelineKey = ref('')
const caseKey = ref('')

// One fetcher resolves the keys then loads defect + events in parallel (both _silent: failures
// surface via ErrorState, no toast); route param changes drop old data and return to the
// skeleton (useAsyncPage watchDeps). The project's defect list already returns full rows, so
// the resolved row doubles as the defect payload.
const { data: defectRef, loading, error, notFound, reload } = useAsyncPage(async () => {
  const ref = await resolveDefectByKeys(String(route.params.pkey || ''), String(route.params.dkey || ''))
  if (!ref) throw Object.assign(new Error('defect key not found'), { response: { status: 404 } })
  id.value = ref.id
  const [d, e] = await Promise.all([getDefect(ref.id, true), listDefectEvents(ref.id, true)])
  events.value = (e.data || []) as DefectEvent[]
  void loadComments() // collaboration thread rides along with every reload
  // warm chip labels (fire-and-forget; the chips keep their #id fallback until resolved)
  pipelineKey.value = ''
  caseKey.value = ''
  const d0 = d.data as Defect
  if (d0.pipeline_run_id) void entityKeyOf('pipeline', d0.pipeline_run_id).then((k) => k && (pipelineKey.value = k))
  if (d0.test_case_id) void entityKeyOf('testcase', d0.test_case_id).then((k) => k && (caseKey.value = k))
  return d0
}, { watchDeps: () => [route.params.pkey, route.params.dkey] })
const defect = computed(() => defectRef.value as Defect)

// Pipeline chip: nested key route via the cached bridges (async click, jumpEntity pattern)
async function goPipeline() {
  if (!defect.value?.pipeline_run_id) return
  const url = await pipelineUrl(defect.value.pipeline_run_id)
  if (url) router.push(url)
}

// Feature chip (ruling #2): a parent link opening the feature page in a NEW TAB —
// the nested key URL warms through the cached bridges; a plain badge shows until it lands.
const featureHref = ref('')
watch(() => defect.value?.feature_id, (fid) => {
  featureHref.value = ''
  if (fid) void featureUrl(fid).then((u) => u && (featureHref.value = u))
}, { immediate: true })

// Local datetime (YYYY-MM-DD HH:mm) for the meta line and history rows
function fmtTime(v: string): string {
  if (!v) return '—'
  const d = new Date(v)
  if (Number.isNaN(d.getTime())) return v
  const p = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}`
}

const sourceName = (s: string) => {
  const key = `defect.source.${s}`
  const v = t(key)
  return v === key ? s : v
}

// ---------- flow actions (state machine per spec §11) ----------
interface FlowBtn { to: string; label: string; cls: string }

const flowButtons = computed<FlowBtn[]>(() => {
  const s = defect.value?.status
  if (!s) return []
  const btns: FlowBtn[] = []
  if (s === 'open') {
    btns.push({ to: 'in_progress', label: t('defect.flow.start'), cls: 'btn-primary' })
  } else if (s === 'in_progress') {
    btns.push({ to: 'fixed', label: t('defect.flow.fix'), cls: 'btn-primary' })
  } else if (s === 'fixed') {
    btns.push({ to: 'verified', label: t('defect.flow.verify'), cls: 'btn-success' })
    btns.push({ to: 'open', label: t('defect.flow.reopen'), cls: 'btn-ghost' })
  } else if (s === 'rejected') {
    // 2026-11-19 lifecycle: back in the registrant's hands — clarify/reopen or accept the refusal
    btns.push({ to: 'open', label: t('defect.flow.reopen'), cls: 'btn-primary' })
  }
  if (s !== 'wont_fix') {
    // Any non-terminal state (verified/rejected included) can be closed as wont_fix
    btns.push({ to: 'wont_fix', label: t('defect.flow.wont_fix'), cls: 'btn-ghost' })
  } else if (isAdmin.value) {
    btns.push({ to: 'open', label: t('defect.flow.reopen'), cls: 'btn-ghost' })
  }
  return btns
})

const transitioning = ref('')
// No permission guards: flow/edit entries are DeniedButtons, which intercept a denied
// click with an explaining toast before these handlers can run (disabled-semantics matrix).
async function transition(to: string) {
  if (transitioning.value) return
  transitioning.value = to
  try {
    await transitionDefect(id.value, to)
    toast(t('defect.transitionToast', { status: defectStatusName(to) }), 'success')
    await reload() // the page fetcher refreshes comments along with the defect
  } catch {
    // 409 DEFECT_STATE_INVALID / 403 PERM_DENIED toast via the http.ts interceptor
  } finally {
    transitioning.value = ''
  }
}

// ---------- 2026-11-19 lifecycle: assign / reject / collaboration comments ----------
const assignDlg = ref(false)
const assignCandidates = ref<any[]>([])
const assignUserId = ref(0)
const assignBusy = ref(false)

async function openAssign() {
  assignDlg.value = true
  assignUserId.value = assignCandidates.value.find((u: any) => u.name === defect.value?.assignee)?.id || 0
  if (!assignCandidates.value.length) {
    try {
      const { data } = await api.get('/users', { _silent: true })
      assignCandidates.value = (data || []).filter((u: any) => (u.groups || '').split('|').includes('development'))
    } catch { assignCandidates.value = [] }
  }
}
async function confirmAssign() {
  assignBusy.value = true
  try {
    // Assignment is keyed by user id server-side (2026-11-19 ruling); the toast shows the name.
    const uid = Number(assignUserId.value)
    const name = assignCandidates.value.find((u: any) => u.id === uid)?.name || ''
    await assignDefect(id.value, uid) // select v-model arrives as a string
    toast(t('defect.assignedToast', { name }), 'success')
    assignDlg.value = false
    await reload()
  } catch { /* interceptor toasts */ }
  finally { assignBusy.value = false }
}

const rejectDlg = ref(false)
const rejectReason = ref('')
const rejectBusy = ref(false)
async function confirmReject() {
  if (!rejectReason.value.trim() || rejectBusy.value) return
  rejectBusy.value = true
  try {
    await rejectDefect(id.value, rejectReason.value.trim())
    toast(t('defect.rejectedToast'), 'success')
    rejectDlg.value = false
    rejectReason.value = ''
    await reload()
  } catch { /* interceptor toasts (409 state / 400 empty reason) */ }
  finally { rejectBusy.value = false }
}

// comments thread
const comments = ref<any[]>([])
const commentBody = ref('')
const commentFiles = ref<File[]>([])
const commentBusy = ref(false)
const editingComment = ref<any>(null)
const editBody = ref('')
const attachmentURLs = ref<Record<string, string>>({}) // file → object URL (authed fetch)

async function loadComments() {
  try {
    const { data } = await listDefectComments(id.value)
    comments.value = data || []
  } catch { comments.value = [] }
}
function parseAtts(c: any): { name: string; file: string }[] {
  try { return JSON.parse(c.attachments || '[]') } catch { return [] }
}
async function loadAttachment(file: string) {
  if (attachmentURLs.value[file]) return
  try {
    const { data } = await api.get(`/defect-files/${file}`, { _silent: true, responseType: 'blob' })
    attachmentURLs.value[file] = URL.createObjectURL(data)
  } catch { /* broken thumbnail stays a placeholder */ }
}
function attSrc(a: { file: string }) {
  return attachmentURLs.value[a.file] || ''
}

// Attachment fetches ride a watch (not the render path): each rendered attachment loads once,
// and every object URL is revoked on unmount / comment reload (leak fix).
watch(comments, (list) => {
  const live = new Set<string>()
  for (const c of list) for (const a of parseAtts(c)) { live.add(a.file); void loadAttachment(a.file) }
  for (const [file, url] of Object.entries(attachmentURLs.value)) {
    if (!live.has(file)) {
      URL.revokeObjectURL(url)
      delete attachmentURLs.value[file]
    }
  }
}, { deep: false })
onBeforeUnmount(() => {
  for (const url of Object.values(attachmentURLs.value)) URL.revokeObjectURL(url)
  attachmentURLs.value = {}
})
function onPickFiles(ev: Event) {
  const input = ev.target as HTMLInputElement
  const files = Array.from(input.files || [])
  commentFiles.value = [...commentFiles.value, ...files.filter((f) => f.type.startsWith('image/'))].slice(0, 5)
  input.value = '' // re-picking the same file after removing it must fire change again
}
function onPaste(ev: ClipboardEvent) {
  for (const it of Array.from(ev.clipboardData?.items || [])) {
    if (it.type.startsWith('image/')) {
      const f = it.getAsFile()
      if (f) { commentFiles.value = [...commentFiles.value, f].slice(0, 5); ev.preventDefault() }
    }
  }
}
async function sendComment() {
  if (!commentBody.value.trim() || commentBusy.value) return
  commentBusy.value = true
  try {
    const form = new FormData()
    form.append('body', commentBody.value)
    commentFiles.value.forEach((f, i) => form.append(`files[${i}]`, f))
    await postDefectComment(id.value, form)
    toast(t('defect.commentSavedToast'), 'success')
    commentBody.value = ''
    commentFiles.value = []
    await loadComments()
  } catch { /* interceptor toasts */ }
  finally { commentBusy.value = false }
}
const commentEditBusy = ref(false)
async function saveCommentEdit() {
  if (!editingComment.value || !editBody.value.trim() || commentEditBusy.value) return
  commentEditBusy.value = true
  try {
    await editDefectComment(editingComment.value.id, editBody.value)
    toast(t('defect.commentEditSavedToast'), 'success')
    editingComment.value = null
    await loadComments()
  } catch { /* interceptor toasts */ }
  finally { commentEditBusy.value = false }
}

// ---------- edit dialog ----------
const editDlg = ref(false)
const features = ref<any[]>([])
const repos = ref<any[]>([])

const { form, errors, submitting, run, reset } = useForm(
  {
    // msgs are truthy markers; display copy comes from t('defect.err*') in the template (locale-safe)
    title: [{ type: 'required', msg: 'title' }],
    // min 1: 0 is the disabled placeholder (backend §14.5 requires feature_id > 0 on the full-replace PUT)
    feature_id: [{ type: 'min', value: 1, msg: 'feature' }],
  },
  { title: '', severity: 'minor', feature_id: 0, repo_id: 0, description: '', preconditions: '', steps: '', expected: '' },
)

function openEdit() {
  if (!defect.value) return
  reset({
    title: defect.value.title,
    severity: defect.value.severity,
    feature_id: defect.value.feature_id || 0, // legacy orphan (0) falls to the placeholder: must re-link to save
    repo_id: defect.value.repo_id || 0,
    description: defect.value.description || '',
    preconditions: defect.value.preconditions || '',
    steps: defect.value.steps || '',
    expected: defect.value.expected || '',
  })
  editDlg.value = true
}

// Option lists load once on first open (full lists: _skipProject bypasses the project injection)
watch(
  () => editDlg.value,
  async (open) => {
    if (!open || features.value.length) return
    try {
      const [f, r] = await Promise.all([
        api.get('/features', { _silent: true, _skipProject: true }),
        api.get('/repos', { _silent: true, _skipProject: true }),
      ])
      features.value = f.data || []
      repos.value = r.data || []
    } catch {
      // Failures toast via the interceptor; selects simply stay empty and can be retried on reopen
    }
  },
)

async function save() {
  await run(async () => {
    try {
      await updateDefect(id.value, {
        title: form.title,
        severity: form.severity,
        feature_id: form.feature_id,
        repo_id: form.repo_id || 0,
        description: form.description,
        preconditions: form.preconditions,
        steps: form.steps,
        expected: form.expected,
      })
      toast(t('defect.savedToast'), 'success')
      editDlg.value = false
      await reload()
    } catch {
      // Failure toasts come from the http.ts interceptor; the modal stays open for retry
    }
  })
}
</script>
