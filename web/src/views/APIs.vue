<template>
  <div>
    <!-- Four-state contract: first-load skeleton / error retry / content (empty-group guide + main layout) -->
    <PageSkeleton v-if="loading" variant="table" />
    <ErrorState v-else-if="error" :error="error" :title="t('apis.loadFailed')" @retry="reload" />

    <template v-else>
      <!-- No groups: empty-state guide to create one first -->
      <div v-if="!groups.length" class="card bg-base-100 shadow-sm py-16 text-center">
        <h3 class="font-bold text-lg mb-2">{{ t('apis.emptyGroupsTitle') }}</h3>
        <p class="text-sm text-base-content/60 mb-4">{{ t('apis.emptyGroupsDesc') }}</p>
        <button class="btn btn-primary btn-sm" :class="{ 'btn-disabled': !canWrite }" :title="canWrite ? undefined : deniedText" @click="createGroup">{{ t('apis.createGroup') }}</button>
      </div>

      <div v-else class="flex flex-col lg:flex-row gap-4 items-stretch">
      <!-- Left: group list -->
      <aside class="card bg-base-100 shadow-sm w-full lg:w-56 shrink-0 flex flex-col">
        <div class="flex items-center justify-between px-4 pt-4 pb-1">
          <span class="text-sm font-semibold">{{ t('apis.groups') }}</span>
          <button class="btn btn-xs btn-ghost text-primary" :class="{ 'btn-disabled': !canWrite }" :title="canWrite ? undefined : deniedText" @click="createGroup">{{ t('apis.newBtn') }}</button>
        </div>
        <ul ref="sidebarEl" class="p-2">
          <li
            v-for="g in groups"
            :key="g.id"
            class="group flex items-start gap-1 px-2 py-1.5 rounded cursor-pointer hover:bg-base-200"
            :class="g.id === currentId ? 'bg-primary/10' : ''"
            @click="selectGroup(g.id)"
          >
            <div class="flex-1 min-w-0">
              <div class="flex items-center gap-1">
                <span class="flex-1 min-w-0 truncate text-sm" :class="g.id === currentId ? 'font-medium text-primary' : ''">{{ g.name }}</span>
                <span class="badge badge-ghost badge-sm">{{ g.apis.length }}</span>
              </div>
              <!-- repo badges (ADR 0003): at most 2 + "+n"; unattached shows the orphan warning (P1-2 single entry-point warning) -->
              <div v-if="repoNamesOf(g.id).length" class="flex flex-wrap gap-0.5 mt-0.5">
                <span v-for="(n, i) in repoNamesOf(g.id).slice(0, 2)" :key="i" class="badge badge-ghost badge-xs max-w-full truncate">{{ n }}</span>
                <span v-if="repoNamesOf(g.id).length > 2" class="badge badge-ghost badge-xs">+{{ repoNamesOf(g.id).length - 2 }}</span>
              </div>
              <div v-else class="mt-0.5">
                <span class="badge badge-xs" :class="flashOrphans ? 'badge-error' : 'badge-warning'">{{ t('apis.orphanBadge') }}</span>
              </div>
            </div>
            <!-- P1-2: the single entry point for attach editing (hover action group) -->
            <span class="flex opacity-0 group-hover:opacity-100 focus-within:opacity-100 transition-opacity">
              <button class="btn btn-xs btn-ghost px-1" :title="t('apis.attachTitle')" :class="{ 'btn-disabled': !canWrite }" @click.stop="openAttach(g)">{{ t('apis.attachBtn') }}</button>
              <button class="btn btn-xs btn-ghost px-1" :title="t('apis.rename')" :class="{ 'btn-disabled': !canWrite }" @click.stop="renameGroup(g)">{{ t('apis.rename') }}</button>
              <button class="btn btn-xs btn-ghost px-1 text-error" :title="t('apis.delGroupTitle')" :class="{ 'btn-disabled': !canWrite }" @click.stop="delGroup(g)">{{ t('apis.del') }}</button>
            </span>
          </li>
        </ul>
        <!-- P1-2: unified orphan warning — summary bar at the sidebar bottom (click scrolls to top and marks each red) -->
        <button
          v-if="orphanGroups.length"
          class="m-2 mt-auto rounded-lg border border-warning/40 bg-warning/10 p-2 text-left text-warning text-xs leading-relaxed"
          @click="flashOrphanBadges"
        >
          {{ t('apis.orphanSummary', { n: orphanGroups.length }) }}
        </button>
      </aside>

      <!-- Right: API table -->
      <div class="flex-1 min-w-0 w-full">
        <div class="flex gap-2 mb-3 flex-wrap items-center">
          <div class="join">
            <input v-model.trim="keyword" class="input input-bordered input-sm join-item w-64" :placeholder="t('apis.searchPh')" />
            <span v-if="searching" class="btn btn-sm btn-ghost pointer-events-none join-item"><span class="loading loading-spinner loading-xs"></span></span>
          </div>
          <!-- Entry-point group (apis-entry redesign): create API / create group / import as peer entries, export de-emphasized last.
               Create API no longer requires a selected group — the modal picks the group explicitly. -->
          <button class="btn btn-primary btn-sm" :class="{ 'btn-disabled': !canWrite }" :title="canWrite ? undefined : deniedText" @click="openCreate"><Icon name="plus" :size="16" />{{ t('apis.createApi') }}</button>
          <button class="btn btn-outline btn-sm" :class="{ 'btn-disabled': !canWrite }" :title="canWrite ? undefined : deniedText" @click="createGroup"><Icon name="folder-plus" :size="16" />{{ t('apis.createGroup') }}</button>
          <button class="btn btn-outline btn-sm" :class="{ 'btn-disabled': !canWrite }" :title="canWrite ? undefined : deniedText" @click="openImport"><Icon name="upload" :size="16" />{{ t('apis.importBtn') }}</button>
          <button class="btn btn-ghost btn-sm" :disabled="!apis.length" @click="openExport">{{ t('apis.exportBtn') }}</button>
        </div>

        <!-- Cross-group server search result notice (empty keyword returns to the current-group view) -->
        <p v-if="searchMode" class="text-xs text-base-content/50 mb-1">
          {{ t('apis.searchNotice', { kw: keyword, total: searchTotal }) }}<template v-if="truncated">{{ t('apis.searchTruncated', { shown: searchRows.length }) }}</template>{{ t('apis.searchJump') }}
        </p>

        <div class="card bg-base-100 shadow-sm">
          <table class="table table-zebra">
            <thead>
              <tr>
                <th class="w-8">
                  <input type="checkbox" class="checkbox checkbox-xs" :checked="allChecked" :disabled="!rows.length" @change="toggleAll" />
                </th>
                <th>{{ t('apis.colName') }}</th><th>{{ t('apis.colType') }}</th><th>{{ t('apis.colMethodPath') }}</th><th v-if="searchMode">{{ t('apis.groups') }}</th><th>{{ t('apis.colNote') }}</th><th></th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="row in rows" :key="row.id">
                <td><input v-model="checkedIds" type="checkbox" class="checkbox checkbox-xs" :value="row.id" /></td>
                <td>{{ row.name }}</td>
                <td><span class="badge badge-xs badge-ghost">{{ row.type }}</span></td>
                <td><code class="text-xs">{{ row.method ? row.method + ' ' : '' }}{{ row.endpoint }}</code></td>
                <td v-if="searchMode">
                  <button v-if="row.group" class="btn btn-xs btn-ghost text-primary px-1" :title="t('apis.jumpGroupTitle', { name: row.group.name })" @click="jumpToGroup(row.group.id)">{{ row.group.name }}</button>
                  <span v-else class="text-xs text-base-content/40">—</span>
                </td>
                <td class="max-w-[16rem]"><span v-if="row.note" class="text-xs text-base-content/60 line-clamp-1" :title="row.note">{{ row.note }}</span></td>
                <td class="text-right whitespace-nowrap">
                  <button class="btn btn-xs btn-ghost text-primary" :class="{ 'btn-disabled': !canWrite }" :title="canWrite ? undefined : deniedText" @click="openEdit(row)">{{ t('apis.edit') }}</button>
                  <button class="btn btn-xs btn-ghost" :class="{ 'btn-disabled': !canWrite }" :title="canWrite ? undefined : deniedText" @click="dup(row)">{{ t('apis.dup') }}</button>
                  <button class="btn btn-xs btn-ghost text-error" :class="{ 'btn-disabled': !canWrite }" :title="canWrite ? undefined : deniedText" @click="del(row)">{{ t('apis.del') }}</button>
                </td>
              </tr>
              <tr v-if="!rows.length">
                <td :colspan="searchMode ? 7 : 6" class="text-center text-sm text-base-content/40 py-8">
                  {{ keyword ? t('apis.emptyFiltered') : t('apis.emptyGroup') }}
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </div>
    </template>

    <!-- Create / edit API (AppModal + useForm, A3: group/name/path required, Schema JSON field-level validation) -->
    <AppModal :open="dlg" :title="form.id ? t('apis.editTitle') : t('apis.createApi')" max-w="max-w-2xl" @close="dlg = false">
      <div class="space-y-3">
        <p class="text-xs text-base-content/40 -mt-2">{{ t('apis.requiredHint') }}</p>
        <div class="grid grid-cols-2 gap-3">
          <fieldset class="fieldset">
            <legend class="fieldset-legend">{{ t('apis.groups') }}<span class="text-error" aria-hidden="true">*</span></legend>
            <!-- Create: explicit group pick (default = currently selected group; the disabled placeholder mirrors the defect-feature pattern) -->
            <select
              v-if="!form.id"
              v-model="form.groupId"
              class="select select-bordered w-full"
              :class="{ 'select-error': errors.groupId }"
              :aria-invalid="!!errors.groupId"
              :aria-describedby="errors.groupId ? 'err-groupId' : undefined"
            >
              <option :value="null" disabled>{{ t('apis.pickGroup') }}</option>
              <option v-for="g in groups" :key="g.id" :value="g.id">{{ g.name }}</option>
            </select>
            <!-- Edit: group locked (same readonly copy pattern as the template kind lock); groupId is still submitted as the original value -->
            <p v-else class="text-sm py-2">{{ groupNameOf(form.groupId) }}<span class="text-xs text-base-content/40 ml-1">{{ t('apis.locked') }}</span></p>
            <p v-if="errors.groupId" id="err-groupId" class="text-xs text-error mt-1" role="alert">{{ t('apis.errGroup') }}</p>
          </fieldset>
          <fieldset class="fieldset">
            <legend class="fieldset-legend">{{ t('apis.colName') }}<span class="text-error" aria-hidden="true">*</span></legend>
            <input
              v-model="form.name"
              class="input input-bordered w-full"
              :placeholder="t('apis.namePh')"
              :class="{ 'input-error': errors.name }"
              :aria-invalid="!!errors.name"
              :aria-describedby="errors.name ? 'err-name' : undefined"
            />
            <p v-if="errors.name" id="err-name" class="text-xs text-error mt-1" role="alert">{{ t('apis.errName') }}</p>
          </fieldset>
        </div>
        <div class="grid grid-cols-3 gap-3">
          <fieldset class="fieldset">
            <legend class="fieldset-legend">{{ t('apis.colType') }}</legend>
            <select v-model="form.type" class="select select-bordered w-full"><option value="HTTP">HTTP</option><option value="RPC">RPC</option></select>
          </fieldset>
          <fieldset class="fieldset">
            <legend class="fieldset-legend">{{ t('apis.method') }}</legend>
            <select v-model="form.method" class="select select-bordered w-full" :disabled="form.type === 'RPC'">
              <option v-for="m in ['GET', 'POST', 'PUT', 'DELETE', 'PATCH']" :key="m" :value="m">{{ m }}</option>
            </select>
          </fieldset>
          <fieldset class="fieldset">
            <legend class="fieldset-legend">{{ t('apis.colPath') }}<span class="text-error" aria-hidden="true">*</span></legend>
            <input
              v-model="form.endpoint"
              class="input input-bordered w-full"
              placeholder="/api/v1/orders"
              :class="{ 'input-error': errors.endpoint }"
              :aria-invalid="!!errors.endpoint"
              :aria-describedby="errors.endpoint ? 'err-endpoint' : undefined"
            />
            <p v-if="errors.endpoint" id="err-endpoint" class="text-xs text-error mt-1" role="alert">{{ t('apis.errEndpoint') }}</p>
          </fieldset>
        </div>
        <fieldset class="fieldset"><legend class="fieldset-legend">{{ t('apis.noteLegend') }}</legend><textarea v-model="form.note" class="textarea textarea-bordered w-full" rows="2"></textarea></fieldset>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('apis.reqLegend') }}</legend>
          <textarea
            v-model="form.reqSchema"
            class="textarea textarea-bordered w-full font-mono text-xs"
            :class="{ 'textarea-error': errors.reqSchema }"
            rows="4"
            :aria-invalid="!!errors.reqSchema"
            :aria-describedby="errors.reqSchema ? 'err-reqSchema' : undefined"
            :placeholder="t('apis.reqPh')"
          ></textarea>
          <p v-if="errors.reqSchema" id="err-reqSchema" class="text-xs text-error mt-1" role="alert">{{ t('apis.errReqSchema') }}</p>
        </fieldset>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('apis.respLegend') }}</legend>
          <textarea
            v-model="form.respSchema"
            class="textarea textarea-bordered w-full font-mono text-xs"
            :class="{ 'textarea-error': errors.respSchema }"
            rows="4"
            :aria-invalid="!!errors.respSchema"
            :aria-describedby="errors.respSchema ? 'err-respSchema' : undefined"
            placeholder='{"type":"object","properties":{"ok":{"type":"boolean"}}}'
          ></textarea>
          <p v-if="errors.respSchema" id="err-respSchema" class="text-xs text-error mt-1" role="alert">{{ t('apis.errRespSchema') }}</p>
        </fieldset>
        <p class="text-xs text-base-content/40">{{ t('apis.schemaHint') }}</p>
      </div>
      <div class="modal-action">
        <button class="btn" @click="dlg = false">{{ t('common.cancel') }}</button>
        <button class="btn btn-primary" :disabled="saving" @click="save">
          <span v-if="saving" class="loading loading-spinner loading-sm"></span>{{ t('apis.save') }}
        </button>
      </div>
    </AppModal>

    <!-- Import (file upload, supports dryRun preview) -->
    <AppModal :open="importDlg" :title="t('apis.importTitle')" @close="importDlg = false">
      <div class="space-y-3">
        <!-- apis-entry: the three Knot-supported formats as chips + a one-line hint; detection stays server-side -->
        <div>
          <div class="flex flex-wrap gap-1.5">
            <span class="badge badge-ghost badge-sm">OpenAPI 3.x</span>
            <span class="badge badge-ghost badge-sm">Postman v2.x</span>
            <span class="badge badge-ghost badge-sm">Knot JSON</span>
          </div>
          <p class="text-sm text-base-content/60 mt-1.5">{{ t('apis.importHint') }}</p>
        </div>
        <input type="file" accept=".json,application/json" class="file-input file-input-bordered w-full" @change="onImportFile" />
        <div v-if="importPreview" class="bg-base-200 rounded p-3 text-sm space-y-2">
          <div class="flex items-center gap-2">
            <span class="badge badge-primary badge-sm">{{ importPreview.format }}</span>
            <span>{{ t('apis.previewNote') }}</span>
          </div>
          <div class="grid grid-cols-2 gap-1">
            <span>{{ t('apis.previewGroups', { n: importPreview.groupsCreated }) }}</span>
            <span>{{ t('apis.previewMerged', { n: importPreview.groupsMerged }) }}</span>
            <span>{{ t('apis.previewApis', { n: importPreview.apisImported }) }}</span>
            <span>{{ t('apis.previewParams', { n: importPreview.parametersImported }) }}</span>
          </div>
          <ul v-if="importPreview.warnings?.length" class="text-xs text-warning list-disc list-inside">
            <li v-for="(w, i) in importPreview.warnings" :key="i">{{ w }}</li>
          </ul>
        </div>
      </div>
      <div class="modal-action">
        <button class="btn" @click="importDlg = false">{{ t('common.cancel') }}</button>
        <button class="btn" :disabled="!importFile || importing" @click="doImport(true)">{{ t('apis.previewBtn') }}</button>
        <button class="btn btn-primary" :disabled="!importFile || importing" @click="doImport(false)">
          <span v-if="importing" class="loading loading-spinner loading-sm"></span>{{ t('apis.importBtn') }}
        </button>
      </div>
    </AppModal>

    <!-- Export -->
    <AppModal :open="exportDlg" :title="t('apis.exportTitle')" @close="exportDlg = false">
      <div class="space-y-3">
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('apis.scopeLegend') }}</legend>
          <div class="flex flex-col gap-1">
            <label class="label cursor-pointer justify-start gap-2">
              <input v-model="exportScope" type="radio" value="group" class="radio radio-sm" />
              <span class="label-text">{{ t('apis.exportGroupScope', { n: apis.length }) }}</span>
            </label>
            <label class="label cursor-pointer justify-start gap-2" :class="{ 'opacity-50': !checkedIds.length }">
              <input v-model="exportScope" type="radio" value="selected" class="radio radio-sm" :disabled="!checkedIds.length" />
              <span class="label-text">{{ t('apis.exportSelectedScope', { n: checkedIds.length }) }}</span>
            </label>
          </div>
        </fieldset>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('apis.formatLegend') }}</legend>
          <select v-model="exportFormat" class="select select-bordered w-full">
            <option value="openapi">OpenAPI 3.0</option>
            <option value="html">{{ t('apis.exportHtml') }}</option>
            <option value="postman">Postman Collection</option>
            <option value="json">{{ t('apis.exportKnot') }}</option>
          </select>
        </fieldset>
      </div>
      <div class="modal-action">
        <button class="btn" @click="exportDlg = false">{{ t('common.cancel') }}</button>
        <button class="btn btn-primary" :disabled="!exportIds.length" @click="doExport">{{ t('apis.downloadBtn') }}</button>
      </div>
    </AppModal>

    <!-- Create / rename group (ADR 0003 light entry: name + repo attach multiselect, useForm field-level validation) -->
    <AppModal :open="groupDlg" :title="groupEdit ? t('apis.renameTitle') : t('apis.createGroup')" @close="groupDlg = false">
      <div class="space-y-3">
        <p class="text-xs text-base-content/40 -mt-2">{{ t('apis.requiredHint') }}</p>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('apis.groupNameLegend') }}<span class="text-error" aria-hidden="true">*</span></legend>
          <input
            v-model.trim="gForm.name"
            class="input input-bordered w-full"
            :placeholder="t('apis.groupNamePh')"
            :class="{ 'input-error': groupErrors.name }"
            :aria-invalid="!!groupErrors.name"
            :aria-describedby="groupErrors.name ? 'err-gname' : undefined"
          />
          <p v-if="groupErrors.name" id="err-gname" class="text-xs text-error mt-1" role="alert">{{ t('apis.errName') }}</p>
        </fieldset>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('apis.attachLegend') }}</legend>
          <p class="text-xs text-base-content/40 -mt-1 mb-1">{{ t('apis.attachOptionalHint') }}</p>
          <div v-if="repos.length" class="flex flex-col max-h-48 overflow-y-auto rounded border border-base-200 divide-y divide-base-200">
            <label v-for="r in repos" :key="r.id" class="label cursor-pointer justify-start gap-2 px-3 py-1">
              <input v-model="groupRepoIds" type="checkbox" class="checkbox checkbox-xs" :value="r.id" />
              <span class="label-text text-sm truncate">{{ r.name }}</span>
            </label>
          </div>
          <p v-else class="text-xs text-base-content/40">{{ t('apis.noReposHint') }}</p>
        </fieldset>
      </div>
      <div class="modal-action">
        <button class="btn" :disabled="groupSaving" @click="groupDlg = false">{{ t('common.cancel') }}</button>
        <button class="btn btn-primary" :disabled="groupSaving" @click="saveGroup">
          <span v-if="groupSaving" class="loading loading-spinner loading-sm"></span>{{ groupEdit ? t('apis.save') : t('apis.createBtn') }}
        </button>
      </div>
    </AppModal>

    <!-- Attach editing (P1-2 single main entry): check repos, symmetric-difference write-back -->
    <AppModal :open="attachDlg" :title="t('apis.attachModalTitle', { name: attachGroup?.name || '' })" max-w="max-w-xl" @close="attachDlg = false">
      <div class="max-h-[45vh] overflow-y-auto flex flex-col gap-1">
        <label v-for="r in repos" :key="r.id" class="label cursor-pointer justify-start gap-2 py-1">
          <input v-model="attachIds" type="checkbox" class="checkbox checkbox-sm checkbox-primary" :value="r.id" />
          <span class="label-text">{{ r.name }}</span>
        </label>
        <div v-if="!repos.length" class="text-sm text-base-content/40 py-4 text-center">{{ t('apis.noReposHint') }}</div>
      </div>
      <!-- Save progress (symmetric-difference PUT per repo): attaching n/total… -->
      <p v-if="attachProgress" class="mt-3 text-xs text-info">{{ t('apis.attachProgress', { done: attachProgress.done, total: attachProgress.total }) }}</p>
      <p class="mt-3 text-xs text-base-content/50">{{ t('apis.attachSideEffect') }}</p>
      <div class="modal-action">
        <button class="btn" :disabled="attachSaving" @click="attachDlg = false">{{ t('common.cancel') }}</button>
        <button class="btn btn-primary" :disabled="attachSaving" @click="saveAttach">
          <span v-if="attachSaving" class="loading loading-spinner loading-sm"></span>{{ t('apis.save') }}
        </button>
      </div>
    </AppModal>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { api, errMsg } from '../api/http'
