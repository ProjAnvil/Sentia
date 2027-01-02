<template>
  <div>
    <!-- Global workflows list: every run across features — waiting gates first
         (my-group / assigned-to-me badges). Clicking a row expands its detail
         in place (2026-11-18 ruling): horizontal stage bar + one card per
         stage; gate decisions (approve/reject/retry) and pause/resume live ONLY here —
         the feature page is detail-only. Four states + 10s silent polling. -->
    <div class="flex justify-between items-center mb-3 flex-wrap gap-2">
      <select
        v-model="filter"
        class="select select-bordered select-sm w-36"
        :aria-label="t('workflows.filterAria')"
        data-testid="wf-filter"
      >
        <option value="all">{{ t('workflows.filterAll') }}</option>
        <option value="waiting">{{ t('workflows.filterWaiting') }}</option>
      </select>
      <div class="flex items-center gap-2">
        <span class="text-xs text-base-content/40">{{ t('workflows.runCount', { n: rows.length }) }}</span>
        <DeniedButton
          class="btn btn-primary btn-sm"
          :denied="!canWrite"
          :denied-reason="deniedText"
          data-testid="wf-start-btn"
          @click="openStart"
        >{{ t('workflows.startRun') }}</DeniedButton>
      </div>
    </div>

    <!-- Polling degraded banner (P0-2 contract): ≥3 consecutive silent failures -->
    <div v-if="degraded" class="alert alert-warning text-sm mb-3">{{ t('workflows.degraded') }}</div>

    <PageSkeleton v-if="loading" variant="table" />
    <ErrorState v-else-if="error" :error="error" @retry="reload" />

    <template v-else-if="rows.length">
      <div
        v-for="r in rows"
        :key="r.id"
        class="border-b border-base-300 pb-4 mb-4"
        data-testid="wf-run-row"
      >
        <div class="card-body p-4">
          <!-- Row header: clicking it expands the run detail in place -->
          <div
            class="flex items-center gap-2 flex-wrap text-sm cursor-pointer"
            :aria-expanded="expanded[r.id] ? 'true' : 'false'"
            :data-testid="`wf-toggle-${r.id}`"
            @click="toggleChain(r)"
          >
            <span class="link link-hover font-medium">{{ r.feature_name }}</span>
            <KeyBadge size="xs">{{ t('workflows.runLabel', { key: r.key }) }}</KeyBadge>
            <StatusBadge size="xs" :name="runStatusName(r.status)" :cls="runStatusBadgeClass(r.status)" />
            <span v-if="isMyGroupGate(r)" class="badge badge-xs badge-warning" data-testid="wf-my-group">{{ t('workflows.badgeMyGroup') }}</span>
            <span v-if="isAssignedToMe(r)" class="badge badge-xs badge-info" data-testid="wf-assigned-me">{{ t('workflows.badgeAssignedToMe') }}</span>
            <span class="text-xs text-base-content/50">{{ t('workflows.colInitiator') }}：{{ r.created_by || '—' }} · {{ fmtDate(r.updated_at) }}</span>
            <!-- Hidden while expanded: the stage-actions row below is the single current-stage surface
                   (text-noise pass 2026-11-20: current-node/assignee was rendered twice when expanded) -->
            <span v-if="r.current && !expanded[r.id]" class="text-xs text-base-content/70 ms-auto flex items-center gap-2 flex-wrap">
              {{ t('workflows.currentNode') }}：<span class="font-medium">{{ stageTitle(r.current) }}</span>
              <span v-if="r.current.assignee" class="inline-flex items-center gap-2" :title="t('workflows.assigneeBadge', { name: r.current.assignee })">
                <UserAvatar :name="r.current.assignee" size="xs" anonymous :ring="isAssignedToMe(r)" />
                <span class="max-w-24 truncate">{{ r.current.assignee }}</span>
              </span>
            </span>
            <button
              class="btn btn-xs btn-ghost"
              :aria-label="expanded[r.id] ? t('workflows.collapse') : t('workflows.expand')"
              @click.stop="toggleChain(r)"
            ><span class="inline-block transition-transform" :class="expanded[r.id] ? 'rotate-90' : ''">▸</span></button>
          </div>

          <!-- Expanded detail (2026-11-18 rework): the horizontal stage bar IS the
               navigation — click a dot to select that stage; its content renders in
               the panel below; the current stage's gate actions (approve/reject/retry) plus
               pause/resume/assign sit in one row under the bar. No per-stage cards. -->
          <div v-if="expanded[r.id]" class="mt-2">
            <RunChain
              :nodes="nodeMaps[r.id] || new Map()"
              :selected="selectedStage[r.id]"
              @select="(id: string) => selectStage(r, id)"
            />
            <!-- Follower management lives on the watch surface; participants add employees there -->
            <div class="flex justify-end mt-2">
              <router-link
                class="btn btn-xs btn-ghost"
                :to="`/watched-workflows?run=${r.id}`"
                data-testid="wf-watchers"
              >{{ t('workflows.manageFollowers') }}</router-link>
            </div>

            <!-- Current-stage actions: bound to the run's current node, not the selection -->
            <div
              v-if="currentNode(r)"
              class="flex items-center gap-2 mt-4 flex-wrap border-b border-base-200 pb-3 mb-1"
              data-testid="wf-stage-actions"
            >
              <span class="text-xs text-base-content/50">{{ t('workflows.currentNode') }}：{{ stageTitle(currentNode(r)!) }}</span>
              <StatusBadge size="xs" :name="nodeStatusName(currentNode(r)!.status)" :cls="nodeStatusBadgeClass(currentNode(r)!.status)" />
              <span v-if="currentNode(r)!.assignee" class="inline-flex items-center gap-2" :title="t('workflows.assigneeBadge', { name: currentNode(r)!.assignee })">
                <UserAvatar :name="currentNode(r)!.assignee" size="xs" anonymous :ring="isAssignedToMe(r)" />
                <span class="text-xs max-w-24 truncate">{{ currentNode(r)!.assignee }}</span>
              </span>
              <DeniedButton v-if="currentNode(r)!.node_id === 'B7' && currentNode(r)!.status === 'waiting_gate' && !currentNode(r)!.acceptance_env"
                class="btn btn-primary btn-outline btn-sm min-h-10" :denied="!canConfirm" :denied-reason="confirmDeniedText"
                @click="submitAcceptance(r)">{{ t('workflows.submitAcceptance') }}</DeniedButton>
              <DeniedButton
                v-else-if="currentNode(r)!.status === 'waiting_gate'"
                class="btn btn-success btn-xs"
                :denied="!canConfirm" :denied-reason="confirmDeniedText"
                @click="approve(r, currentNode(r)!)"
              >{{ t('workflows.approve') }}</DeniedButton>
              <DeniedButton
                v-if="currentNode(r)!.status === 'waiting_gate'"
                class="btn btn-error btn-outline btn-xs"
                :denied="!canConfirm" :denied-reason="confirmDeniedText"
                @click="reject(r, currentNode(r)!)"
              >{{ t('workflows.reject') }}</DeniedButton>
              <DeniedButton
                v-if="['failed', 'rejected'].includes(currentNode(r)!.status)"
                class="btn btn-xs"
                :denied="!canWrite" :denied-reason="deniedText"
                @click="retry(r, currentNode(r)!)"
              >{{ t('workflows.retry') }}</DeniedButton>
              <DeniedButton
                v-if="['running', 'waiting_gate'].includes(r.status)"
                class="btn btn-warning btn-xs"
                :denied="!canWrite" :denied-reason="deniedText"
                @click="pause(r)"
              >{{ t('workflows.pause') }}</DeniedButton>
              <DeniedButton
                v-if="r.status === 'paused'"
                class="btn btn-primary btn-outline btn-sm min-h-10"
                :denied="!canWrite" :denied-reason="deniedText"
                @click="resume(r)"
              >{{ t('workflows.resume') }}</DeniedButton>
              <DeniedButton
                v-if="r.status === 'waiting_gate' && r.current"
                class="btn btn-xs btn-outline"
                :denied="!canConfirm" :denied-reason="confirmDeniedText"
                data-testid="wf-assign-btn"
                @click="openAssign(r)"
              >{{ t('workflows.assign') }}</DeniedButton>
              <DeniedButton
                v-if="r.status === 'waiting_gate' && r.current"
                class="btn btn-xs btn-outline"
                :denied="!canConfirm" :denied-reason="confirmDeniedText"
                data-testid="wf-fork-btn"
                @click="fork(r)"
              >{{ t('workflows.forkFromGate') }}</DeniedButton>
            </div>

            <!-- Selected stage's content panel (page-width, below the bar) -->
            <div
              v-if="selectedNode(r)"
              class="mt-4"
              data-testid="wf-stage-panel"
            >
              <div class="flex items-center gap-2 flex-wrap mb-3">
                <h4 class="font-semibold text-sm">{{ stageTitle(selectedNode(r)!) }}</h4>
                <StatusBadge size="xs" :name="nodeStatusName(selectedNode(r)!.status)" :cls="nodeStatusBadgeClass(selectedNode(r)!.status)" />
                <span v-if="selectedNode(r)!.node_id === 'B1'" class="badge badge-xs" :class="stageEditable ? 'badge-success' : 'badge-ghost'">{{ stageEditable ? t('workflows.stageEditable') : t('workflows.stageReadonly') }}</span>
                <span v-if="selectedNode(r)!.gate_comment" class="text-xs text-warning">{{ t('workflows.gateComment', { comment: selectedNode(r)!.gate_comment }) }}</span>
                <span v-if="selectedNode(r)!.error" class="text-xs text-error">{{ selectedNode(r)!.error }}</span>
              </div>
              <div v-if="stageLoading" class="text-xs text-base-content/40 py-6 text-center">{{ t('common.loading') }}</div>
              <template v-else>
                <!-- B1 (requirements analysis): the uploaded documents in full + the AI-distilled
                     requirement entries — NO microservice attribution at this stage (that mapping
                     is B2's output); entries stay editable while the run sits at B1 -->
                <template v-if="selectedNode(r)!.node_id === 'B1'">
                  <h5 class="text-sm font-semibold mb-2" data-testid="wf-prd-section">{{ t('workflows.prdSection') }}</h5>
                  <div v-if="(stageData?.docs || []).length" class="overflow-x-auto rounded border border-base-200 mb-3">
                    <table class="table table-sm">
                      <thead><tr><th>{{ t('fd.colName') }}</th><th>{{ t('fd.prdColStatus') }}</th><th>{{ t('fd.prdColStats') }}</th></tr></thead>
                      <tbody>
                        <template v-for="d in stageData?.docs || []" :key="d.id">
                          <tr :data-testid="`wf-prd-${d.id}`">
                            <!-- name expands the parsed transcription in place (detail-only payload) -->
                            <td class="text-xs">
                              <button
                                class="btn btn-xs btn-ghost btn-link px-0 font-normal no-underline"
                                :aria-label="t('workflows.prdViewParsed', { name: d.original_name })"
                                :aria-expanded="prdOpen[d.id] ? 'true' : 'false'"
                                @click="togglePrd(d, r.feature_id)"
                              >{{ d.original_name }}</button>
                            </td>
                            <td><span class="badge badge-xs" :class="prdStatusOf(d).cls">{{ prdStatusOf(d).text }}</span></td>
                            <td class="text-xs whitespace-nowrap">{{ t('fd.prdDocStats', { n: d.chars, tables: d.tables, images: d.images }) }}</td>
                          </tr>
                          <tr v-if="prdOpen[d.id]">
                            <td colspan="3">
                              <pre class="text-xs whitespace-pre-wrap bg-base-200 rounded p-3 max-h-96 overflow-y-auto" :data-testid="`wf-prd-parsed-${d.id}`">{{ prdParsed[d.id] ?? t('common.loading') }}</pre>
                            </td>
                          </tr>
                        </template>
                      </tbody>
                    </table>
                  </div>
                  <p v-else class="text-xs text-base-content/40 mb-3">{{ t('workflows.prdEmpty') }}</p>

                  <h5 class="text-sm font-semibold mb-2" data-testid="wf-keypoints-section">{{ t('workflows.keyPointsSection') }}</h5>
                  <div class="overflow-x-auto rounded border border-base-200">
                    <table class="table table-sm">
                      <thead><tr><th>{{ t('workflows.reqColTitle') }}</th><th>{{ t('workflows.reqColDesc') }}</th><th v-if="stageEditable" class="w-24"></th></tr></thead>
                      <tbody>
                        <tr v-for="req in stageData?.requirements || []" :key="req.id" :data-testid="`wf-req-${req.id}`">
                          <td class="text-xs align-top">
                            {{ req.title }}
                            <span v-if="req.ambiguity" class="badge badge-xs badge-warning ml-1" :title="req.ambiguity">{{ t('workflows.ambiguity') }}</span>
                          </td>
                          <td class="text-xs align-top max-w-md">
                            <p class="whitespace-pre-wrap">{{ req.description }}</p>
                            <p v-if="req.ambiguity" class="text-warning whitespace-pre-wrap">⚠ {{ req.ambiguity }}</p>
                          </td>
                          <td v-if="stageEditable" class="text-right whitespace-nowrap">
                            <button class="btn btn-xs btn-ghost" @click="editReq = { ...req }">{{ t('workflows.reqEdit') }}</button>
                            <button class="btn btn-xs btn-ghost text-error" @click="removeReq(req)">{{ t('workflows.reqDelete') }}</button>
                          </td>
                        </tr>
                        <!-- inline edit row (editable stage only) -->
                        <tr v-if="editReq" data-testid="wf-req-edit-row">
                          <td colspan="3">
                            <form class="flex gap-2 items-start flex-wrap" @submit.prevent="saveReq">
                              <input v-model="editReq.title" class="input input-bordered input-xs flex-1 min-w-40" :aria-label="t('workflows.reqTitle')" required>
                              <textarea v-model="editReq.description" class="textarea textarea-bordered textarea-xs flex-[2] min-w-60" rows="2" :aria-label="t('workflows.reqDesc')" />
                              <input v-model="editReq.ambiguity" class="input input-bordered input-xs flex-1 min-w-32" :aria-label="t('workflows.reqAmbiguity')" :placeholder="t('workflows.reqAmbiguityPh')">
                              <div class="flex gap-2">
                                <button type="submit" class="btn btn-primary btn-outline btn-sm min-h-10" data-testid="wf-req-save">{{ t('workflows.reqSave') }}</button>
                                <button type="button" class="btn btn-xs" @click="editReq = null">{{ t('workflows.reqCancel') }}</button>
                              </div>
                            </form>
                          </td>
                        </tr>
                      </tbody>
                    </table>
                  </div>
                  <p v-if="!(stageData?.requirements || []).length" class="text-xs text-base-content/40 py-4 text-center">{{ t('workflows.stageEmpty') }}</p>
                </template>
                <!-- B2 (system resolution): every B1 entry mapped onto the registered
                     microservices — repo badges carry the pick reason on hover -->
                <template v-else-if="selectedNode(r)!.node_id === 'B2'">
                  <div class="overflow-x-auto rounded border border-base-200">
                    <table class="table table-sm">
                      <thead><tr><th>{{ t('workflows.reqColTitle') }}</th><th>{{ t('workflows.reqColDesc') }}</th><th>{{ t('workflows.reqColRepos') }}</th></tr></thead>
                      <tbody>
                        <tr v-for="req in stageData?.requirements || []" :key="req.id" :data-testid="`wf-req-${req.id}`">
                          <td class="text-xs align-top">
                            {{ req.title }}
                            <span v-if="req.ambiguity" class="badge badge-xs badge-warning ml-1" :title="req.ambiguity">{{ t('workflows.ambiguity') }}</span>
                          </td>
                          <td class="text-xs align-top max-w-md">
                            <p class="whitespace-pre-wrap">{{ req.description }}</p>
                            <p v-if="req.ambiguity" class="text-warning whitespace-pre-wrap">⚠ {{ req.ambiguity }}</p>
                          </td>
                          <td class="align-top">
                            <span
                              v-for="rr in req.repos || []"
                              :key="rr.repo_id"
                              class="badge badge-xs badge-outline mr-1 cursor-help"
                              :title="rr.reason || rr.repo_name"
                            >{{ rr.repo_name }}</span>
                          </td>
                        </tr>
                      </tbody>
                    </table>
                  </div>
                  <p v-if="!(stageData?.requirements || []).length" class="text-xs text-base-content/40 py-4 text-center">{{ t('workflows.stageEmpty') }}</p>
                </template>
                <!-- B3 (code survey): exploration report -->
                <pre v-else-if="selectedNode(r)!.node_id === 'B3'" class="text-xs whitespace-pre-wrap bg-base-200 rounded p-3">{{ stageData?.exploration || t('workflows.stageEmpty') }}</pre>
                <!-- B4: spec shards (latest per shard), two columns on wide screens; each card carries
                     its doc-status chip (docs-unification 2026-11-20: final / reviewing) -->
                <template v-else-if="selectedNode(r)!.node_id === 'B4'">
                  <div class="grid gap-3 lg:grid-cols-12 lg:cols-2">
                    <div v-for="g in stageData?.specGroups || []" :key="g.srId" class="card bg-base-200/40 border border-base-200 shadow-none">
                      <div class="card-body p-4 gap-2">
                        <div class="flex items-center gap-2">
                          <span class="font-medium text-xs">{{ g.repoName }} · {{ g.title }}</span>
                          <KeyBadge size="xs">v{{ g.versions[0]?.version }}</KeyBadge>
                          <span v-if="g.versions[0]" class="badge badge-xs" :class="g.versions[0].status === 'final' ? 'badge-success' : 'badge-warning'">
                            {{ g.versions[0].status === 'final' ? t('docs.statusFinal') : t('docs.statusReviewing') }}
                          </span>
                        </div>
                        <pre class="text-xs whitespace-pre-wrap">{{ g.versions[0]?.content }}</pre>
                      </div>
                    </div>
                  </div>
                  <p v-if="!(stageData?.specGroups || []).length" class="text-xs text-base-content/40 py-4 text-center">{{ t('workflows.stageEmpty') }}</p>
                </template>
                <!-- B5: plan shards; each card carries its doc-status chip (final / reviewing) -->
                <template v-else-if="selectedNode(r)!.node_id === 'B5'">
                  <div class="grid gap-3 lg:grid-cols-12 lg:cols-2">
                    <div v-for="p in stageData?.plans || []" :key="p.system_requirement_id" class="card bg-base-200/40 border border-base-200 shadow-none">
                      <div class="card-body p-4 gap-2">
                        <div class="flex items-center gap-2">
                          <span class="font-medium text-xs">{{ p.repo_name }} · {{ p.title }}</span>
                          <KeyBadge size="xs">v{{ p.version }}</KeyBadge>
                          <span class="badge badge-xs" :class="p.status === 'final' ? 'badge-success' : 'badge-warning'">
                            {{ p.status === 'final' ? t('docs.statusFinal') : t('docs.statusReviewing') }}
                          </span>
                        </div>
                        <pre class="text-xs whitespace-pre-wrap">{{ p.content }}</pre>
                      </div>
                    </div>
                  </div>
                  <p v-if="!(stageData?.plans || []).length" class="text-xs text-base-content/40 py-4 text-center">{{ t('workflows.stageEmpty') }}</p>
                </template>
                <!-- B6: test cases with results -->
                <template v-else-if="selectedNode(r)!.node_id === 'B6'">
                  <div class="overflow-x-auto rounded border border-base-200">
                    <table class="table table-sm">
                      <thead><tr><th>{{ t('workflows.caseColTitle') }}</th><th>{{ t('workflows.caseColPrelude') }}</th><th>{{ t('workflows.caseColResult') }}</th></tr></thead>
                      <tbody>
                        <tr v-for="c in stageData?.cases || []" :key="c.id">
                          <td class="text-xs align-top">{{ c.title }}</td>
                          <td class="text-xs align-top max-w-md whitespace-pre-wrap">{{ c.preconditions }} / {{ c.steps }} / {{ c.expected }}</td>
                          <td class="align-top">
                            <span class="badge badge-xs" :class="c.result === 'pass' ? 'badge-success' : c.result === 'fail' ? 'badge-error' : 'badge-ghost'">{{ testResultName(c.result) }}</span>
                          </td>
                        </tr>
                      </tbody>
                    </table>
                  </div>
                  <p v-if="!(stageData?.cases || []).length" class="text-xs text-base-content/40 py-4 text-center">{{ t('workflows.stageEmpty') }}</p>
                </template>
                <!-- B7: acceptance report -->
                <template v-else-if="selectedNode(r)!.node_id === 'B7'">
                  <p v-if="selectedNode(r)!.acceptance_env">{{ t('workflows.environment') }}: {{ selectedNode(r)!.acceptance_env }}</p>
                  <pre class="text-xs whitespace-pre-wrap bg-base-200 rounded p-3">{{ stageData?.acceptance || t('workflows.stageEmpty') }}</pre>
                </template>
                <!-- B8: releases -->
                <template v-else-if="selectedNode(r)!.node_id === 'B8'">
                  <ReleasesTab v-model:archiving="archivingRelease" :releases="stageData?.releases"
                    :can-confirm="canConfirm" :confirm-denied-text="confirmDeniedText" @reload="selectStage(r, 'B8', true)" />
                </template>
              </template>
            </div>
          </div>
        </div>
      </div>
    </template>

    <!-- Empty states: unfiltered guide vs filtered no-hit -->
    <div v-else class="card bg-base-100 shadow-sm">
      <div class="card-body p-6 text-sm text-base-content/50 text-center">
        <template v-if="filter === 'all'">
          {{ t('workflows.emptyGuide') }}
          <router-link class="btn btn-xs btn-ghost text-primary" to="/features">{{ t('workflows.goFeatures') }}</router-link>
        </template>
        <template v-else>{{ t('workflows.emptyFiltered') }}</template>
      </div>
    </div>


    <!-- Assign dialog: owning-group members only; assignment marks ownership and
         never blocks other members from confirming -->
    <AppModal :open="!!assignTarget" :title="t('workflows.assignTitle')" @close="closeAssign">
      <p v-if="assignTarget" class="text-xs text-base-content/50 mb-3">
        {{ t('workflows.assignHint', { group: groupName(assignTarget.current!.gate_role) }) }}
      </p>
      <fieldset class="fieldset">
        <legend class="fieldset-legend">{{ t('workflows.assignPick') }}</legend>
        <div v-if="assignLoading" class="text-xs text-base-content/40 py-2">{{ t('common.loading') }}</div>
        <template v-else-if="assignCandidates.length">
          <select
            v-model="assignUserId"
            class="select select-bordered w-full"
            data-testid="wf-assign-select"
          >
            <option v-for="u in assignCandidates" :key="u.id" :value="u.id">{{ u.name }}（{{ u.email }}）</option>
          </select>
          <!-- Chosen-member preview: avatar + name + email (native select options cannot carry markup) -->
          <div v-if="assignPreview" class="flex items-center gap-2 mt-2">
            <UserAvatar :name="assignPreview.name" size="sm" :title="`${assignPreview.name} · ${assignPreview.email}`" />
            <span class="text-sm truncate">{{ assignPreview.name }}</span>
            <span class="text-xs text-base-content/50 truncate">{{ assignPreview.email }}</span>
          </div>
        </template>
        <p v-else class="text-xs text-warning">{{ t('workflows.assignNone') }}</p>
      </fieldset>
      <div class="modal-action">
        <button class="btn" @click="closeAssign">{{ t('common.cancel') }}</button>
        <button
          class="btn btn-primary"
          :disabled="!assignUserId || assignBusy"
          data-testid="wf-assign-confirm"
          @click="confirmAssign"
        >
          <span v-if="assignBusy" class="loading loading-spinner loading-sm"></span>{{ t('workflows.assignConfirm') }}
        </button>
      </div>
    </AppModal>

    <!-- Start dialog: pick a feature, launch its run (the only launch entry since
         the feature page lost its start button) -->
    <AppModal :open="startOpen" :title="t('workflows.startRun')" @close="startOpen = false">
      <fieldset class="fieldset">
        <legend class="fieldset-legend">{{ t('workflows.startPick') }}</legend>
        <div v-if="startLoading" class="text-xs text-base-content/40 py-2">{{ t('common.loading') }}</div>
        <select
          v-else-if="startFeatures.length"
          v-model="startFid"
          class="select select-bordered w-full"
          data-testid="wf-start-select"
        >
          <option v-for="f in startFeatures" :key="f.id" :value="f.id">{{ f.key }} {{ f.title }}</option>
        </select>
        <p v-else class="text-xs text-warning">{{ t('workflows.startNone') }}</p>
      </fieldset>
      <div class="modal-action">
        <button class="btn" @click="startOpen = false">{{ t('common.cancel') }}</button>
        <button
          class="btn btn-primary"
          :disabled="!startFid || startBusy"
          data-testid="wf-start-confirm"
          @click="confirmStart"
        >
          <span v-if="startBusy" class="loading loading-spinner loading-sm"></span>{{ t('workflows.startConfirm') }}
        </button>
      </div>
    </AppModal>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { api, errMsg } from '../api/http'
import { listAllRuns, assignNode } from '../api/workflows'
import { getRunNodes, createFeatureRun, pauseRun, resumeRun, approveNode, rejectNode, rerunNode, branchNode } from '../api/features'
import { useAsyncPage } from '../ui/useAsyncPage'
import { usePolling } from '../ui/usePolling'
import { runStatusName, runStatusBadgeClass, nodeStatusName, nodeStatusBadgeClass, groupName, rbacDeniedText, testResultName } from '../ui/labels'
import { fmtDate } from '../ui/format'
import { toast, promptDialog, confirmDialog } from '../ui/feedback'
import { useAuth } from '../stores/auth'
import PageSkeleton from '../ui/PageSkeleton.vue'
import ErrorState from '../ui/ErrorState.vue'
import DeniedButton from '../ui/DeniedButton.vue'
import AppModal from '../ui/AppModal.vue'
import RunChain from './workflows/RunChain.vue'
import ReleasesTab from './features/tabs/ReleasesTab.vue'
import UserAvatar from '../ui/UserAvatar.vue'
import StatusBadge from '../ui/StatusBadge.vue'
import KeyBadge from '../ui/KeyBadge.vue'

const { t } = useI18n()
const auth = useAuth()
const archivingRelease = ref<number | null>(null)

// ---------- list: four states + filter ----------
const filter = ref<'all' | 'waiting'>('all')

// Page-load read is _silent (listAllRuns): failures render via ErrorState, never toast
const { data, loading, error, reload } = useAsyncPage(async () => {
  const { data } = await listAllRuns()
  return (data || []) as any[]
})

// Rows: waiting gates surface first (the actionable queue), the rest keep the
// server's updated_at DESC order (stable sort preserves it within each bucket)
const rows = computed(() => {
  const list = (data.value || []).filter((r) => filter.value === 'all' || r.status === 'waiting_gate')
  return [...list].sort((a, b) => {
    const aw = a.status === 'waiting_gate' ? 0 : 1
    const bw = b.status === 'waiting_gate' ? 0 : 1
    return aw - bw
  })
})

// 10s silent polling (P0-2): visibility-aware, backoff handled by the base;
// reload keeps existing data mounted (useAsyncPage never re-skeletons with data)
const polling = usePolling(() => reload(), { interval: 10000 })
const degraded = polling.degraded
polling.start()

// ---------- row badges ----------
// My-group gate: the waiting gate's owning group is among my groups
const isMyGroupGate = (r: any) =>
  r.status === 'waiting_gate' && !!r.current?.gate_role && auth.groups.includes(r.current.gate_role)
// Assigned to me: the marker is keyed by user id (2026-11-19 ruling); name is display-only
const isAssignedToMe = (r: any) => !!r.current?.assignee_id && r.current.assignee_id === auth.user?.id

const canConfirm = computed(() => auth.can('gate:confirm'))
// Mirror of the feature page's write gate (feature:write + prd:write)
const canWrite = computed(() => auth.can('feature:write') && auth.can('prd:write'))
const confirmDeniedText = rbacDeniedText(['gate:confirm'])
const deniedText = rbacDeniedText(['feature:write', 'prd:write'])

const pretty = (s: string) => { try { return JSON.stringify(JSON.parse(s), null, 2) } catch { return s } }

// Stage display title: the i18n steps dictionary is the single title source (same as
// the stage bar) — runs created before the 2026-11-18 stage rename persist the old
// node titles (localized), and the panel must never disagree with the bar.
function stageTitle(n: any): string {
  return t(`workflows.steps.${n?.node_id}`)
}

// ---------- stage panel (click a stage dot → its content below the bar) ----------
const selectedStage = ref<Record<number, string>>({})   // runId → node_id
const stageCache = ref<Record<string, any>>({})         // `${runId}:${nodeId}` → fetched payload
const stageLoading = ref(false)
const editReq = ref<any>(null)

// B1 document reader: one detail fetch per doc (parsed_markdown is detail-only),
// cached; the open flag rides the row so each doc expands independently.
const prdOpen = ref<Record<number, boolean>>({})
const prdParsed = ref<Record<number, string>>({})

async function togglePrd(d: any, fid: number) {
  prdOpen.value[d.id] = !prdOpen.value[d.id]
  if (prdOpen.value[d.id] && prdParsed.value[d.id] === undefined) {
    try {
      const { data } = await api.get(`/features/${fid}/prd/${d.id}`, { _silent: true })
      prdParsed.value[d.id] = data?.parsed_markdown || ''
    } catch { /* silent: the row shows the empty-parsed copy */ prdParsed.value[d.id] = '' }
  }
}

// Compact status cell for the B1 docs table (same states as PrdDocsCard on the
// feature page; read-oriented here — the workflow panel never manages uploads).
function prdStatusOf(d: any): { cls: string; text: string } {
  if (d.status === 'parsing') return { cls: 'badge-warning', text: t('fd.prdStatusParsing') }
  if (d.status === 'failed') return { cls: 'badge-error', text: t('fd.prdStatusFailed') }
  if (d.images > 0 && d.images_done < d.images) return { cls: 'badge-info', text: t('fd.prdTranscribing', { done: d.images_done, total: d.images }) }
  return { cls: 'badge-success', text: t('fd.prdStatusReady') }
}

// The run's current node row (drives the action row under the bar)
function currentNode(r: any): any {
  const id = r.current?.node_id
  if (!id) return null
  return nodesOf(r).find((n: any) => n.node_id === id) || null
}

function selectedNode(r: any): any {
  const id = selectedStage.value[r.id]
  if (!id) return null
  return nodesOf(r).find((n: any) => n.node_id === id) || null
}

// Editable exactly when the run currently sits at the SELECTED stage (waiting
// there, or bounced back to it); a finished/passed stage is a read-only view.
const stageEditable = computed(() => {
  const sel = selectedNodeOfActive()
  if (!sel) return false
  return ['waiting_gate', 'rejected', 'failed'].includes(sel.node.status)
    && ['running', 'waiting_gate', 'paused'].includes(sel.run.status)
})

// stageEditable reads the run that owns the current selection (single panel at a time)
function selectedNodeOfActive(): { run: any; node: any } | null {
  for (const [rid, nodeId] of Object.entries(selectedStage.value)) {
    const r = (rows.value || []).find((x: any) => x.id === Number(rid))
    if (!r) continue
    const node = nodesOf(r).find((n: any) => n.node_id === nodeId)
    if (node) return { run: r, node }
  }
  return null
}

async function selectStage(r: any, nodeId: string, refresh = false) {
  selectedStage.value[r.id] = nodeId
  editReq.value = null
  const key = `${r.id}:${nodeId}`
  if (!refresh && stageCache.value[key] !== undefined) return // cached from a previous selection
  stageLoading.value = true
  const fid = r.feature_id
  try {
    if (nodeId === 'B1') {
      // B1 (requirements analysis): the uploaded documents in full + the AI-distilled
      // requirement entries — no microservice attribution here (that is B2's output).
      const [{ data: reqs }, { data: prdPage }] = await Promise.all([
        api.get(`/features/${fid}/requirements`, { _silent: true }),
        api.get(`/features/${fid}/prd`, { _silent: true }),
      ])
      stageCache.value[key] = { requirements: reqs || [], docs: prdPage?.items || [] }
    } else if (nodeId === 'B2') {
      // B2 (system resolution): each entry mapped to owning microservices with reasons.
      const [{ data: reqs }, { data: repoPage }] = await Promise.all([
        api.get(`/features/${fid}/requirements`, { _silent: true }),
        api.get('/repos', { _silent: true, params: { page: 1, size: 100 } }),
      ])
      // requirement_repos rows carry repo_id only (repo_name is not persisted) —
      // resolve display names through the repo list.
      const names = new Map<number, string>()
      for (const x of repoPage?.items || repoPage || []) names.set(Number(x.id), x.name)
      stageCache.value[key] = {
        requirements: (reqs || []).map((q: any) => ({
          ...q,
          repos: (q.repos || []).map((rr: any) => ({ ...rr, repo_name: names.get(Number(rr.repo_id)) || `#${rr.repo_id}` })),
        })),
      }
    } else if (nodeId === 'B3') {
      const { data } = await api.get(`/features/${fid}/artifacts`, { _silent: true })
      stageCache.value[key] = { exploration: data?.exploration || '' }
    } else if (nodeId === 'B4') {
      const { data } = await api.get(`/features/${fid}/specs`, { _silent: true })
      // group by shard, newest first (backend order), keep every version
      const groups: any[] = []
      const idx = new Map<number, number>()
      for (const v of data || []) {
        const srId = Number(v.system_requirement_id) || 0
        if (!idx.has(srId)) {
          idx.set(srId, groups.length)
          groups.push({ srId, repoId: v.repo_id, repoName: v.repo_name || '', title: v.title || '', versions: [] })
        }
        groups[idx.get(srId)!].versions.push(v)
      }
      stageCache.value[key] = { specGroups: groups }
    } else if (nodeId === 'B5') {
      const { data } = await api.get(`/features/${fid}/plans`, { _silent: true })
      // newest version per shard (backend returns version DESC within a shard)
      const seen = new Set<number>()
      const plans = (data || []).filter((p: any) => {
        const k = Number(p.system_requirement_id) || 0
        if (seen.has(k)) return false
        seen.add(k)
        return true
      })
      stageCache.value[key] = { plans }
    } else if (nodeId === 'B6') {
      const { data } = await api.get(`/features/${fid}/artifacts`, { _silent: true })
      stageCache.value[key] = { cases: data?.test_cases || [] }
    } else if (nodeId === 'B7') {
      const { data } = await api.get(`/features/${fid}/artifacts`, { _silent: true })
      stageCache.value[key] = { acceptance: data?.acceptance || '' }
    } else if (nodeId === 'B8') {
      const { data } = await api.get(`/features/${fid}/artifacts`, { _silent: true })
      stageCache.value[key] = { releases: data?.releases || [] }
    }
  } catch { /* silent: the panel shows the per-stage empty copy */ } finally {
    stageLoading.value = false
  }
}

// The stage payload for the render (the actively selected run's selected stage)
const stageData = computed<any | null>(() => {
  const sel = selectedNodeOfActive()
  if (!sel) return null
  return stageCache.value[`${sel.run.id}:${sel.node.node_id}`] ?? null
})

// B1 editing (editable stage only): update / delete a requirement entry; both refetch
// the stage payload so the panel reflects the store.
async function saveReq() {
  if (!editReq.value) return
  const sel = selectedNodeOfActive()
  if (!sel) return
  try {
    await api.put(`/requirements/${editReq.value.id}`, {
      title: editReq.value.title, description: editReq.value.description, ambiguity: editReq.value.ambiguity,
    })
    toast(t('workflows.reqSavedToast'), 'success')
    editReq.value = null
    await selectStage(sel.run, sel.node.node_id, true)
  } catch { /* interceptor toasts */ }
}

async function removeReq(req: any) {
  const ok = await confirmDialog(t('workflows.reqDeleteConfirm', { title: req.title }), t('workflows.reqDelete'), { tone: 'danger' })
  if (!ok) return
  const sel = selectedNodeOfActive()
  if (!sel) return
  try {
    await api.delete(`/requirements/${req.id}`)
    toast(t('workflows.reqDeletedToast'), 'success')
    await selectStage(sel.run, sel.node.node_id, true)
  } catch { /* interceptor toasts */ }
}

// ---------- expandable detail ----------
const expanded = ref<Record<number, boolean>>({})
const nodeMaps = ref<Record<number, Map<string, any>>>({})

// Stage cards iterate the run's nodes in backend (step) order
function nodesOf(r: any): any[] {
  return nodeMaps.value[r.id] ? [...nodeMaps.value[r.id]!.values()] : []
}

async function openChain(r: any, stage?: string) {
  expanded.value[r.id] = true
  // Fetch-on-open (silent): the expanded detail reads this snapshot; the next
  // open re-fetches, and a failed fetch leaves the pending chain
  try {
    const { data: ns } = await getRunNodes(r.id)
    nodeMaps.value[r.id] = new Map((ns || []).map((n: any) => [n.node_id, n]))
  } catch { /* silent */ }
  // Default the panel to where the run currently stands (fallback: the first stage)
  await selectStage(r, stage || r.current?.node_id || 'B1')
}

async function toggleChain(r: any) {
  if (expanded.value[r.id]) {
    expanded.value[r.id] = false
    return
  }
  await openChain(r)
}

// Shareable gate deep link (?run=<key|id>&node=<B#>): the Dashboard "handle"
// CTA and copied URLs land on the exact gate instead of an unscoped list.
const route = useRoute()
function applyDeepLink() {
  const key = String(route.query.run || '')
  if (!key) return
  const r = rows.value.find((x: any) => String(x.key) === key || String(x.id) === key)
  if (!r || expanded.value[r.id]) return
  void openChain(r, String(route.query.node || ''))
}
watch(() => [route.query.run, route.query.node, rows.value.length], applyDeepLink, { immediate: true })

// ---------- gate decisions: approve / reject (back to the previous stage) / retry ----------
// dropStageCache: a gate decision re-executes downstream nodes — the run's cached stage
// payloads are stale (e.g. a B2 panel kept showing no repo mappings after the run passed B2).
function dropStageCache(r: any) {
  for (const key of Object.keys(stageCache.value)) {
    if (key.startsWith(`${r.id}:`)) delete stageCache.value[key]
  }
}

async function submitAcceptance(r: { id: number }) {
  const environment = await promptDialog(t('workflows.environment'), t('workflows.submitAcceptance'), '', true)
  if (environment === null) return
  try {
    const { data } = await api.post(`/runs/${r.id}/acceptance`, { environment })
    const node = nodeMaps.value[r.id]?.get('B7')
    if (node) node.acceptance_env = data.environment
    reload()
  } catch { /* interceptor toasts the coded failure */ }
}

async function approve(r: any, n: any) {
  try {
    // Gate "approve" skips confirmation: the button itself is the explicit approval action
    await approveNode(r.id, n.node_id, t('workflows.approveComment'))
    dropStageCache(r)
    reload()
  } catch { /* interceptor toasts the coded failure */ }
}

// Reject returns to the PREVIOUS stage (no target picker); the first stage has no
// previous, so rejecting there re-runs it in place (empty reject_target).
function prevNodeId(r: any, n: any): string {
  const nodes = nodesOf(r).slice().sort((a: any, b: any) => a.step - b.step)
  const before = nodes.filter((x: any) => x.step < n.step)
  return before.length ? before[before.length - 1].node_id : ''
}

async function reject(r: any, n: any) {
  const value = await promptDialog(t('workflows.rejectLabel'), t('workflows.rejectPromptTitle', { title: stageTitle(n) }), '', true)
  if (value === null) return
  try {
    await rejectNode(r.id, n.node_id, { comment: value, reject_target: prevNodeId(r, n) })
    dropStageCache(r)
    reload()
  } catch { /* interceptor toasts */ }
}

async function fork(r: any) {
  if (!r.current?.node_id) return
  try {
    await branchNode(r.id, r.current.node_id)
    toast(t('workflows.forkCreatedToast'), 'success')
    await reload()
  } catch { /* interceptor toasts */ }
}

async function retry(r: any, n: any) {
  try {
    await rerunNode(r.id, n.node_id)
    dropStageCache(r)
    reload()
  } catch { /* interceptor toasts */ }
}

// ---------- pause / resume ----------
async function pause(r: any) {
  try {
    await pauseRun(r.id)
    toast(t('workflows.pausedToast', { key: r.key }), 'success')
    reload()
  } catch { /* state mismatch: reload corrects local state */ reload() }
}
async function resume(r: any) {
  try {
    await resumeRun(r.id)
    toast(t('workflows.resumedToast', { key: r.key }), 'success')
    reload()
  } catch { reload() }
}

// ---------- start dialog ----------
const startOpen = ref(false)
const startLoading = ref(false)
const startFeatures = ref<any[]>([])
const startFid = ref<number>(0)
const startBusy = ref(false)

async function openStart() {
  startOpen.value = true
  startFid.value = 0
  startLoading.value = true
  try {
    const { data } = await api.get('/features', { _silent: true, params: { page: 1, size: 100 } })
    startFeatures.value = (data?.items || data || []) as any[]
  } catch {
    startFeatures.value = []
  } finally {
    startLoading.value = false
  }
}

async function confirmStart() {
  if (!startFid.value) return
  startBusy.value = true
  try {
    await createFeatureRun(startFid.value)
    toast(t('workflows.startedToast'), 'success')
    startOpen.value = false
    reload()
  } catch (e) { toast(errMsg(e), 'error') } finally {
    startBusy.value = false
  }
}

// ---------- assign flow ----------
const assignTarget = ref<any>(null)
const assignCandidates = ref<any[]>([])
const assignUserId = ref<number>(0)
const assignLoading = ref(false)
const assignBusy = ref(false)

async function openAssign(r: any) {
  assignTarget.value = r
  assignUserId.value = 0
  assignLoading.value = true
  try {
    const { data } = await api.get('/users', { _silent: true })
    // Owning-group members only (user.groups is the backend's pipe-joined string):
    // the backend re-validates gateRoleAllowed anyway — the filter is UX, not the gate
    const role = r.current?.gate_role
    assignCandidates.value = (data || []).filter((u: any) => (u.groups || '').split('|').includes(role))
  } catch {
    assignCandidates.value = [] // the modal shows the empty-group notice
  } finally {
    assignLoading.value = false
  }
}

function closeAssign() {
  assignTarget.value = null
}

// Chosen-member preview next to the assign select (avatar + identity, native options stay plain text)
const assignPreview = computed(() =>
  assignCandidates.value.find((u: any) => u.id === assignUserId.value) || null,
)

async function confirmAssign() {
  const r = assignTarget.value
  if (!r || !assignUserId.value) return
  assignBusy.value = true
  try {
    const name = assignCandidates.value.find((u: any) => u.id === assignUserId.value)?.name || ''
    await assignNode(r.id, r.current!.node_id, assignUserId.value)
    toast(t('workflows.assignedToast', { name }), 'success')
    closeAssign()
    reload() // errors surface through the four-state contract, not toasts
  } catch {
    // interceptor toasts the coded failure (GATE_ROLE_REQUIRED / GATE_NOT_WAITING / …)
  } finally {
    assignBusy.value = false
  }
}
</script>
