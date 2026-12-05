<template>
  <div>
    <PageSkeleton v-if="loading" variant="table" />
    <ErrorState v-else-if="error" :error="error" @retry="reload" />

    <!-- Management and repo views are independent: a user can create and index a
         standalone KB without any code repo. The repo empty state is scoped to
         the four-doc pane below, not the whole page. -->
    <template v-else>
      <div class="flex flex-wrap items-center gap-2 mb-3">
        <!-- In-page project scope (kb-management §6.1): the same useProject store as the sidebar switcher —
             not a second source of truth. setProject makes Layout's router-view :key remount this page,
             so the /kb aggregate reloads narrowed by the interceptor-injected project_id. -->
        <select
          class="select select-bordered select-sm w-44"
          :value="project.projectId"
          :aria-label="t('kb.projectScope')"
          @change="onProjectChange"
        >
          <option :value="0">{{ t('common.allProjects') }}</option>
          <option v-for="p in project.projects" :key="p.id" :value="p.id">{{ p.name }}</option>
        </select>
        <div v-if="repos.length" class="join">
          <input
            v-model.trim="keyword"
            class="input input-bordered input-sm join-item w-72"
            :placeholder="t('kb.searchPlaceholder')"
            :aria-label="t('kb.searchLabel')"
            type="search"
          />
          <span v-if="searching" class="btn btn-sm btn-ghost pointer-events-none join-item">
            <span class="loading loading-spinner loading-xs"></span>
          </span>
        </div>
        <!-- Match count while a term is active (empty keyword = full aggregate view, no notice) -->
        <p v-if="keyword" class="text-xs text-base-content/50">
          {{ t('kb.matchCount', { matched: visibleRepos.length, total: repos.length }) }}
        </p>
      </div>

      <!-- kbcli management surface (S4.3): project bases, add flow, discovery and index
           status. The four-document code-KB view below stays untouched. Management is
           project-scoped; "all projects" keeps the code-KB aggregate only. -->
      <section v-if="project.projectId" class="card bg-base-100 shadow-sm mb-4" :aria-label="t('kb.manage.title')">
        <div class="card-body p-4 gap-4">
          <div>
            <h2 class="text-base font-semibold">{{ t('kb.manage.title') }}</h2>
            <p class="text-xs text-base-content/50">{{ t('kb.manage.subtitle') }}</p>
          </div>

          <div class="grid grid-cols-1 lg:grid-cols-2 gap-4 items-start">
            <!-- Current project KB list (kbcli bases) -->
            <section class="card bg-base-200/40" :aria-label="t('kb.manage.listTitle')">
              <div class="card-body p-3 gap-2">
                <h3 class="text-sm font-semibold">{{ t('kb.manage.listTitle') }}</h3>
                <p v-if="!baseRows.length" class="text-xs text-base-content/50">{{ t('kb.manage.empty') }}</p>
                <div v-else class="overflow-x-auto">
                  <table class="table table-sm">
                    <thead>
                      <tr>
                        <th>{{ t('kb.manage.colName') }}</th><th>{{ t('kb.manage.colOrigin') }}</th>
                        <th>{{ t('kb.manage.colStatus') }}</th><th>{{ t('kb.manage.colUpdated') }}</th>
                        <th>{{ t('kb.manage.colActions') }}</th>
                      </tr>
                    </thead>
                    <tbody>
                      <tr
                        v-for="b in baseRows"
                        :key="b.id"
                        :data-kb-id="b.id"
                        :data-evidence-selected="evidenceBase?.id === b.id ? 'true' : undefined"
                        :class="{ 'ring-1 ring-primary': evidenceBase?.id === b.id }"
                      >
                        <td class="max-w-40 truncate">{{ b.name }}</td>
                        <td>{{ b.origin }}</td>
                        <td>
                          <span class="badge badge-sm" :class="statusBadgeClass(statusFor(b).status)">
                            {{ t(statusKey(statusFor(b).status)) }}
                          </span>
                        </td>
                        <td class="text-xs">{{ formatTime(statusFor(b).built_at) }}</td>
                        <td class="whitespace-nowrap">
                          <DeniedButton
                            class="btn btn-ghost btn-xs"
                            :denied="!canKbWrite"
                            :denied-reason="writeDeniedText"
                            :disabled="kbBusy === b.id"
                            @click="doIndex(b)"
                          >{{ t('kb.manage.index') }}</DeniedButton>
                          <DeniedButton
                            v-if="!isDocsBase(b)"
                            class="btn btn-ghost btn-xs"
                            :denied="!canKbWrite"
                            :denied-reason="writeDeniedText"
                            :disabled="kbBusy === b.id"
                            @click="doSync"
                          >{{ t('kb.manage.update') }}</DeniedButton>
                          <DeniedButton
                            class="btn btn-ghost btn-xs"
                            :denied="!canKbWrite"
                            :denied-reason="writeDeniedText"
                            :disabled="kbBusy === b.id"
                            @click="doRebuild(b)"
                          >{{ t('kb.manage.rebuild') }}</DeniedButton>
                          <DeniedButton
                            v-if="!isDocsBase(b)"
                            class="btn btn-ghost btn-xs text-error"
                            :denied="!canRemoveKB"
                            :denied-reason="removeDeniedText"
                            :disabled="kbBusy === b.id"
                            @click="doRemove(b)"
                          >{{ t('kb.manage.remove') }}</DeniedButton>
                          <button class="btn btn-ghost btn-xs" @click="openDetail(b)">{{ t('kb.manage.details') }}</button>
                        </td>
                      </tr>
                    </tbody>
                  </table>
                </div>
              </div>
            </section>

            <!-- Add KB: SCV analysis directory plus explicit local path -->
            <section class="card bg-base-200/40" :aria-label="t('kb.add.title')">
              <div class="card-body p-3 gap-3">
                <h3 class="text-sm font-semibold">{{ t('kb.add.title') }}</h3>
                <div>
                  <p class="text-xs font-medium">{{ t('kb.add.scvTitle') }}</p>
                  <p class="text-xs text-base-content/50">{{ t('kb.add.scvHint') }}</p>
                  <ul v-if="scvAnalysis.length" class="menu menu-sm w-full">
                    <li v-for="analysis in scvAnalysis" :key="analysis">
                      <div class="flex items-center gap-2">
                        <span class="truncate text-xs flex-1" :title="analysis">{{ analysis }}</span>
                        <DeniedButton
                          class="btn btn-ghost btn-xs"
                          :denied="!canAddKB"
                          :denied-reason="addDeniedText"
                          @click="addBase(analysis, analysis.split('/').filter(Boolean).pop() || 'scv', 'scv')"
                        >{{ t('kb.add.scvAdd') }}</DeniedButton>
                      </div>
                    </li>
                  </ul>
                  <p v-else class="text-xs text-base-content/40">{{ t('kb.add.scvEmpty') }}</p>
                </div>
                <!-- Standalone KB: no repo and no pre-existing directory needed. -->
                <div class="border-t border-base-200 pt-3 flex flex-wrap items-end gap-2">
                  <fieldset class="fieldset flex-1 min-w-40">
                    <legend class="fieldset-legend">{{ t('kb.add.standaloneNameLabel') }}</legend>
                    <input
                      v-model.trim="newStandaloneName"
                      class="input input-bordered input-sm w-full"
                      :aria-label="t('kb.add.standaloneNameLabel')"
                      data-testid="standalone-kb-name"
                    />
                  </fieldset>
                  <DeniedButton
                    class="btn btn-outline btn-primary btn-sm"
                    :denied="!canAddKB"
                    :denied-reason="addDeniedText"
                    :disabled="creating"
                    data-testid="standalone-kb-create"
                    @click="createStandaloneBase"
                  >{{ t('kb.add.standaloneSubmit') }}</DeniedButton>
                </div>
                <p class="text-xs text-base-content/50">{{ t('kb.add.standaloneHint') }}</p>
                <div class="grid grid-cols-1 sm:grid-cols-2 gap-2">
                  <fieldset class="fieldset">
                    <legend class="fieldset-legend">{{ t('kb.add.localPathLabel') }}</legend>
                    <input
                      v-model.trim="newKbRoot"
                      class="input input-bordered input-sm w-full"
                      :aria-label="t('kb.add.localPathLabel')"
                      :placeholder="t('kb.add.localPathPlaceholder')"
                    />
                  </fieldset>
                  <fieldset class="fieldset">
                    <legend class="fieldset-legend">{{ t('kb.add.localNameLabel') }}</legend>
                    <input
                      v-model.trim="newKbName"
                      class="input input-bordered input-sm w-full"
                      :aria-label="t('kb.add.localNameLabel')"
                    />
                  </fieldset>
                </div>
                <DeniedButton
                  class="btn btn-primary btn-sm w-fit"
                  :denied="!canAddKB"
                  :denied-reason="addDeniedText"
                  :disabled="adding"
                  @click="addLocalBase"
                >{{ t('kb.add.submit') }}</DeniedButton>
              </div>
            </section>
          </div>

          <!-- Discovery: read-only. Adding a candidate is an explicit user action. -->
          <section class="card bg-base-200/40" :aria-label="t('kb.discover.title')">
            <div class="card-body p-3 gap-2">
              <div class="flex items-center gap-2">
                <h3 class="text-sm font-semibold">{{ t('kb.discover.title') }}</h3>
                <button class="btn btn-ghost btn-xs" @click="reload">{{ t('kb.discover.refresh') }}</button>
              </div>
              <p class="text-xs text-base-content/50">{{ t('kb.discover.subtitle') }} {{ t('kb.discover.readOnlyNote') }}</p>
              <p v-if="!discovered.length" class="text-xs text-base-content/40">{{ t('kb.discover.empty') }}</p>
              <table v-else class="table table-sm">
                <thead><tr><th>{{ t('kb.discover.colPath') }}</th><th>{{ t('kb.discover.colSource') }}</th><th>{{ t('kb.discover.colAction') }}</th></tr></thead>
                <tbody>
                  <tr v-for="c in discovered" :key="c.path">
                    <td class="text-xs">{{ c.path }}</td>
                    <td>{{ c.source }}</td>
                    <td>
                      <DeniedButton
                        class="btn btn-ghost btn-xs"
                        :denied="!canAddKB"
                        :denied-reason="addDeniedText"
                        @click="addBase(c.path, c.path.split('/').filter(Boolean).pop() || 'kb', 'scv')"
                      >{{ t('kb.discover.add') }}</DeniedButton>
                    </td>
                  </tr>
                </tbody>
              </table>
            </div>
          </section>

          <!-- Index status summary (kb.status) -->
          <section class="card bg-base-200/40" :aria-label="t('kb.status.title')">
            <div class="card-body p-3 gap-2">
              <h3 class="text-sm font-semibold">{{ t('kb.status.title') }}</h3>
              <p v-if="!kbStatuses.length" class="text-xs text-base-content/50">{{ t('kb.status.empty') }}</p>
              <template v-else>
                <p class="text-xs">
                  {{ t('kb.status.summary', { ready: countByStatus('ready'), changed: countByStatus('has_updates'), failed: countByStatus('failed') }) }}
                </p>
                <div class="grid grid-cols-1 md:grid-cols-2 gap-2">
                  <div v-for="s in kbStatuses" :key="s.kb" class="text-xs rounded border border-base-200 p-2">
                    <div class="flex items-center gap-2">
                      <span class="font-medium truncate">{{ s.kb }}</span>
                      <span class="badge badge-sm" :class="statusBadgeClass(s.status)">{{ t(statusKey(s.status)) }}</span>
                    </div>
                    <p v-if="s.built_at" class="text-base-content/60">{{ t('kb.status.builtAt', { time: formatTime(s.built_at) }) }}</p>
                    <p v-if="s.changed_files" class="text-warning">{{ t('kb.status.changedFiles', { n: s.changed_files }) }}</p>
                    <p v-if="s.last_error" class="text-error" role="alert">{{ t('kb.status.lastError', { msg: s.last_error }) }}</p>
                  </div>
                </div>
              </template>
              <!-- Project-wide KB operations (S4): schedule is read from GET /kb/status and
                   written through PUT /kb/schedule; verify/materialize are explicit writes. -->
              <div class="flex flex-wrap items-center gap-2 border-t border-base-200 pt-2">
                <fieldset class="fieldset">
                  <legend class="fieldset-legend">{{ t('kb.manage.schedule') }}</legend>
                  <input
                    v-model.number="scheduleMinutes"
                    type="number"
                    min="1"
                    class="input input-bordered input-sm w-24"
                    :aria-label="t('kb.manage.schedule')"
                    :disabled="statusBusy"
                  />
                </fieldset>
                <DeniedButton
                  class="btn btn-sm"
                  :denied="!canKbWrite"
                  :denied-reason="writeDeniedText"
                  :disabled="statusBusy"
                  @click="doSaveSchedule"
                >{{ t('kb.manage.saveSchedule') }}</DeniedButton>
                <DeniedButton
                  class="btn btn-sm"
                  :denied="!canKbWrite"
                  :denied-reason="writeDeniedText"
                  :disabled="statusBusy"
                  @click="doVerify"
                >{{ t('kb.manage.verify') }}</DeniedButton>
                <DeniedButton
                  class="btn btn-sm"
                  :denied="!canKbWrite"
                  :denied-reason="writeDeniedText"
                  :disabled="statusBusy"
                  @click="doMaterialize"
                >{{ t('kb.manage.materialize') }}</DeniedButton>
              </div>
            </div>
          </section>
        </div>
      </section>

      <!-- Index detail: right-side subpage (DetailPanel), never a modal -->
      <DetailPanel :open="detailOpen" :title="t('kb.manage.detailTitle', { name: detailBase?.name || '' })" @close="detailOpen = false">
        <template v-if="detailBase">
          <dl class="grid grid-cols-[10rem_1fr] gap-y-2 text-sm">
            <dt class="text-base-content/50">{{ t('kb.manage.detailRoot') }}</dt><dd class="break-all">{{ detailBase.root }}</dd>
            <dt class="text-base-content/50">{{ t('kb.manage.detailIndexPath') }}</dt><dd class="break-all">{{ detailStatus.kb }} · #{{ detailBase.index_id }}</dd>
            <dt class="text-base-content/50">{{ t('kb.manage.detailRevision') }}</dt><dd>{{ detailStatus.chunks }} {{ t('kb.docUnit') }}</dd>
            <dt class="text-base-content/50">{{ t('kb.manage.detailChunks') }}</dt><dd>{{ detailStatus.chunks }}</dd>
            <dt class="text-base-content/50">{{ t('kb.manage.detailBuiltAt') }}</dt><dd>{{ formatTime(detailStatus.built_at) }}</dd>
            <dt class="text-base-content/50">{{ t('kb.manage.detailChangedFiles') }}</dt><dd>{{ detailStatus.changed_files }}</dd>
            <dt class="text-base-content/50">{{ t('kb.manage.detailLastError') }}</dt><dd>{{ detailStatus.last_error || '—' }}</dd>
            <dt class="text-base-content/50">{{ t('kb.manage.detailMaterialHash') }}</dt><dd class="break-all">{{ detailStatus.material_hash || '—' }}</dd>
          </dl>
        </template>
      </DetailPanel>

      <!-- Evidence deep link from chat: right-side subpage, not a modal -->
      <DetailPanel
        :open="evidenceOpen"
        :title="t('kb.evidence.title', { kb: evidenceBase?.name || evidenceKb })"
        @close="evidenceOpen = false"
      >
        <template v-if="evidenceBase">
          <dl class="grid grid-cols-[10rem_1fr] gap-y-2 text-sm">
            <dt class="text-base-content/50">{{ t('kb.evidence.kb') }}</dt>
            <dd class="break-all">{{ evidenceBase.name }} <span class="badge badge-ghost badge-xs">{{ evidenceBase.origin }}</span></dd>
            <dt class="text-base-content/50">{{ t('kb.evidence.path') }}</dt>
            <dd class="break-all font-mono" data-testid="evidence-path">{{ evidencePath }}</dd>
            <dt class="text-base-content/50">{{ t('kb.evidence.root') }}</dt>
            <dd class="break-all">{{ evidenceBase.root }}</dd>
            <dt class="text-base-content/50">{{ t('kb.evidence.status') }}</dt>
            <dd>{{ t(statusKey(statusFor(evidenceBase).status)) }}</dd>
          </dl>
        </template>
      </DetailPanel>

      <!-- No repo yet: only the four-doc pane is gated; KB management above stays usable. -->
      <div v-if="!repos.length" class="card bg-base-100 shadow-sm">
        <div class="card-body items-center text-center gap-3 py-16">
          <Icon name="book-open" :size="36" class="opacity-30" />
          <p class="max-w-md">{{ t('kb.emptyGuide') }}</p>
          <button class="btn btn-sm btn-outline btn-primary" @click="router.push('/materials/repos')">
            {{ t('kb.goRepos') }}
          </button>
        </div>
      </div>

      <!-- Search empty-result state: notice + clear (keeps the search box reachable above) -->
      <div v-else-if="!visibleRepos.length" class="card bg-base-100 shadow-sm">
        <div class="card-body items-center text-center gap-3 py-16">
          <Icon name="book-open" :size="36" class="opacity-30" />
          <p class="max-w-md">{{ t('kb.emptyFiltered') }}</p>
          <button class="btn btn-sm btn-outline btn-primary" @click="keyword = ''">{{ t('kb.clearSearch') }}</button>
        </div>
      </div>

      <div v-else class="grid grid-cols-1 lg:grid-cols-[15rem_1fr] gap-4 items-start">
        <nav class="card bg-base-100 shadow-sm py-2" :aria-label="t('kb.repoList')">
          <ul class="menu w-full gap-0.5 px-1">
            <template v-for="group in repoGroups" :key="group.key">
              <!-- Project group header (kb-management §6.1): a non-button li.menu-title so the e2e button
                   counts over the repo list stay stable; rendered only in the all-projects view (a single
                   project view is a flat list). Empty groups never produce a header (computed from the
                   visible list); repos missing from GET /repos fall into the "ungrouped" bucket (edge B-5). -->
              <li v-if="isAllProjects" class="menu-title px-2 pt-2 pb-1">
                <span class="text-xs truncate">{{ group.label }}</span>
              </li>
              <li v-for="r in group.repos" :key="r.repo_id">
                <button
                  :class="{ 'menu-active': r.repo_id === activeRepoId }"
                  :aria-current="r.repo_id === activeRepoId ? 'true' : undefined"
                  class="w-full"
                  @click="switchRepo(r.repo_id)"
                >
                  <Icon name="git-branch" :size="16" class="shrink-0" />
                  <span class="truncate" :title="r.repo_name">{{ r.repo_name }}</span>
                  <span class="badge badge-ghost badge-sm ms-auto shrink-0">{{ r.docs.length }}</span>
                </button>
              </li>
            </template>
          </ul>
        </nav>

        <section class="card bg-base-100 shadow-sm min-w-0" :aria-label="activeRepo?.repo_name">
          <div class="card-body p-4 gap-3">
            <div class="flex items-center justify-between gap-2 min-w-0">
              <h2 class="text-sm font-semibold truncate">{{ activeRepo?.repo_name }}</h2>
              <!-- While the editor is open the save/cancel pair replaces the management cluster (design B-2).
                   State semantics — real :disabled: dirty/saving are transient states, not permission
                   denials (disabled-semantics matrix, UIUX C+D). -->
              <div v-if="editingActive" class="flex items-center gap-1 shrink-0">
                <button
                  class="btn btn-ghost btn-xs"
                  :disabled="saving"
                  @click="cancelEdit"
                >{{ t('kb.cancelEdit') }}</button>
                <button
                  class="btn btn-primary btn-xs"
                  :disabled="!dirty || saving"
                  @click="saveEdit"
                >
                  <span v-if="saving" class="loading loading-spinner loading-xs"></span>{{ saving ? t('kb.savingEdit') : t('kb.saveEdit') }}
                </button>
              </div>
              <!-- Management cluster (kb-management §6.1): rendered but denied without kb:write (same
                   PM-readonly paradigm as the APIs page — not v-if-hidden). FILE_INDEX has no edit entry
                   (product ruling D-KB1: machine artifact, regenerate/delete only). Permission →
                   DeniedButton (aria-disabled + toast); any in-flight write is a state disable for the
                   whole cluster, keeping the operations mutually exclusive. -->
              <div v-else class="flex items-center gap-1 shrink-0">
                <DeniedButton
                  v-if="activeKind !== 'FILE_INDEX'"
                  class="btn btn-ghost btn-xs"
                  :denied="!canKbWrite"
                  :denied-reason="deniedText"
                  :disabled="busy"
                  @click="startEdit"
                >{{ t('kb.actionEdit') }}</DeniedButton>
                <DeniedButton
                  class="btn btn-ghost btn-xs"
                  :denied="!canKbWrite"
                  :denied-reason="deniedText"
                  :disabled="busy"
                  @click="delDoc"
                >{{ t('kb.actionDelete') }}</DeniedButton>
                <DeniedButton
                  class="btn btn-ghost btn-xs"
                  :denied="!canKbWrite"
                  :denied-reason="deniedText"
                  :disabled="busy"
                  @click="regen"
                >
                  <span v-if="regenerating" class="loading loading-spinner loading-xs"></span>{{ regenerating ? t('kb.regenRunning') : t('kb.actionRegenerate') }}
                </DeniedButton>
              </div>
              <span class="text-xs text-base-content/40 shrink-0">{{ activeRepo?.docs.length }} {{ t('kb.docUnit') }}</span>
            </div>
            <div class="flex flex-wrap items-center gap-2">
              <div class="tabs tabs-bordered" role="tablist" :aria-label="t('kb.docTabs')">
                <button
                  v-for="d in activeDocs"
                  :key="d.kind"
                  role="tab"
                  class="tab"
                  :aria-selected="activeKind === d.kind ? 'true' : 'false'"
                  :class="{ 'tab-active': activeKind === d.kind }"
                  @click="switchKind(d.kind)"
                >{{ d.kind }}</button>
              </div>
              <!-- Missing-kind manual creation (kb-management §6.1: PUT upsert); FILE_INDEX is excluded
                   (D-KB1 — the perception pipeline is its only producer, regenerate instead) -->
              <DeniedButton
                v-for="k in missingKinds"
                :key="k"
                class="btn btn-ghost btn-xs text-base-content/60"
                :denied="!canKbWrite"
                :denied-reason="deniedText"
                :disabled="busy"
                @click="startCreate(k)"
              >+ {{ t('kb.createMissing', { kind: k }) }}</DeniedButton>
            </div>
            <!-- Edit mode (design B-2): the unified Vditor markdown editor replaces the rendered view
                 (ruling #4 — its input events drive the draft, so the dirty guard keeps working);
                 tab/repo/project switches while dirty go through confirmDialog (discard guard) -->
            <MarkdownEditor
              v-if="editingActive"
              v-model="draft"
              min-height="40vh"
              testid="md-editor-kb"
              :aria-label="t('kb.editDocTitle')"
            />
            <!-- md rendering (sidebar IA §14.10): S8 markdown.ts — escape-first XSS-safe renderer,
                 fenced blocks become pre/code with whitespace preserved; .md-body global styles (style.css).
                 Mermaid fences render in-place (2026-11-20) via the useMermaid watcher -->
            <div
              v-else
              ref="mdRef"
              class="md-body max-h-[55vh] overflow-auto rounded border border-base-200 bg-base-100 p-3"
              v-html="renderedDoc"
            ></div>
          </div>
        </section>
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { api } from '../api/http'
import { useAsyncPage } from '../ui/useAsyncPage'
import {
  createKBBase, discoverKBs, getKBStatus, indexKB, listKBBases, listSCVRepos, materializeKB, rebuildKB,
  removeKBBase, setKBSchedule, syncKB, verifyKB,
  type KBBase, type KBStatusView, type KBDiscoverCandidate, type SCVResponse,
} from '../api/kb'
import { renderMarkdown } from '../ui/markdown'
import { useMermaid } from '../ui/useMermaid'
import { useDebouncedSearch } from '../ui/useDebouncedSearch'
import { useDirtyConfirm } from '../ui/useDirtyConfirm'
import { confirmDialog, toast } from '../ui/feedback'
import { rbacDeniedText } from '../ui/labels'
import { useProject } from '../stores/project'
import { useAuth } from '../stores/auth'
import PageSkeleton from '../ui/PageSkeleton.vue'
import ErrorState from '../ui/ErrorState.vue'
import Icon from '../ui/Icon.vue'
import DeniedButton from '../ui/DeniedButton.vue'
import DetailPanel from '../ui/DetailPanel.vue'
import MarkdownEditor from '../ui/MarkdownEditor.vue'

interface KBDocItem {
  kind: string
  content: string
}
interface KBRepoDocs {
  repo_id: number
  repo_name: string
  docs: KBDocItem[]
}
// Row of GET /repos (_skipProject): repo → project mapping for the all-projects grouping.
// The /kb aggregate itself carries no project fields, so the grouping joins the two by repo id.
interface RepoMeta {
  id: number
  name: string
  project_id: number | null
  project_name: string | null
}

const { t } = useI18n()
const router = useRouter()
const route = useRoute()
const project = useProject()
const auth = useAuth()
onMounted(() => project.ensureLoaded())

// Four states (E2 contract): one GET /kb aggregate returns the repo-grouped four-doc set (project_id is
// injected by the global interceptor for the current project; switching projects remounts this page via
// Layout's :key for an automatic reload). GET /repos rides along (_skipProject: the mapping must cover
// every repo of the aggregate regardless of the current scope). _silent: failures surface through
// ErrorState, not the global toast.
const { data, loading, error, reload } = useAsyncPage(async () => {
  // kbcli management data is project-scoped; "all projects" keeps the code-KB aggregate only.
  // Each management read degrades independently so an unavailable engine never hides the
  // existing four-document view (the page-level ErrorState stays reserved for /kb itself).
  const projectId = project.projectId || 0
  const [kb, repoList, bases, status, discovered, scv] = await Promise.all([
    api.get('/kb', { _silent: true }),
    api.get('/repos', { _silent: true, _skipProject: true }),
    projectId
      ? listKBBases(projectId).catch(() => ({ data: [] as KBBase[] }))
      : Promise.resolve({ data: [] as KBBase[] }),
    projectId
      ? getKBStatus(projectId).catch(() => ({ data: { statuses: [] as KBStatusView[], interval_minutes: 5 } }))
      : Promise.resolve({ data: { statuses: [] as KBStatusView[], interval_minutes: 5 } }),
    discoverKBs().catch(() => ({ data: { candidates: [] as KBDiscoverCandidate[] } })),
    listSCVRepos().catch(() => ({ data: null as SCVResponse | null })),
  ])
  return {
    kb: (kb.data || []) as KBRepoDocs[],
    meta: (repoList.data || []) as RepoMeta[],
    bases: bases.data || [],
    statuses: status.data?.statuses || [],
    interval: status.data?.interval_minutes || 5,
    candidates: discovered.data?.candidates || [],
    scv: scv.data,
  }
}, { watchDeps: () => project.projectId })
const repos = computed(() => data.value?.kb || [])
const repoMeta = computed(() => {
  const m = new Map<number, RepoMeta>()
  for (const r of data.value?.meta || []) m.set(r.id, r)
  return m
})

// ---------- Project scope (kb-management §6.1) ----------
const isAllProjects = computed(() => project.projectId === 0)
// Dirty edit guard on scope switch: canceled → snap the <select> back to the store value
async function onProjectChange(e: Event) {
  const el = e.target as HTMLSelectElement
  const id = Number(el.value) || 0
  if (id === project.projectId) return
  if (dirty.value && !(await confirmDiscard())) {
    el.value = String(project.projectId)
    return
  }
  project.setProject(id)
}

// Repo list grouped by project — headers only in the all-projects view (single project = flat list).
// Group order follows the project-switcher list; unmapped projects keep first-appearance order; the
// ungrouped bucket goes last. Empty groups never materialize (the source is the already-filtered list).
interface RepoGroup {
  key: string
  label: string
  repos: KBRepoDocs[]
}
const repoGroups = computed<RepoGroup[]>(() => {
  const list = visibleRepos.value
  if (!isAllProjects.value) return [{ key: 'project', label: '', repos: list }]
  const groups: RepoGroup[] = []
  const byKey = new Map<string, RepoGroup>()
  for (const r of list) {
    const meta = repoMeta.value.get(r.repo_id)
    const key = meta?.project_id ? `p${meta.project_id}` : 'ungrouped'
    let g = byKey.get(key)
    if (!g) {
      g = { key, label: meta?.project_name || t('kb.ungroupedProject'), repos: [] }
      byKey.set(key, g)
      groups.push(g)
    }
    g.repos.push(r)
  }
  const order = (g: RepoGroup) => {
    if (g.key === 'ungrouped') return 1_000_000
    const idx = project.projects.findIndex((p) => `p${p.id}` === g.key)
    return idx >= 0 ? idx : 500_000
  }
  return groups.sort((a, b) => order(a) - order(b))
})

// ---------- Cross-repo search (sidebar IA §14.10) ----------
// Client-side filter over the already-fetched aggregate: repo name / doc kind / doc content,
// case-insensitive includes. The flat list IS the cross-repo aggregate view; empty keyword = full list.
const norm = (s: string) => s.toLowerCase()
const docMatches = (d: KBDocItem, kw: string) =>
  norm(d.kind).includes(norm(kw)) || norm(d.content).includes(norm(kw))
const repoMatches = (r: KBRepoDocs, kw: string) =>
  norm(r.repo_name).includes(norm(kw)) || r.docs.some((d) => docMatches(d, kw))

const { keyword, results, searching, refresh: refreshSearch } = useDebouncedSearch({
  mode: 'local',
  local: {
    source: () => repos.value,
    predicate: (r, kw) => repoMatches(r as KBRepoDocs, kw),
  },
})
// After the aggregate reloads (reload swapped the array reference), re-filter with the active
// keyword — same pattern as DataTable's watch(rows) → search.refresh()
watch(repos, () => refreshSearch())
// Debounced: results only hold a subset while a term is active; clearing resets to the full aggregate
const visibleRepos = computed(() => (keyword.value ? (results.value as KBRepoDocs[]) : repos.value))

// Selected repo: default to the first entry when data arrives; filtering narrows the list (fall back to
// the first visible repo); if the current one disappears after reload (repo deleted), same fallback applies
const activeRepoId = ref(0)
watch(
  visibleRepos,
  (list) => {
    if (!list.length) return
    if (!list.some((r) => r.repo_id === activeRepoId.value)) activeRepoId.value = list[0].repo_id
  },
  { immediate: true },
)
const activeRepo = computed(() => visibleRepos.value.find((r) => r.repo_id === activeRepoId.value))

// Canonical four-doc order (spec §5): README → SUMMARY → ARCHITECTURE → FILE_INDEX; backend returns kinds alphabetically, unknown kinds appended
const KIND_ORDER = ['README', 'SUMMARY', 'ARCHITECTURE', 'FILE_INDEX']
const kindRank = (k: string) => {
  const i = KIND_ORDER.indexOf(k)
  return i === -1 ? KIND_ORDER.length : i
}
const activeDocs = computed(() =>
  [...(activeRepo.value?.docs || [])].sort((a, b) => kindRank(a.kind) - kindRank(b.kind) || a.kind.localeCompare(b.kind)),
)

// Four-doc tabs: keep the same kind when switching repos (README stays open); fall back to the repo's first doc when missing
const activeKind = ref('')
watch(
  activeDocs,
  (docs) => {
    if (docs.length && !docs.some((d) => d.kind === activeKind.value)) activeKind.value = docs[0].kind
  },
  { immediate: true },
)
const activeDoc = computed(() => activeDocs.value.find((d) => d.kind === activeKind.value))

// While a term is active and the selected repo got filtered in, jump to its first matching doc kind
// (canonical four-doc order above); a name-only repo match keeps the current tab.
watch([visibleRepos, keyword], () => {
  if (!keyword.value || !visibleRepos.value.length) return
  const kinds = activeDocs.value.filter((d) => docMatches(d, keyword.value)).map((d) => d.kind)
  if (kinds.length && !kinds.includes(activeKind.value)) activeKind.value = kinds[0]
})

// ---------- Management (kb-management spec §6.1): edit / create-missing / delete / regenerate ----------
// Permission: kb:write via the global matrix (can() is admin-pass-through). Buttons stay rendered but
// btn-disabled + denied tooltip for read-only roles — the APIs-page PM-readonly paradigm.
const canKbWrite = computed(() => auth.can('kb:write'))
const deniedText = rbacDeniedText(['kb:write'])

// ---------- kbcli management (S4.3) ----------
// Adding follows the backend's kb:add OR material:write; removal is the stricter
// material:write only (spec §10). Write buttons stay rendered for read-only roles
// through DeniedButton; only the destructive confirm path can reach a handler.
const canAddKB = computed(() => auth.can('kb:add') || auth.can('material:write'))
const canRemoveKB = computed(() => auth.can('material:write'))
const writeDeniedText = deniedText
const addDeniedText = rbacDeniedText(['kb:add', 'material:write'])
const removeDeniedText = rbacDeniedText(['material:write'])

const kbBases = computed(() => data.value?.bases || [])
// The docs KB is a system pseudo-base: its negative id is the engine's project-scoped
// address. Keep it addressable in the same table, after the user-added bases.
const isDocsBase = (b: KBBase) => b.kind === 'docs' || b.id < 0
const baseRows = computed(() => {
  const docs = kbBases.value.filter(isDocsBase)
  return [...kbBases.value.filter((b) => !isDocsBase(b)), ...docs]
})

// Chat's "Open source" link lands here as ?kb=&path=. Resolve the engine KB id
// (docs, or base-N) against the bases that just loaded and open the referenced
// path in the same right-side subpage pattern as the base details — never a modal.
const evidenceKb = computed(() => String(route.query.kb || ''))
const evidencePath = computed(() => String(route.query.path || ''))
const evidenceBase = ref<KBBase | null>(null)
const evidenceOpen = ref(false)
watch(
  [data, evidenceKb, evidencePath],
  () => {
    const kb = evidenceKb.value
    if (!kb || !evidencePath.value) {
      evidenceBase.value = null
      evidenceOpen.value = false
      return
    }
    const base = baseRows.value.find((b) =>
      (kb === 'docs' && isDocsBase(b)) || kb === `base-${b.id}` || b.name === kb,
    )
    if (!base) return
    evidenceBase.value = base
    evidenceOpen.value = true
  },
  { immediate: true },
)

const kbStatuses = computed(() => data.value?.statuses || [])
const discovered = computed(() => data.value?.candidates || [])
// SCV analysis directories come from both known SCV homes; dedupe by real path.
const scvAnalysis = computed(() => {
  const out: string[] = []
  for (const source of data.value?.scv?.sources || []) {
    if (source.analysis && !out.includes(source.analysis)) out.push(source.analysis)
  }
  return out
})

const emptyStatus = (): KBStatusView => ({
  kb: '', status: 'not_built', chunks: 0, built_at: '', changed_files: 0, hash_mismatch: false,
})
const statusOf = (baseId: number): KBStatusView =>
  kbStatuses.value.find((s) => s.kb === `base-${baseId}`) || emptyStatus()
// Engine status for docs is keyed by the engine id "docs", not by a base id.
// The row's status from GET /kb/bases is the fallback before the first status read.
const statusFor = (b: KBBase): KBStatusView =>
  isDocsBase(b)
    ? kbStatuses.value.find((s) => s.kb === 'docs') || { ...emptyStatus(), kb: 'docs', status: b.status || 'not_built' }
    : statusOf(b.id)
const countByStatus = (status: string) => kbStatuses.value.filter((s) => s.status === status).length
// Engine status values are snake_case; the S4.1 i18n keys use camelCase.
const statusKey = (status: string) => `kb.status.${({
  not_built: 'notBuilt', has_updates: 'hasUpdates', needs_rebuild: 'needsRebuild',
}[status] || status)}`
const statusBadgeClass = (status: string) => ({
  ready: 'badge-success', has_updates: 'badge-warning', needs_rebuild: 'badge-warning',
  failed: 'badge-error', building: 'badge-info', updating: 'badge-info',
}[status] || 'badge-ghost')
const formatTime = (value: string) => (value ? new Date(value).toLocaleString() : '—')

const kbBusy = ref<number | null>(null)
// Project-wide operations share one busy flag; the per-base actions use kbBusy.
const statusBusy = ref(false)
const scheduleMinutes = ref(5)
watch(
  () => data.value?.interval,
  (minutes) => { if (minutes) scheduleMinutes.value = minutes },
  { immediate: true },
)
const adding = ref(false)
const creating = ref(false)
const newKbRoot = ref('')
const newKbName = ref('')
const newStandaloneName = ref('')

async function addBase(root: string, name: string, origin: string) {
  const projectId = project.projectId
  if (!projectId || !canAddKB.value || adding.value) return
  adding.value = true
  try {
    await api.post('/kb/bases', { project_id: projectId, name, root, origin })
    toast(t('kb.add.addedToast', { name }), 'success')
    await reload()
  } catch {
    // Interceptor already toasted
  } finally {
    adding.value = false
  }
}

async function createStandaloneBase() {
  const projectId = project.projectId
  const name = newStandaloneName.value
  if (!projectId || !name || !canAddKB.value || creating.value) return
  creating.value = true
  try {
    await createKBBase(projectId, name)
    toast(t('kb.add.standaloneAddedToast', { name }), 'success')
    newStandaloneName.value = ''
    await reload()
  } catch {
    // Interceptor already toasted
  } finally {
    creating.value = false
  }
}

function addLocalBase() {
  if (!newKbRoot.value) {
    toast(t('kb.add.errPath'), 'error')
    return
  }
  if (!newKbName.value) {
    toast(t('kb.add.errName'), 'error')
    return
  }
  void addBase(newKbRoot.value, newKbName.value, 'manual').then(() => {
    newKbRoot.value = ''
    newKbName.value = ''
  })
}

async function doIndex(b: KBBase) {
  if (kbBusy.value !== null || !canKbWrite.value) return
  kbBusy.value = b.id
  try {
    await indexKB(project.projectId, b.id)
    toast(t('kb.manage.indexToast', { name: b.name }), 'success')
    await reload()
  } catch {
    // Interceptor already toasted
  } finally {
    kbBusy.value = null
  }
}

async function doSync() {
  if (kbBusy.value !== null || !canKbWrite.value) return
  kbBusy.value = -1
  try {
    await syncKB(project.projectId)
    // The refreshed status section is the feedback; no extra success toast needed.
    await reload()
  } catch {
    // Interceptor already toasted
  } finally {
    kbBusy.value = null
  }
}

async function doSaveSchedule() {
  if (statusBusy.value || !canKbWrite.value) return
  const minutes = Number(scheduleMinutes.value)
  if (!Number.isInteger(minutes) || minutes <= 0) {
    toast(t('kb.manage.errSchedule'), 'error')
    return
  }
  statusBusy.value = true
  try {
    await setKBSchedule(project.projectId, minutes)
    toast(t('kb.manage.scheduleToast'), 'success')
    await reload()
  } catch {
    // Interceptor already toasted
  } finally {
    statusBusy.value = false
  }
}

async function doVerify() {
  if (statusBusy.value || !canKbWrite.value) return
  statusBusy.value = true
  try {
    const { data: result } = await verifyKB(project.projectId)
    if (data.value && result?.statuses) data.value = { ...data.value, statuses: result.statuses }
    toast(t('kb.manage.verifyToast'), 'success')
  } catch {
    // Interceptor already toasted
  } finally {
    statusBusy.value = false
  }
}

async function doMaterialize() {
  if (statusBusy.value || !canKbWrite.value) return
  statusBusy.value = true
  try {
    const { data: result } = await materializeKB(project.projectId)
    toast(t('kb.manage.materializeToast', { features: result?.features ?? 0, files: result?.files ?? 0 }), 'success')
  } catch {
    // Interceptor already toasted
  } finally {
    statusBusy.value = false
  }
}

async function doRebuild(b: KBBase) {
  if (kbBusy.value !== null || !canKbWrite.value) return
  if (!(await confirmDialog(t('kb.manage.rebuildConfirm', { name: b.name }), t('kb.manage.title'), {
    confirmText: t('kb.manage.rebuild'), tone: 'danger',
  }))) return
  kbBusy.value = b.id
  try {
    await rebuildKB(project.projectId, b.id)
    toast(t('kb.manage.rebuildToast', { name: b.name }), 'success')
    await reload()
  } catch {
    // Interceptor already toasted
  } finally {
    kbBusy.value = null
  }
}

async function doRemove(b: KBBase) {
  if (kbBusy.value !== null || !canRemoveKB.value) return
  if (!(await confirmDialog(t('kb.manage.removeConfirm', { name: b.name }), t('kb.manage.title'), {
    confirmText: t('kb.manage.remove'), tone: 'danger',
  }))) return
  kbBusy.value = b.id
  try {
    await removeKBBase(b.id)
    toast(t('kb.manage.removeToast', { name: b.name }), 'success')
    await reload()
  } catch {
    // Interceptor already toasted
  } finally {
    kbBusy.value = null
  }
}

const detailOpen = ref(false)
const detailBase = ref<KBBase | null>(null)
function openDetail(b: KBBase) {
  detailBase.value = b
  detailOpen.value = true
}
const detailStatus = computed(() => (detailBase.value ? statusFor(detailBase.value) : emptyStatus()))

// One edit session at a time, keyed by (repo, kind). The editor renders only when the active tab matches
// the session; a watch-driven jump (search auto-selection) stashes it instead of dropping the draft, and
// every click-driven switch asks for confirmation while dirty.
const editing = ref<{ repoId: number; kind: string; draft: string; snapshot: string } | null>(null)
const saving = ref(false)
const deleting = ref(false)
const regenerating = ref(false)
const busy = computed(() => saving.value || deleting.value || regenerating.value)

const editingActive = computed(
  () => !!editing.value && editing.value.repoId === activeRepoId.value && editing.value.kind === activeKind.value,
)
const draft = computed({
  get: () => editing.value?.draft ?? '',
  set: (v: string) => {
    if (editing.value) editing.value.draft = v
  },
})
// dirty = draft differs from the snapshot taken when the session opened (design B.6)
const dirty = computed(() => !!editing.value && editing.value.draft !== editing.value.snapshot)

// Missing kinds offered for manual creation (FILE_INDEX excluded, D-KB1)
const missingKinds = computed(() =>
  ['README', 'SUMMARY', 'ARCHITECTURE'].filter((k) => !(activeRepo.value?.docs || []).some((d) => d.kind === k)),
)

// Replace the aggregate array wholesale (fresh object identity) so the visibleRepos/activeRepoId and
// activeDocs/activeKind fallback watches all fire — in-place splices would leave stale selections.
function setKb(next: KBRepoDocs[]) {
  if (data.value) data.value = { ...data.value, kb: next }
}

// Discard guard (UIUX-G closeout): migrated onto the shared composable with the
// KB-specific copy as overrides (kb.editDocTitle / kb.editingDirtyConfirm replace
// the common.discard* defaults). Call sites keep their explicit dirty checks —
// the composable re-checks isDirty, so a clean state resolves true without a dialog.
const { confirmDiscard } = useDirtyConfirm({
  isDirty: () => dirty.value,
  title: () => t('kb.editDocTitle'),
  message: () => t('kb.editingDirtyConfirm'),
})

// Route-level guard (UIUX-G closeout): in-page switches already asked through
// confirmDiscard; leaving the page (sidebar link / browser back) dropped the
// draft silently. Cancel the navigation unless the user confirms the discard.
onBeforeRouteLeave(async () => {
  if (!(await confirmDiscard())) return false
})

// Full-page unload (tab close / reload) with a dirty draft: the router cannot
// intercept this, so a native beforeunload prompt is the only guard. Component-
// scoped — mounted only while dirty, removed on cleanup.
function onBeforeUnload(e: BeforeUnloadEvent) {
  e.preventDefault()
}
watch(dirty, (d) => {
  if (d) window.addEventListener('beforeunload', onBeforeUnload)
  else window.removeEventListener('beforeunload', onBeforeUnload)
})
onUnmounted(() => window.removeEventListener('beforeunload', onBeforeUnload))

// Shared guard: before overwriting/leaving an unsaved session, ask once
async function maybeDiscardThen(fn: () => void) {
  if (editing.value && dirty.value && !(await confirmDiscard())) return
  editing.value = null
  fn()
}

// Exit the editor; a session opened on a not-yet-existing kind falls back to the first remaining tab
function exitEdit() {
  editing.value = null
  if (activeDocs.value.length && !activeDocs.value.some((d) => d.kind === activeKind.value)) {
    activeKind.value = activeDocs.value[0].kind
  }
}

// Permission guards are gone from these handlers: the cluster entries are DeniedButtons,
// which intercept a denied click with an explaining toast before the handler can run.
function startEdit() {
  if (busy.value || !activeDoc.value) return
  const repoId = activeRepoId.value
  const kind = activeKind.value
  void maybeDiscardThen(() => {
    editing.value = { repoId, kind, draft: activeDoc.value!.content, snapshot: activeDoc.value!.content }
  })
}

function startCreate(kind: string) {
  if (busy.value) return
  const repoId = activeRepoId.value
  void maybeDiscardThen(() => {
    // Open the editor on the missing kind: activeKind points at it, the tab itself appears on save
    activeKind.value = kind
    editing.value = { repoId, kind, draft: '', snapshot: '' }
  })
}

async function cancelEdit() {
  if (saving.value) return
  if (dirty.value && !(await confirmDiscard())) return
  exitEdit()
}

async function saveEdit() {
  const ed = editing.value
  if (!ed || !dirty.value || saving.value || !canKbWrite.value) return
  saving.value = true
  try {
    // PUT /repos/:id/kb/:kind (upsert): 200 returns the stored doc; FILE_INDEX/blank content → 400
    const { data: doc } = await api.put(`/repos/${ed.repoId}/kb/${ed.kind}`, { content: ed.draft })
    const content = (doc as KBDocItem | undefined)?.content ?? ed.draft
    setKb(
      repos.value.map((r) => {
        if (r.repo_id !== ed.repoId) return r
        const existing = r.docs.find((d) => d.kind === ed.kind)
        const docs = existing
          ? r.docs.map((d) => (d.kind === ed.kind ? { ...d, content } : d))
          : [...r.docs, { kind: ed.kind, content }]
        return { ...r, docs }
      }),
    )
    editing.value = null
    toast(t('kb.editedToast', { kind: ed.kind }), 'success')
  } catch {
    // Interceptor already toasted; the editor and the draft stay in place (content not lost)
  } finally {
    saving.value = false
  }
}

async function delDoc() {
  if (busy.value || !activeRepo.value) return
  const repoId = activeRepoId.value
  const repoName = activeRepo.value.repo_name
  const kind = activeKind.value
  const ok = await confirmDialog(t('kb.delDocConfirm', { repo: repoName, kind }), t('kb.delDocTitle'), {
    confirmText: t('kb.actionDelete'),
    tone: 'danger',
  })
  if (!ok) return
  deleting.value = true
  try {
    await api.delete(`/repos/${repoId}/kb/${kind}`)
    setKb(
      repos.value
        .map((r) => (r.repo_id === repoId ? { ...r, docs: r.docs.filter((d) => d.kind !== kind) } : r))
        .filter((r) => r.docs.length > 0), // a repo out of docs leaves the aggregate view; empty overall → page empty state
    )
    if (editing.value && editing.value.repoId === repoId && editing.value.kind === kind) editing.value = null
    // Tabs fall back via the activeDocs watch (first remaining kind)
    toast(t('kb.deletedToast', { kind }), 'success')
  } catch {
    // Interceptor already toasted
  } finally {
    deleting.value = false
  }
}

async function regen() {
  if (busy.value || !activeRepo.value) return
  const repoId = activeRepoId.value
  const repoName = activeRepo.value.repo_name
  const ok = await confirmDialog(t('kb.regenConfirm', { repo: repoName }), t('kb.regenTitle'), {
    confirmText: t('kb.actionRegenerate'),
    tone: 'danger', // overwrites manual edits (kb:write) — destructive despite the "regenerate" name
  })
  if (!ok) return
  // Regeneration overwrites everything, manual edits included — drop any edit session on this repo
  if (editing.value && editing.value.repoId === repoId) editing.value = null
  regenerating.value = true
  try {
    // POST /repos/:id/kb re-runs the perception pipeline (can exceed 1s: the button spins and the
    // whole cluster is disabled meanwhile); 200 returns the refreshed doc list
    const { data: docs } = await api.post(`/repos/${repoId}/kb`)
    setKb(repos.value.map((r) => (r.repo_id === repoId ? { ...r, docs: (docs || []) as KBDocItem[] } : r)))
    toast(t('kb.regenToast', { repo: repoName }), 'success')
  } catch {
    // Interceptor already toasted
  } finally {
    regenerating.value = false
  }
}

// Dirty guards on click-driven navigation (tab / repo); watch-driven jumps (search auto-selection)
// stash the session instead — the draft survives a round trip back to the same tab.
async function switchKind(kind: string) {
  if (kind === activeKind.value) return
  if (dirty.value && !(await confirmDiscard())) return
  editing.value = null
  activeKind.value = kind
}
async function switchRepo(id: number) {
  if (id === activeRepoId.value) return
  if (dirty.value && !(await confirmDiscard())) return
  editing.value = null
  activeRepoId.value = id
}

// md rendering (§14.10): renderMarkdown is escape-first XSS-safe (see ui/markdown.ts), v-html is fine here.
// Mermaid fences in the rendered doc (2026-11-20): the container ref re-runs the
// renderer after every content/remount change (idempotent, already-drawn diagrams skip).
const renderedDoc = computed(() => renderMarkdown(activeDoc.value?.content || ''))
const { mdRef } = useMermaid(() => renderedDoc.value)
</script>