import { toast, confirmDialog } from '../ui/feedback'
import { useAsyncPage } from '../ui/useAsyncPage'
import { useDebouncedSearch } from '../ui/useDebouncedSearch'
import { useForm } from '../ui/useForm'
import { saveGroupAttach, attachNewGroup } from '../ui/useGroupAttach'
import PageSkeleton from '../ui/PageSkeleton.vue'
import ErrorState from '../ui/ErrorState.vue'
import AppModal from '../ui/AppModal.vue'
import Icon from '../ui/Icon.vue'
import { useAuth } from '../stores/auth'
import { rbacDeniedText } from '../ui/labels'

interface ApiItem { id: number; groupId: number; name: string; endpoint: string; method: string; type: 'HTTP' | 'RPC'; note: string | null; parameters?: ParamRow[]; group?: { id: number; name: string } }
interface ApiGroup { id: number; name: string; apis: ApiItem[] }
interface ParamRow { id: number; parentId: number | null; name: string; type: string; description: string | null; required: boolean; paramType: string }
interface ParamNode { name: string; type: string; required: boolean; description: string; children: ParamNode[] }
interface RepoItem { id: number; name: string }

const { t } = useI18n()
const auth = useAuth()
const canWrite = computed(() => auth.can('entity:write'))
const deniedText = rbacDeniedText(['entity:write'])

const route = useRoute()
const router = useRouter()

const groups = ref<ApiGroup[]>([])
const currentId = ref<number | null>(null)
const checkedIds = ref<number[]>([])

// Cross-group server search (GET /knot/apis?keyword=) — the useDebouncedSearch(server) extracted in P0-5
const search = useDebouncedSearch({
  mode: 'server',
  server: {
    fetcher: async (kw) => {
      const { data } = await api.get('/knot/apis', { params: { keyword: kw, page: 1, pageSize: 100 }, _silent: true })
      return { items: data.data?.items || [], total: data.data?.total || 0 }
    },
  },
})
const keyword = search.keyword
const searchRows = search.results
const searchTotal = search.total
const searching = search.searching

// ---------- API form (useForm: group/name/path required; invalid Schema JSON reports at field level) ----------
const dlg = ref(false)
const saving = ref(false)
// msgs are truthy markers; display copy comes from t('apis.err*') in the template (locale-safe)
const { form, errors, run: runSave, reset: resetForm } = useForm(
  {
    groupId: [{ type: 'required', msg: 'groupId' }],
    name: [{ type: 'required', msg: 'name' }],
    endpoint: [{ type: 'required', msg: 'endpoint' }],
    reqSchema: [{ type: 'custom', msg: 'reqSchema', check: (v: string) => isJsonOrEmpty(v) }],
    respSchema: [{ type: 'custom', msg: 'respSchema', check: (v: string) => isJsonOrEmpty(v) }],
  },
  { id: null as number | null, groupId: null as number | null, name: '', type: 'HTTP', method: 'GET', endpoint: '', note: '', reqSchema: '', respSchema: '' },
)

function isJsonOrEmpty(v: string): boolean {
  if (!v || !v.trim()) return true
  try { JSON.parse(v); return true } catch { return false }
}

const importDlg = ref(false)
const importFile = ref<File | null>(null)
const importPreview = ref<any>(null)
const importing = ref(false)
const exportDlg = ref(false)
const exportScope = ref<'group' | 'selected'>('group')
const exportFormat = ref('openapi')

// ---------- repo attach (sidebar badges + attach modal, the P1-2 single edit entry) ----------
const repos = ref<RepoItem[]>([]) // GET /repos (carries {id,name})
const repoLinks = ref<{ repo_id: number; group_id: number }[]>([]) // GET /repo-groups full mapping
// groupId → repo name array (entries pointing at deleted repos are skipped so badges never show empty names)
const groupRepos = computed(() => {
  const nameOf = new Map(repos.value.map((r) => [r.id, r.name]))
  const m = new Map<number, string[]>()
  for (const l of repoLinks.value) {
    const n = nameOf.get(l.repo_id)
    if (n === undefined) continue
    m.set(l.group_id, [...(m.get(l.group_id) || []), n])
  }
  return m
})
function repoNamesOf(gid: number): string[] {
  return groupRepos.value.get(gid) || []
}
// Orphan groups (no repo attached): data source for the P1-2 sidebar summary bar
const orphanGroups = computed(() => groups.value.filter((g) => !repoNamesOf(g.id).length))
const flashOrphans = ref(false)
const sidebarEl = ref<HTMLElement>()
let orphanTimer: ReturnType<typeof setTimeout> | null = null
function flashOrphanBadges() {
  sidebarEl.value?.scrollTo({ top: 0, behavior: 'smooth' })
  flashOrphans.value = true
  if (orphanTimer) clearTimeout(orphanTimer)
  orphanTimer = setTimeout(() => (flashOrphans.value = false), 3000)
}

// Create-group / rename share one modal: null groupEdit means create
// The name goes through useForm (field-level validation + re-validation on error); repoIds is kept separate from the name
const groupDlg = ref(false)
const groupEdit = ref<ApiGroup | null>(null)
const groupRepoIds = ref<number[]>([])
const groupSaving = ref(false)
const { form: gForm, errors: groupErrors, run: runGroupSave, reset: resetGroup } = useForm(
  { name: [{ type: 'required', msg: 'name' }] },
  { name: '' },
)

// Attach modal (P1-2 main entry)
const attachDlg = ref(false)
const attachGroup = ref<ApiGroup | null>(null)
const attachIds = ref<number[]>([]) // modal checkboxes; an empty array is allowed = detach all
const attachSaving = ref(false)
const attachProgress = ref<{ done: number; total: number } | null>(null)

const currentGroup = computed(() => groups.value.find((g) => g.id === currentId.value) || null)
const apis = computed(() => currentGroup.value?.apis || [])
// Non-empty keyword → cross-group server-search result table (with a group column); empty → flat view of the current group
const searchMode = computed(() => keyword.value !== '')
const truncated = computed(() => searchTotal.value > searchRows.value.length)
const rows = computed(() => (searchMode.value ? searchRows.value : apis.value))
const allChecked = computed(() => rows.value.length > 0 && rows.value.every((a) => checkedIds.value.includes(a.id)))
const exportIds = computed(() => (exportScope.value === 'selected' ? checkedIds.value : apis.value.map((a) => a.id)))

function selectGroup(id: number) {
  currentId.value = id
  checkedIds.value = []
}

// Group name for the locked (edit-mode) display of the create/edit API modal
function groupNameOf(gid: number | null): string {
  return groups.value.find((g) => g.id === gid)?.name ?? t('apis.unknownGroup')
}

// In search view, checked rows may cross groups: clear the selection whenever the keyword changes
watch(keyword, () => {
  checkedIds.value = []
})

// Clicking a group name in search results: clear the keyword to return to the group view with that group selected
function jumpToGroup(id: number) {
  keyword.value = ''
  selectGroup(id)
}

// Group tree + attach mapping + repo list fetched in parallel; page-level requests are _silent (P0-1)
const { data: pageData, loading, error, reload: load } = useAsyncPage(async () => {
  const [groupsRes, linksRes, reposRes] = await Promise.all([
    api.get('/knot/groups/with-apis', { _silent: true }),
    api.get('/repo-groups', { _silent: true }),
    api.get('/repos', { _silent: true, _skipProject: true }),
  ])
  return { groups: groupsRes.data.data || [], links: linksRes.data || [], repos: reposRes.data || [] }
})

watch(pageData, (d) => {
  if (!d) return
  groups.value = d.groups
  repoLinks.value = d.links
  repos.value = d.repos
  if (!groups.value.some((g) => g.id === currentId.value)) currentId.value = groups.value[0]?.id ?? null
  // In search view the selection may cross groups; no trimming to the current group
  if (!searchMode.value) checkedIds.value = checkedIds.value.filter((id) => apis.value.some((a) => a.id === id))
})

// Unified refresh after changes: group tree + search results + attach mapping (after saving attaches the sidebar badges refresh via refresh(), P1-2)
async function refresh() {
  await Promise.all([load(), searchMode.value ? search.refresh() : undefined])
}

function toggleAll() {
  checkedIds.value = allChecked.value ? [] : rows.value.map((a) => a.id)
}

// ---------- Groups ----------
function createGroup() {
  if (!canWrite.value) return
  groupEdit.value = null
  groupRepoIds.value = []
  resetGroup({ name: '' })
  groupDlg.value = true
}
function renameGroup(g: ApiGroup) {
  if (!canWrite.value) return
  groupEdit.value = g
  const attached = new Set(repoLinks.value.filter((l) => l.group_id === g.id).map((l) => l.repo_id))
  groupRepoIds.value = repos.value.filter((r) => attached.has(r.id)).map((r) => r.id)
  resetGroup({ name: g.name })
  groupDlg.value = true
}

async function saveGroup() {
  if (groupSaving.value) return
  await runGroupSave(async () => {
    groupSaving.value = true
    try {
      if (groupEdit.value) {
        const gid = groupEdit.value.id
        await api.patch(`/knot/groups/${gid}`, { name: gForm.name })
        if (await saveGroupAttach(gid, groupRepoIds.value)) groupDlg.value = false
      } else {
        const { data } = await api.post('/knot/groups', { name: gForm.name })
        const gid = data.data.id
        const done = await attachNewGroup(gid, groupRepoIds.value)
        // Close the modal once the POST succeeds (avoids duplicate groups on retry); a mid-way attach failure no longer reports success
        groupDlg.value = false
        currentId.value = gid
        if (done !== null) {
          toast(done ? t('apis.groupCreatedAttached', { n: done }) : t('apis.groupCreatedUnattached'), done ? 'success' : 'warning')
        }
      }
    } catch {
      // Failure toasts (incl. mid-way PUT failures) come from the http.ts interceptor; the modal stays open for a direct retry
    } finally {
      groupSaving.value = false
      // Refresh regardless of outcome: sidebar badges / the orphan summary must reflect partially saved attaches; renames affect group names in search rows
      await refresh()
    }
  })
}
async function delGroup(g: ApiGroup) {
  if (!canWrite.value) return
  if (!(await confirmDialog(t('apis.delGroupConfirm', { name: g.name, n: g.apis.length }), t('apis.delGroupTitle')))) return
  try {
    await api.delete(`/knot/groups/${g.id}`)
    toast(t('apis.groupDeletedToast'), 'success')
    refresh()
  } catch (e) { toast(errMsg(e), 'error') }
}

// ---------- Attach (P1-2 single edit entry; re-fetched on every open to keep the mapping fresh) ----------
async function openAttach(g: ApiGroup) {
  if (!canWrite.value) return
  attachGroup.value = g
  attachProgress.value = null
  // Re-GET on every open (others may have created groups / changed attaches on the Repos side); fall back to the cache on failure
  await refresh().catch(() => undefined)
  const attached = new Set(repoLinks.value.filter((l) => l.group_id === g.id).map((l) => l.repo_id))
  attachIds.value = repos.value.filter((r) => attached.has(r.id)).map((r) => r.id)
  attachDlg.value = true
}

async function saveAttach() {
  if (!attachGroup.value || attachSaving.value) return
  attachSaving.value = true
  attachProgress.value = { done: 0, total: 0 }
  try {
    const res = await saveGroupAttach(attachGroup.value.id, attachIds.value, {
      onProgress: (done, total) => (attachProgress.value = { done, total }),
    })
    if (res.ok) {
      attachDlg.value = false
      attachProgress.value = null
      toast(t('apis.attachSavedToast'), 'success')
    } else {
      // Mid-way failure: the modal stays open so it can resume; the first failure toast comes from the interceptor, contextual copy is added here
      toast(t('apis.attachFailedToast', { n: res.done + 1 }), 'warning')
    }
  } catch {
    // Initial mapping fetch failed: the interceptor toasts; the modal stays open for retry
  } finally {
    attachSaving.value = false
  }
  await refresh()
}

// ---------- APIs ----------
// Create no longer requires a selected group up front: the modal defaults to the
// current group but the group select is an explicit required pick (apis-entry).
function openCreate() {
  if (!canWrite.value) return
  if (!groups.value.length) return toast(t('apis.needGroupFirst'), 'error')
  resetForm({ id: null, groupId: currentId.value, name: '', type: 'HTTP', method: 'GET', endpoint: '', note: '', reqSchema: '', respSchema: '' })
  dlg.value = true
}
async function openEdit(row: ApiItem) {
  if (!canWrite.value) return
  try {
    // Parameter trees only exist in the flat parameters of GET /knot/apis/:id; rebuild the request/response trees after fetching
    const { data } = await api.get(`/knot/apis/${row.id}`)
    const d = data.data
    resetForm({
      id: d.id, groupId: d.groupId, name: d.name, type: d.type, method: d.method || 'GET',
      endpoint: d.endpoint, note: d.note || '',
      reqSchema: paramsToSchemaText(d.parameters || [], 'request'),
      respSchema: paramsToSchemaText(d.parameters || [], 'response'),
    })
    dlg.value = true
  } catch (e) { toast(errMsg(e), 'error') }
}
async function save() {
  if (saving.value) return
  await runSave(async () => {
    const f = { ...form }
    // groupId is always submitted with the body: required on create; on edit the field is locked in the UI, so the value is the original group
    const base = { groupId: f.groupId, name: f.name.trim(), endpoint: f.endpoint.trim(), method: f.type === 'HTTP' ? f.method : '', type: f.type, note: f.note || '' }
    const req = f.reqSchema.trim() ? JSON.parse(f.reqSchema) : undefined
    const resp = f.respSchema.trim() ? JSON.parse(f.respSchema) : undefined
    saving.value = true
    try {
      let id = f.id as number
      if (id) await api.patch(`/knot/apis/${id}`, base)
      else id = (await api.post('/knot/apis', base)).data.data.id
      // request/response each submit their parameter tree; blank skips it (stored parameters are not overwritten)
      if (req !== undefined) await api.put(`/knot/apis/${id}/parameters`, { paramType: 'request', parameters: schemaToNodes(req) })
      if (resp !== undefined) await api.put(`/knot/apis/${id}/parameters`, { paramType: 'response', parameters: schemaToNodes(resp) })
      dlg.value = false
      refresh()
    } catch (e) { toast(errMsg(e), 'error') } finally { saving.value = false }
  })
}
async function del(row: ApiItem) {
  if (!canWrite.value) return
  if (!(await confirmDialog(t('apis.delApiConfirm', { name: row.name })))) return
  await api.delete(`/knot/apis/${row.id}`)
  refresh()
}
async function dup(row: ApiItem) {
  if (!canWrite.value) return
  try {
    await api.post(`/knot/apis/${row.id}/duplicate`)
    toast(t('apis.dupToast'), 'success')
    refresh()
  } catch (e) { toast(errMsg(e), 'error') }
}

// ---------- JSON Schema ↔ ParamNode ----------
const TYPE_MAP: Record<string, string> = { integer: 'number', number: 'number', string: 'string', boolean: 'boolean', array: 'array', object: 'object' }
function schemaType(s: any): string {
  const t = typeof s?.type === 'string' ? TYPE_MAP[s.type] : ''
  return t || (s?.properties ? 'object' : 'string')
}
function schemaToNodes(schema: any): ParamNode[] {
  const props = schema?.properties
  if (!props || typeof props !== 'object') return []
  const req = new Set(Array.isArray(schema.required) ? schema.required : [])
  return Object.keys(props).map((k) => propertyToNode(k, props[k], req.has(k)))
}
function propertyToNode(name: string, s: any, required: boolean): ParamNode {
  const type = schemaType(s)
  const node: ParamNode = { name, type, required, description: typeof s?.description === 'string' ? s.description : '', children: [] }
  if (type === 'object') node.children = schemaToNodes(s)
  else if (type === 'array') node.children = itemsToNodes(s?.items)
  return node
}
function itemsToNodes(items: any): ParamNode[] {
  if (!items || typeof items !== 'object') return []
  if (schemaType(items) === 'object') return schemaToNodes(items)
  return [propertyToNode('item', items, false)]
}
// Reverse: parameter tree → JSON Schema, used to backfill the textarea when editing
function paramsToSchemaText(flat: ParamRow[], paramType: string): string {
  const rows = flat.filter((p) => p.paramType === paramType)
  if (!rows.length) return ''
  const byId = new Map(rows.map((r) => [r.id, r]))
  const kids = new Map<number, ParamRow[]>()
  const roots: ParamRow[] = []
  for (const r of rows) {
    if (r.parentId != null && byId.has(r.parentId)) kids.set(r.parentId, [...(kids.get(r.parentId) || []), r])
    else roots.push(r)
  }
  const conv = (r: ParamRow): ParamNode => ({
    name: r.name, type: r.type, required: !!r.required, description: r.description || '',
    children: (kids.get(r.id) || []).map(conv),
  })
  return JSON.stringify(nodesToSchema(roots.map(conv)), null, 2)
}
function nodesToSchema(nodes: ParamNode[]): any {
  const properties: any = {}
  const required: string[] = []
  for (const n of nodes) { properties[n.name] = nodeToSchema(n); if (n.required) required.push(n.name) }
  return { type: 'object', properties, ...(required.length ? { required } : {}) }
}
function nodeToSchema(n: ParamNode): any {
  const s: any = { type: n.type }
  if (n.description) s.description = n.description
  if (n.type === 'object') {
    const required: string[] = []
    const properties: any = {}
    for (const c of n.children || []) { properties[c.name] = nodeToSchema(c); if (c.required) required.push(c.name) }
    s.properties = properties
    if (required.length) s.required = required
  } else if (n.type === 'array') {
    const kids = n.children || []
    if (kids.length === 1 && kids[0].name === 'item') s.items = nodeToSchema(kids[0])
    else if (kids.length) {
      const properties: any = {}
      const required: string[] = []
      for (const c of kids) { properties[c.name] = nodeToSchema(c); if (c.required) required.push(c.name) }
      s.items = { type: 'object', properties, ...(required.length ? { required } : {}) }
    }
  }
  return s
}

// ---------- Import ----------
function openImport() {
  if (!canWrite.value) return
  importFile.value = null
  importPreview.value = null
  importDlg.value = true
}
function onImportFile(e: Event) {
  importFile.value = (e.target as HTMLInputElement).files?.[0] || null
  importPreview.value = null
}
async function doImport(dryRun: boolean) {
  if (!importFile.value) return
  const fd = new FormData()
  fd.append('file', importFile.value)
  if (dryRun) fd.append('dryRun', 'true')
  importing.value = true
  try {
    const { data } = await api.post('/knot/import', fd)
    if (dryRun) {
      importPreview.value = data.data
    } else {
      toast(t('apis.importedToast', { n: data.data.apisImported }), 'success')
      importDlg.value = false
      refresh()
    }
  } catch (e) { toast(errMsg(e), 'error') } finally { importing.value = false }
}

// ---------- Export ----------
function openExport() {
  exportScope.value = checkedIds.value.length ? 'selected' : 'group'
  exportDlg.value = true
}
async function doExport() {
  try {
    const { data, headers } = await api.post('/knot/export', { apiIds: exportIds.value, format: exportFormat.value }, { responseType: 'blob' })
    const m = /filename="?([^";]+)"?/.exec(headers['content-disposition'] || '')
    const blob = data instanceof Blob ? data : new Blob([data])
    const a = document.createElement('a')
    a.href = URL.createObjectURL(blob)
    a.download = m?.[1] || `knot-export.${exportFormat.value === 'html' ? 'html' : 'json'}`
    a.click()
    URL.revokeObjectURL(a.href)
    exportDlg.value = false
  } catch (e) {
    let msg = errMsg(e)
    if (e?.response?.data instanceof Blob) {
      try { msg = JSON.parse(await e.response.data.text()).error || msg } catch { /* keep default */ }
    }
    toast(msg, 'error')
  }
}

// P1-7: ?group={gid} deep-links to the selected group (Repos page badges / legacy jump fallback)
onMounted(() => {
  const g = Number(route.query.group)
  if (g > 0) {
    currentId.value = g
    router.replace({ query: {} })
  }
})
</script>
