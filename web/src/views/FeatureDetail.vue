<template>
  <div>
    <!-- Four-state contract: skeleton / error (retry + go back) / not found (go back) / content -->
    <PageSkeleton v-if="loading" variant="detail" />
    <ErrorState v-else-if="error" :error="error" :title="t('fd.loadFailed')">
      <button class="btn btn-sm btn-outline" @click="load">{{ t('sysreq.retry') }}</button>
      <button class="btn btn-sm" @click="router.push('/features')">{{ t('fd.backToList') }}</button>
    </ErrorState>
    <NotFoundState
      v-else-if="notFound"
      :title="t('fd.notFoundTitle')"
      :desc="t('fd.notFoundDesc')"
      :back-to="{ text: t('fd.backToList'), to: '/features' }"
    />

    <template v-else>
      <div class="breadcrumbs breadcrumbs-text-sm mb-3">
        <ul>
          <li><router-link to="/features">{{ t('menu.features') }}</router-link></li>
          <li class="opacity-60" aria-current="page">#{{ feature.id }} {{ feature.title }}</li>
        </ul>
      </div>
      <div class="card bg-base-100 shadow-sm">
        <div class="card-body p-5">
          <div class="flex items-center gap-2 flex-wrap">
            <h3 class="text-lg font-bold">#{{ feature.id }} {{ feature.title }}</h3>
            <span class="badge" :class="featureStateBadgeClass(feature.state)">{{ featureStateName(feature.state) }}</span>
            <!-- Link-chain chips (§4.5/§9.6-4): project / sprint can jump via jump.ts -->
            <button
              class="badge badge-ghost badge-sm hover:badge-primary"
              :title="t('fd.viewProject')"
              @click="jumpEntity(router, 'project', feature.project_id, feature.project_name)"
            >{{ feature.project_name }}</button>
            <button
              v-if="feature.sprint_name"
              class="badge badge-ghost badge-sm hover:badge-primary"
              :title="t('fd.viewSprint')"
              @click="jumpEntity(router, 'sprint', feature.iteration_id, feature.sprint_name)"
            >{{ feature.sprint_name }}</button>
            <span v-else class="badge badge-ghost badge-sm text-base-content/40">{{ t('fd.noSprint') }}</span>
            <!-- Sprint re-attach (§4.5 gap closed): PUT /features/:id updates iteration_id -->
            <select
              v-model="sprintPick"
              class="select select-bordered select-xs w-36"
              :disabled="!canWrite"
              :title="canWrite ? t('fd.reattachSprint') : deniedText"
              :aria-label="t('fd.reattachSprint')"
              @change="changeSprint"
            >
              <option :value="0">{{ t('fd.sprintNone') }}</option>
              <option v-for="sp in sprints" :key="sp.id" :value="sp.id">{{ sp.name }}</option>
            </select>
            <button class="btn btn-xs btn-ghost ml-auto" @click="showImpact('feature', feature.id)">{{ t('fd.impact') }}</button>
          </div>
          <pre class="whitespace-pre-wrap text-sm bg-base-200 rounded p-3 mt-2 max-h-64 overflow-auto">{{ feature.description }}</pre>

          <!-- Microservice declaration area (§9.2): PRD-level feature_repos declarations ∪ entry-level requirement_repos inference -->
          <div class="flex items-start gap-2 mt-3 flex-wrap">
            <span class="text-xs text-base-content/50 mt-1.5 shrink-0" :title="t('fd.microTitle')">{{ t('fd.microservice') }}</span>
            <div class="flex flex-wrap gap-1.5 items-center">
              <span v-for="m in microRepos" :key="m.repo_id" class="flex items-center gap-1">
                <button
                  class="badge badge-outline badge-sm hover:badge-primary"
                  :title="t('fd.viewRepo', { name: m.repo_name })"
                  @click="jumpEntity(router, 'repo', m.repo_id, m.repo_name)"
                >{{ m.repo_name }}</button>
                <span v-if="m.declared && m.derived" class="text-[10px] text-base-content/40">{{ repoSourceName('declared') }}+{{ repoSourceName('derived') }}</span>
                <span v-else class="text-[10px] text-base-content/40">{{ repoSourceName(m.declared ? 'declared' : 'derived') }}</span>
              </span>
              <span v-if="!microRepos.length" class="text-xs text-base-content/40 py-1">{{ t('fd.microEmpty') }}</span>
              <button
                class="btn btn-xs btn-ghost"
                :class="{ 'btn-disabled': !canWrite }"
                :title="canWrite ? t('fd.declareBtnTitle') : deniedText"
                @click="openDeclare"
              >{{ t('fd.declare') }}</button>
            </div>
          </div>
          <div class="flex items-center gap-2 mt-3 flex-wrap">
            <button
              class="btn btn-primary btn-sm"
              :class="{ 'btn-disabled': !canWrite }"
              :title="!canWrite ? deniedText : undefined"
              :disabled="runs.some((r: any) => r.status === 'running' || r.status === 'waiting_gate')"
              @click="startRun"
            >{{ t('fd.startWorkflow') }}</button>
            <button class="btn btn-primary btn-sm" :disabled="!artifacts.spec_frozen" :title="!artifacts.spec_frozen ? t('fd.specNotFrozen') : undefined" @click="router.push('/pipelines/new?feature=' + fid)">{{ t('fd.dispatch') }}</button>
            <button class="btn btn-sm" :class="{ 'btn-disabled': !canWrite }" :title="canWrite ? undefined : deniedText" @click="prdDlg = true">{{ t('fd.uploadPrd') }}</button>
            <!-- Status advancement (two-step): pick the target in the select first, button copy follows, then click and confirm via danger -->
            <select v-model="advanceTo" class="select select-bordered select-sm w-44">
              <option value="">{{ t('fd.advancePlaceholder') }}</option>
              <option v-for="s in nextStates" :key="s" :value="s">{{ featureStateName(s) }}</option>
            </select>
            <button class="btn btn-sm" :class="{ 'btn-disabled': !canWrite }" :title="canWrite ? undefined : deniedText" :disabled="!advanceTo || advancing" @click="advance">
              <span v-if="advancing" class="loading loading-spinner loading-sm"></span>
              {{ advanceTo ? t('fd.advanceTo', { state: featureStateName(advanceTo) }) : t('fd.advance') }}
            </button>
          </div>
        </div>
      </div>

      <div ref="workflowCard" class="grid xl:grid-cols-5 gap-4 mt-4">
        <!-- Workflow -->
        <div class="xl:col-span-3 card bg-base-100 shadow-sm">
          <div class="card-body p-5">
            <div class="flex items-center justify-between mb-2 flex-wrap gap-2">
              <h4 class="font-semibold flex items-center gap-2">
                {{ t('fd.workflowTitle') }}
                <!-- E4: spec pin of the current run (the full pin sits in the run menu item's title) -->
                <span v-if="activeSpecPin" class="badge badge-ghost badge-xs font-mono" :title="activePinsTitle">spec@v{{ activeSpecPin }}</span>
              </h4>
              <div class="flex items-center gap-2 ml-auto flex-wrap">
                <label class="label cursor-pointer gap-1">
                  <span class="label-text text-xs">{{ autoRefresh ? t('fd.autoRefreshOn') : t('fd.autoRefreshOff') }}</span>
                  <input v-model="autoRefresh" type="checkbox" class="toggle toggle-xs" />
                </label>
                <!-- D: pause/resume action group (reversible actions skip confirmation) -->
                <button
                  v-if="activeRunRow && ['running', 'waiting_gate'].includes(activeRunRow.status)"
                  class="btn btn-warning btn-sm"
                  :disabled="acting || !canWrite"
                  :title="!canWrite ? deniedText : undefined"
                  @click="pauseRun"
                >
                  <span v-if="acting" class="loading loading-spinner loading-sm"></span>{{ t('fd.pause') }}
                </button>
                <button
                  v-if="activeRunRow && activeRunRow.status === 'paused'"
                  class="btn btn-primary btn-sm"
                  :disabled="acting || !canWrite"
                  :title="!canWrite ? deniedText : undefined"
                  @click="resumeRun"
                >
                  <span v-if="acting" class="loading loading-spinner loading-sm"></span>{{ t('fd.resume') }}
                </button>
              </div>
            </div>
            <!-- Polling degraded banner: appears after ≥3 consecutive failures, disappears on recovery -->
            <div v-if="degraded" class="alert alert-warning text-sm mb-2 transition-all duration-200 ease-out">
              {{ t('fd.degraded') }}
            </div>
            <div v-if="!runs.length" class="text-sm text-base-content/40 py-6 text-center">{{ t('fd.noRuns') }}</div>
            <div v-else class="flex gap-4">
              <ul class="menu w-40 shrink-0">
                <li v-for="r in runs" :key="r.id">
                  <a :class="{ active: activeRun === r.id }" :title="tplPinsTitle(r)" tabindex="0" @click="activeRun = r.id" @keydown.enter.prevent="activeRun = r.id">
                    <span class="flex-1">Run #{{ r.id }}</span>
                    <span v-if="r.status === 'paused'" class="badge badge-warning badge-xs">{{ runStatusName(r.status) }}</span>
                  </a>
                </li>
              </ul>
              <div class="flex-1 max-h-[560px] overflow-y-auto pr-2">
                <!-- D: the second of three paused presentations — warning bar atop the node panel -->
                <div v-if="activeRunRow?.status === 'paused'" role="status" class="alert alert-warning text-xs mb-2 py-2">
                  {{ t('fd.pausedBanner', { id: activeRunRow.id }) }}
                </div>
                <ul class="steps steps-vertical w-full">
                  <li v-for="n in nodes[activeRun] || []" :key="n.node_id" class="step" :class="stepClass(n)" data-content="">
                    <div class="w-full text-left">
                      <div class="flex items-center gap-2 flex-wrap">
                        <span class="font-medium">{{ n.node_id }} {{ n.title }}</span>
                        <span class="badge badge-ghost badge-xs">{{ groupName(n.gate_role) }}</span>
                        <span class="badge badge-xs" :class="nodeStatusBadgeClass(n.status)">{{ nodeStatusName(n.status) }}</span>
                      </div>
                      <div v-if="n.gate_comment" class="text-xs text-warning mt-1">{{ t('fd.gateComment', { comment: n.gate_comment }) }}</div>
                      <div v-if="n.error" class="text-xs text-error mt-1">{{ n.error }}</div>
                      <div v-if="n.status === 'waiting_gate'" class="flex gap-2 mt-2 flex-wrap items-center">
                        <button class="btn btn-success btn-xs" :class="{ 'btn-disabled': !canConfirm }" :title="canConfirm ? undefined : confirmDeniedText" @click="decide(activeRun!, n.node_id, true)">{{ t('fd.approve') }}</button>
                        <select v-model="rejectTargets[n.node_id]" class="select select-bordered select-xs w-32">
                          <option value="">{{ t('fd.rejectNone') }}</option>
                          <!-- v-for alias `nd`: the i18n `t` must not be shadowed inside this option list -->
                          <option v-for="nd in nodesBefore(n)" :key="nd.node_id" :value="nd.node_id">{{ t('fd.rejectTo', { node: nd.node_id }) }}</option>
                        </select>
                        <!-- §9.4 c: B4 rejection can target a shard rerun (reject_target extended encoding B4:SR{id}) -->
                        <select
                          v-if="rejectTargets[n.node_id] === 'B4' && sysreqs.length"
                          v-model.number="rejectSRs[n.node_id]"
                          class="select select-bordered select-xs w-48"
                          :title="t('fd.rejectShardTitle')"
                          :aria-label="t('fd.rejectShardAria')"
                        >
                          <option :value="0">{{ t('label.shard.rejectNone') }}</option>
                          <option v-for="sr in sysreqs" :key="sr.id" :value="sr.id">B4:SR{{ sr.id }} · {{ sr.repo_name }} {{ sr.title }}</option>
                        </select>
                        <button class="btn btn-error btn-xs" :class="{ 'btn-disabled': !canConfirm }" :title="canConfirm ? undefined : confirmDeniedText" @click="decide(activeRun!, n.node_id, false)">{{ t('fd.reject') }}</button>
                        <button class="btn btn-xs" @click="branch(activeRun!, n.node_id)">{{ t('fd.branch') }}</button>
                      </div>
                      <div v-if="n.status === 'failed' || n.status === 'rejected'" class="mt-2">
                        <button class="btn btn-xs" :class="{ 'btn-disabled': !canWrite }" :title="canWrite ? undefined : deniedText" @click="rerun(activeRun!, n.node_id)">{{ t('fd.rerun') }}</button>
                      </div>
                      <pre v-if="n.output_json && n.output_json !== '{}'" class="text-xs bg-base-200 rounded p-2 mt-1 max-h-28 overflow-auto">{{ pretty(n.output_json) }}</pre>
                    </div>
                  </li>
                </ul>
              </div>
            </div>
          </div>
        </div>

        <!-- Requirements + artifacts -->
        <div class="xl:col-span-2 space-y-4">
          <div class="card bg-base-100 shadow-sm">
            <div class="card-body p-5">
              <h4 class="font-semibold mb-2">{{ t('fd.reqTitle') }}</h4>
              <table class="table table-zebra table-sm">
                <thead><tr><th>{{ t('fd.colTitle') }}</th><th>{{ t('fd.colAmbiguity') }}</th><th>{{ t('fd.colAttach') }}</th><th class="w-20">{{ t('fd.colCases') }}</th><th class="w-24"></th></tr></thead>
                <tbody>
                  <tr v-for="r in requirements" :key="r.id">
                    <td class="text-xs">{{ r.title }}</td>
                    <td class="text-warning text-xs max-w-20 truncate" :title="r.ambiguity">{{ r.ambiguity }}</td>
                    <td>
                      <span v-for="rr in r.repos || []" :key="rr.repo_id" class="badge badge-xs badge-outline mr-1">{{ rr.repo_name }}</span>
                    </td>
                    <td>{{ r.case_count }}</td>
                    <td class="whitespace-nowrap text-right">
                      <button class="btn btn-xs btn-ghost" :class="{ 'btn-disabled': !canWrite }" :title="canWrite ? t('fd.attachHint') : deniedText" @click="editRepos(r)">{{ t('fd.attach') }}</button>
                      <button class="btn btn-xs btn-ghost" :class="{ 'btn-disabled': !canWrite }" :title="canWrite ? undefined : deniedText" @click="editReq(r)">{{ t('fd.edit') }}</button>
                      <button class="btn btn-xs btn-ghost text-error" :class="{ 'btn-disabled': !canWrite }" :title="canWrite ? undefined : deniedText" @click="delReq(r)">{{ t('fd.del') }}</button>
                    </td>
                  </tr>
                </tbody>
              </table>
            </div>
          </div>

          <div class="card bg-base-100 shadow-sm">
            <div class="card-body p-5">
              <div class="flex items-center gap-2 mb-2 flex-wrap">
                <!-- B1: tabs role=tablist + arrow-key switching; UIUX-J mobile: overflow scrolls inside this box -->
                <div class="overflow-x-auto">
                  <div ref="tablistEl" role="tablist" class="tabs tabs-bordered" @keydown="onTablistKeydown">
                    <button
                      v-for="tb in tabs"
                      :key="tb.key"
                      role="tab"
                      class="tab"
                      :aria-selected="tab === tb.key"
                      :class="{ 'tab-active': tab === tb.key }"
                      @click="tab = tb.key"
                    >{{ tabLabel(tb) }}</button>
                  </div>
                </div>
                <div class="ml-auto flex items-center gap-1 flex-wrap">
                  <template v-if="tab === 'spec'">
                    <!-- §9.4/§9.8: the backend returns specs flat; the frontend groups them by system-requirement shard -->
                    <select
                      v-if="specGroups.length > 1"
                      v-model.number="specGroupSR"
                      class="select select-bordered select-xs w-52"
                      :title="t('fd.specGroupTitle')"
                      :aria-label="t('fd.specGroupAria')"
                      @change="onSpecGroupChange"
                    >
                      <option v-for="g in specGroups" :key="g.srId" :value="g.srId" :title="g.srId > 0 ? `SR${g.srId}` : undefined">{{ specGroupLabel(g) }}</option>
                    </select>
                    <select v-if="groupVersions.length > 1" v-model.number="specViewVer" class="select select-bordered select-xs w-28" @change="viewSpecVersion">
                      <option v-for="v in groupVersions" :key="v.version" :value="v.version">v{{ v.version }}{{ v.frozen ? t('fd.frozenOpt') : '' }}</option>
                    </select>
                    <!-- A2: version-compare toggle (shown only with ≥2 versions in a group) -->
                    <button v-if="groupVersions.length > 1" class="btn btn-xs" :class="compareMode ? 'btn-primary' : ''" @click="toggleCompare">{{ compareMode ? t('fd.exitCompare') : t('fd.compare') }}</button>
                    <span v-if="legacyReadonly" class="text-xs text-base-content/40" :title="t('fd.legacyReadonlyTitle')">{{ t('fd.legacyReadonly') }}</span>
                    <button v-if="!compareMode && !legacyReadonly" class="btn btn-xs" @click="editSpec">{{ editingSpec ? t('common.cancel') : t('fd.edit') }}</button>
                    <button v-if="!compareMode && !legacyReadonly && editingSpec" class="btn btn-xs btn-primary" @click="saveSpec">{{ t('fd.saveNewVersion') }}</button>
                  </template>
                  <!-- System requirements tab toolbar (§9.3): default split + create -->
                  <template v-if="tab === 'sysreq'">
                    <button
                      class="btn btn-xs"
                      :class="{ 'btn-disabled': !canWrite }"
                      :disabled="generating"
                      :title="canWrite ? t('fd.generateTitle') : deniedText"
                      @click="generateDefaults"
                    ><span v-if="generating" class="loading loading-spinner loading-xs"></span>{{ t('fd.generateDefaults') }}</button>
                    <button
                      class="btn btn-xs btn-primary"
                      :class="{ 'btn-disabled': !canWrite }"
                      :title="canWrite ? undefined : deniedText"
                      @click="openSysreq()"
                    >{{ t('fd.sysreqNew') }}</button>
                  </template>
                  <template v-if="tab === 'plan'">
                    <!-- §9.4 g: plans shard symmetrically — pick the shard to write when saving a new version (0 = legacy full) -->
                    <select
                      v-if="sysreqs.length"
                      v-model.number="planShardSR"
                      class="select select-bordered select-xs w-52"
                      :title="t('fd.planShardTitle')"
                      :aria-label="t('fd.planShardAria')"
                    >
                      <option :value="0">{{ t('label.shard.legacyGroup') }}{{ t('fd.planLegacyOpt') }}</option>
                      <option v-for="sr in sysreqs" :key="sr.id" :value="sr.id">{{ sr.repo_name }} · {{ sr.title }}</option>
                    </select>
                    <button class="btn btn-xs" @click="editPlan">{{ editingPlan ? t('common.cancel') : t('fd.edit') }}</button>
                    <button v-if="editingPlan" class="btn btn-xs btn-primary" @click="savePlan">{{ t('fd.saveNewVersion') }}</button>
                  </template>
                  <!-- C2: "new test case" on the cases tab header -->
                  <button
                    v-if="tab === 'cases'"
                    class="btn btn-xs btn-primary"
                    :class="{ 'btn-disabled': !canTestCase }"
                    :title="canTestCase ? undefined : caseDeniedText"
                    @click="openCaseCreate"
                  >{{ t('tc.create') }}</button>
                  <!-- sidebar IA §4: executions tab header — new pipeline preselects this feature (PipelinesNew ?feature=) -->
                  <button
                    v-if="tab === 'exec'"
                    class="btn btn-xs btn-primary"
                    :title="t('fd.execNewTitle', { id: fid })"
                    @click="router.push(`/pipelines/new?feature=${fid}`)"
                  >{{ t('sysreq.execNew') }}</button>
                </div>
              </div>

              <!-- Spec tab (batch3 task E step 9): compare mode / edit draft / version view
                   + the spec-frozen badge live in tabs/SpecTab.vue (inject-based; it consumes
                   the ctx's specGroupSR/specViewVer/specView — deep-link consumption stays in
                   useFeatureDetail); the toolbar entries above forward through the tab ref. -->
              <SpecTab v-if="tab === 'spec'" ref="specTabRef" />
              <!-- Plan tab (batch3 task E step 8): view/edit + the B5 shard badge list
                   live in tabs/PlanTab.vue (inject-based; planShards reads ctx.runs/nodes);
                   the toolbar entries above forward through the tab ref. -->
              <PlanTab v-else-if="tab === 'plan'" ref="planTabRef" />
              <!-- Exploration tab (batch3 task E step 4): read-only B3 artifact view —
                   inject-based component; the template block moved in verbatim. -->
              <ExplorationTab v-else-if="tab === 'exploration'" />

              <!-- Acceptance tab (C1/§9.4 f, batch3 task E step 6): the B7 report matrix +
                   inline gate approval live in tabs/AcceptanceTab.vue (inject-based); the
                   template block and the matrix computeds moved in verbatim. -->
              <AcceptanceTab v-else-if="tab === 'acceptance'" />

              <!-- System requirements tab (§9.3, batch3 task E step 7): repo-grouped system-requirement
                   rows + the spec-version chips + the SysreqModal child live in tabs/SysreqTab.vue
                   (inject-based); the toolbar entries above forward through the tab ref. -->
              <SysreqTab v-if="tab === 'sysreq'" ref="sysreqTabRef" />

                <!-- Cases tab (C2, batch3 task E step 4): rows + inline result select +
                     the TestCaseDialog child live in tabs/CasesTab.vue (inject-based);
                     saved → ctx.load(). The toolbar create entry stays here and
                     forwards through the tab ref (mounted exactly when the button shows). -->
                <CasesTab v-if="tab === 'cases'" ref="casesTabRef" />
              <!-- Releases tab (batch3 task E step 5): props-style tab (appendix §4) —
                   rows + the ReleaseModal child + the danger-confirmed archive action
                   live in tabs/ReleasesTab.vue; archiving is a two-way prop (spinner id),
                   reload refetches the page payload. -->
              <ReleasesTab v-if="tab === 'releases'" v-model:archiving="archiving" :releases="artifacts.releases" :can-write="canWrite" :denied-text="deniedText" @reload="load" />

              <!-- Delivery archive (knowledge-archive spec §5): self-contained T7 tab (own fetch/state);
                   card open(record) → the T8 detail modal below -->
              <ArchiveTab v-else-if="tab === 'records'" :feature-id="fid" @open="openArchiveRecord" />

              <!-- Executions tab (sidebar IA §4): self-contained step-3 component (own fetch +
                   5s polling; the polling lifecycle rides this v-if mount/unmount, :key=fid
                   remount covers the feature-switch reset). The create entry emits upward —
                   the shell keeps routing to /pipelines/new?feature=<fid>. -->
              <ExecTab v-if="tab === 'exec'" :key="String(fid)" :feature-id="fid" @open-create="router.push(`/pipelines/new?feature=${fid}`)" />
            </div>
          </div>
        </div>
      </div>
    </template>

    <!-- Upload PRD (AppModal; A5 elapsed counter, cancelling doesn't abort the request) -->
    <AppModal :open="prdDlg" :title="t('fd.uploadPrd')" @close="prdDlg = false">
      <div class="space-y-3">
        <input ref="prdFile" type="file" accept=".pdf,.txt,.md" class="file-input file-input-bordered w-full" />
        <div class="divider text-xs">{{ t('fd.or') }}</div>
        <input v-model="prdUrl" class="input input-bordered w-full" :placeholder="t('fd.prdUrlPh')" />
        <!-- A5: elapsed counter (>10s appends a second-line hint); the sync endpoint can't be aborted, so the copy promises no cancel -->
        <p v-if="prdTask.running.value" class="text-xs text-base-content/60">{{ prdTask.hint.value || t('fd.prdParsing') }}</p>
        <p v-if="prdTask.slow.value" class="text-xs text-base-content/40">{{ t('fd.prdSlowHint') }}</p>
      </div>
      <div class="modal-action">
        <button class="btn" :disabled="prdTask.running.value" @click="prdDlg = false">{{ t('common.cancel') }}</button>
        <button class="btn btn-primary" :disabled="prdTask.running.value" @click="prdTask.run()">
          <span v-if="prdTask.running.value" class="loading loading-spinner loading-sm"></span>{{ t('fd.prdSubmit') }}
        </button>
      </div>
    </AppModal>

    <!-- Requirement editing (AppModal) -->
    <AppModal :open="reqDlg" :title="t('fd.reqEditTitle')" @close="reqDlg = false">
      <div class="space-y-3">
        <fieldset class="fieldset"><legend class="fieldset-legend">{{ t('fd.title') }}</legend><input v-model="reqForm.title" class="input input-bordered w-full" /></fieldset>
        <fieldset class="fieldset"><legend class="fieldset-legend">{{ t('fd.desc') }}</legend><textarea v-model="reqForm.description" class="textarea textarea-bordered w-full" rows="4"></textarea></fieldset>
        <fieldset class="fieldset"><legend class="fieldset-legend">{{ t('fd.fieldAmbiguity') }}</legend><input v-model="reqForm.ambiguity" class="input input-bordered w-full" /></fieldset>
      </div>
      <div class="modal-action">
        <button class="btn" @click="reqDlg = false">{{ t('common.cancel') }}</button>
        <button class="btn btn-primary" @click="saveReq">{{ t('fd.save') }}</button>
      </div>
    </AppModal>

    <!-- B2 attach adjustment (AppModal) -->
    <AppModal :open="repoDlg" :title="t('fd.repoDlgTitle')" @close="repoDlg = false">
      <p class="text-xs text-base-content/50 mb-3">{{ t('fd.repoDlgHint') }}</p>
      <div class="space-y-2 max-h-64 overflow-y-auto">
        <label v-for="r in allRepos" :key="r.id" class="flex items-center gap-2">
          <input v-model="repoPick" type="checkbox" class="checkbox checkbox-sm" :value="r.id" />
          <span class="text-sm">{{ r.name }}</span>
          <span class="text-xs text-base-content/50 truncate">{{ r.description }}</span>
        </label>
      </div>
      <fieldset class="fieldset mt-3"><legend class="fieldset-legend">{{ t('fd.fieldReason') }}</legend><input v-model="repoReason" class="input input-bordered w-full" :placeholder="t('fd.optionalPh')" /></fieldset>
      <div class="modal-action">
        <button class="btn" @click="repoDlg = false">{{ t('common.cancel') }}</button>
        <button class="btn btn-primary" @click="saveRepos">{{ t('fd.save') }}</button>
      </div>
    </AppModal>

    <!-- Impact surface (AppModal; jumps all go through jumpEntity) -->
    <AppModal :open="impactDlg" :title="t('fd.impactDlgTitle', { title: impactTitle })" max-w="max-w-2xl" @close="impactDlg = false">
      <div class="max-h-[60vh] overflow-y-auto">
        <table class="table table-zebra table-sm">
          <thead><tr><th>{{ t('fd.colMaterial') }}</th><th>{{ t('fd.colName') }}</th><th>{{ t('fd.colDepth') }}</th><th>{{ t('fd.colDir') }}</th></tr></thead>
          <tbody>
            <tr
              v-for="(it, i) in impacts"
              :key="i"
              class="hover cursor-pointer"
              tabindex="0"
              :aria-label="t('fd.jumpToAria', { type: it.type, name: it.name })"
              @click="jumpEntity(router, it.type, it.id, it.name)"
              @keydown.enter="jumpEntity(router, it.type, it.id, it.name)"
            >
              <td><span class="badge badge-xs badge-outline">{{ it.type }}</span></td>
              <td class="text-xs">{{ it.name }}</td>
              <td>{{ it.depth }}</td>
              <td class="text-xs">{{ it.via === 'out' ? t('fd.downstream') : t('fd.upstream') }}</td>
            </tr>
          </tbody>
        </table>
        <p v-if="!impacts.length" class="text-sm text-base-content/40 text-center py-6">{{ t('fd.noImpact') }}</p>
      </div>
      <div class="modal-action"><button class="btn" @click="impactDlg = false">{{ t('fd.close') }}</button></div>
    </AppModal>

    <!-- Microservice declarations (§9.2): feature_repos full replacement (ADR 0003 style, PUT /features/:id/repos) -->
    <AppModal :open="declareDlg" :title="t('fd.declareDlgTitle')" @close="declareDlg = false">
      <p class="text-xs text-base-content/50 mb-3">
        {{ t('fd.declareHint') }}
      </p>
      <div class="space-y-2 max-h-64 overflow-y-auto">
        <label v-for="r in allRepos" :key="r.id" class="flex items-center gap-2">
          <input v-model="declarePick" type="checkbox" class="checkbox checkbox-sm" :value="r.id" />
          <span class="text-sm">{{ r.name }}</span>
          <span v-if="derivedRepoIds.has(r.id)" class="text-xs text-base-content/40">{{ t('fd.derivedTag') }}</span>
        </label>
        <p v-if="!allRepos.length" class="text-xs text-base-content/40">{{ t('fd.noReposToDeclare') }}</p>
      </div>
      <div class="modal-action">
        <button class="btn" @click="declareDlg = false">{{ t('common.cancel') }}</button>
        <button class="btn btn-primary" :disabled="declaring" @click="saveDeclare">
          <span v-if="declaring" class="loading loading-spinner loading-sm"></span>{{ t('fd.save') }}
        </button>
      </div>
    </AppModal>

    <!-- Delivery-archive record detail (knowledge-archive T8): lazy content, featureId-keyed cache -->
    <ArchiveRecordModal :open="archiveDlg" :feature-id="fid" :record="archiveRecord" @close="archiveDlg = false" />
  </div>
</template>

<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { errMsg } from '../api/http'
// Feature-domain endpoints live in api/features (batch3 task E step 1); aliases avoid
// clashing with same-named local action functions (they migrate out with later steps).
import {
  updateFeature, advanceFeature, uploadPrd, replaceFeatureRepos,
  listFeatureRuns, createFeatureRun, getRunNodes, pauseRun as pauseRunApi, resumeRun as resumeRunApi,
  approveNode, rejectNode, rerunNode, branchNode, updateRequirement, deleteRequirement,
  replaceRequirementRepos,
  graphImpact, listReposForLink,
} from '../api/features'
import { toast, promptDialog, confirmDialog } from '../ui/feedback'
import { usePolling } from '../ui/usePolling'
import { useLongTask } from '../ui/useLongTask'
import PageSkeleton from '../ui/PageSkeleton.vue'
import ErrorState from '../ui/ErrorState.vue'
import NotFoundState from '../ui/NotFoundState.vue'
import AppModal from '../ui/AppModal.vue'
import ArchiveTab from './features/ArchiveTab.vue'
import ArchiveRecordModal from './features/ArchiveRecordModal.vue'
import ExecTab from './features/tabs/ExecTab.vue'
import ExplorationTab from './features/tabs/ExplorationTab.vue'
import CasesTab from './features/tabs/CasesTab.vue'
import ReleasesTab from './features/tabs/ReleasesTab.vue'
import AcceptanceTab from './features/tabs/AcceptanceTab.vue'
import SysreqTab from './features/tabs/SysreqTab.vue'
import PlanTab from './features/tabs/PlanTab.vue'
import SpecTab from './features/tabs/SpecTab.vue'
import { useFeatureDetail } from './features/useFeatureDetail'
import type { FeatureRecord } from './features/types'
import { jumpEntity } from '../ui/jump'
import { specGroupLabel } from '../ui/specGroups'
import {
  featureStateName, featureStateBadgeClass, runStatusName, nodeStatusName, nodeStatusBadgeClass,
  repoSourceName,
  groupName,
} from '../ui/labels'

const route = useRoute()
const router = useRouter()
const { t } = useI18n()
// Shell engine (batch3 task E step 2): page load + applyPage, shared refs, permissions,
// tab registry, spec group view and deep-link consumption live in useFeatureDetail; the
// hooks keep the still-local workflow baselines reacting to applyPage and forward the
// spec compare-default reset into SpecTab.
const {
  fid, feature, runs, nodes, requirements, artifacts, sysreqs, allRepos, sprints,
  canWrite, canConfirm, canTestCase, deniedText, confirmDeniedText, caseDeniedText,
  loading, error, notFound, load,
  tab, tabs, specGroupSR, specViewVer,
  pageData, activeRun, workflowCard, sprintPick, featureRepoIds,
  specGroups, groupVersions, legacyReadonly,
  derivedRepos, repoNameOf,
} = useFeatureDetail({
  onApplied: () => { resetBaselines(); syncPolling() },
  // the compare-default reset lives in SpecTab (step 9); forwarded through the tab
  // ref — a no-op while the spec tab is unmounted (the diff state dies with it)
  onSpecViewSynced: () => specTabRef.value?.onSpecViewSynced(),
})
const advanceTo = ref('')
const advancing = ref(false)
const rejectTargets = ref<Record<string, string>>({})
// §9.4 c: B4 rejection shard (0 = whole node; reject_target assembled as B4:SR{id})
const rejectSRs = ref<Record<string, number>>({})
// Tab label: legacy tabs keep their zh baseline; the S6 tab carries an i18n key (zh+en dictionaries).
function tabLabel(tb: { key: string; name: string; i18nKey?: string }): string {
  return tb.i18nKey ? t(tb.i18nKey) : tb.name
}
const allStates = ['draft', 'specified', 'planned', 'in_test', 'accepted', 'released', 'archived']

// Spec / plan tab state (batch3 task E steps 8-9): the editing drafts + dirty
// guards, the compare state and the save actions live in tabs/SpecTab.vue /
// tabs/PlanTab.vue (inject-based); the tab-toolbar entries stay here and forward
// through the tab refs (CasesTab openCreate precedent — each tab is mounted
// exactly when its toolbar shows), with editingSpec/editingPlan proxied out for
// button state and planShardSR proxying the shard select's v-model.
const specTabRef = ref<InstanceType<typeof SpecTab>>()
const compareMode = computed(() => specTabRef.value?.compareMode ?? false)
const editingSpec = computed(() => specTabRef.value?.editingSpec ?? false)
function onSpecGroupChange() { specTabRef.value?.onSpecGroupChange() }
function viewSpecVersion() { specTabRef.value?.viewSpecVersion() }
function toggleCompare() { specTabRef.value?.toggleCompare() }
function editSpec() { specTabRef.value?.editSpec() }
function saveSpec() { specTabRef.value?.saveSpec() }
const planTabRef = ref<InstanceType<typeof PlanTab>>()
const planShardSR = computed({
  get: () => planTabRef.value?.planShardSR ?? 0,
  set: (v: number) => { if (planTabRef.value) planTabRef.value.planShardSR = v },
})
const editingPlan = computed(() => planTabRef.value?.editingPlan ?? false)
function editPlan() { planTabRef.value?.editPlan() }
function savePlan() { planTabRef.value?.savePlan() }
// Route-level dirty guard (UIUX-G closeout): aggregates the in-tab guards —
// leaving the page asks before dropping an unsaved draft. An unmounted tab owns
// no draft (nothing to guard), so the mounted check passes cleanly; the negated
// optional-chain form would invert that (await undefined is falsy) and block
// every leave — pinned by the feature-detail e2e.
onBeforeRouteLeave(async () => {
  if (specTabRef.value && !(await specTabRef.value.confirmDiscard())) return false
  if (planTabRef.value && !(await planTabRef.value.confirmDiscard())) return false
})

const prdDlg = ref(false)
const prdFile = ref<HTMLInputElement>()
const prdUrl = ref('')
const reqDlg = ref(false)
const reqForm = ref<any>({})
const repoDlg = ref(false)
const repoPick = ref<number[]>([])
const repoReason = ref('')
const currentReq = ref<any>(null)
const impactDlg = ref(false)
const impacts = ref<any[]>([])
const impactTitle = ref('')
// Releases tab (step 5): the archive spinner id — a two-way prop of tabs/ReleasesTab
const archiving = ref<number | null>(null)

// C2: test-case dialog + result select live in tabs/CasesTab.vue (step 4); the
// toolbar create entry forwards through the tab ref (mounted exactly when the button shows).
const casesTabRef = ref<InstanceType<typeof CasesTab>>()

// knowledge-archive T8: delivery-archive record modal (lazy full content + per-record cache;
// Esc/backdrop/close all flip archiveDlg via the modal's close emit)
const archiveDlg = ref(false)
const archiveRecord = ref<FeatureRecord | null>(null)
function openArchiveRecord(r: FeatureRecord) {
  archiveRecord.value = r
  archiveDlg.value = true
}

// Executions tab state (sidebar IA §4) lives in tabs/ExecTab.vue (step 3): self-fetch +
// 5s polling keyed on mount; the shell only routes its openCreate entry.

// ---------- Link chain (§4.5/§9.2/§9.3) ----------
const declareDlg = ref(false)
const declarePick = ref<number[]>([])
const declaring = ref(false)
// System-requirements tab (batch3 task E step 7): rows, the SysreqModal child and the create/edit/
// delete/generate-defaults actions live in tabs/SysreqTab.vue (inject-based). The toolbar entries
// stay here and forward through the tab ref (CasesTab openCreate precedent — mounted exactly when
// the buttons show), with `generating` proxied out for the toolbar spinner.
const sysreqTabRef = ref<InstanceType<typeof SysreqTab>>()
function openSysreq() { sysreqTabRef.value?.openCreate() }
function generateDefaults() { sysreqTabRef.value?.generateDefaults() }
const generating = computed(() => sysreqTabRef.value?.generating ?? false)

// D: pause/resume re-entrancy guard
const acting = ref(false)
const tablistEl = ref<HTMLElement>()

const stepClass = (n: any) => {
  if (n.status === 'done') return 'step-success'
  if (n.status === 'rejected' || n.status === 'failed') return 'step-error'
  // D: the third of three paused presentations — step-warning on the stepper's current node
  if (n.status === 'waiting_gate' && activeRunRow.value?.status === 'paused') return 'step-warning'
  if (n.status === 'waiting_gate') return 'step-warning'
  return ''
}
const nextStates = computed(() => {
  if (!feature.value) return []
  return allStates.slice(allStates.indexOf(feature.value.state) + 1)
})
const pretty = (s: string) => { try { return JSON.stringify(JSON.parse(s), null, 2) } catch { return s } }

// ---------- B1: tabs arrow-key switching ----------
function onTablistKeydown(e: KeyboardEvent) {
  if (e.key !== 'ArrowRight' && e.key !== 'ArrowLeft') return
  e.preventDefault()
  const btns = Array.from(tablistEl.value?.querySelectorAll<HTMLButtonElement>('button[role="tab"]:not([disabled])') || [])
  if (!btns.length) return
  const idx = btns.indexOf(document.activeElement as HTMLButtonElement)
  const next = e.key === 'ArrowRight' ? (idx + 1 + btns.length) % btns.length : (idx - 1 + btns.length) % btns.length
  btns[next]?.focus()
  btns[next]?.click()
}

// Spec compare/edit actions live in tabs/SpecTab.vue (step 9); the toolbar forwards through specTabRef.

// ---------- C2: test-case create/edit ----------
function openCaseCreate() {
  casesTabRef.value?.openCreate()
}

// ---------- Workflow polling (P0-2) ----------
// diff baseline: nodePrevStatus keyed by `${runId}:${node_id}` (same-named nodes across runs don't cross-talk)
const nodePrevStatus = ref<Record<string, string>>({})
const runPrevStatus = ref<Record<string, string>>({})
const autoRefresh = ref(true)

function resetBaselines() {
  const nb: Record<string, string> = {}
  const rb: Record<string, string> = {}
  for (const r of runs.value) {
    rb[r.id] = r.status
    for (const n of nodes.value[r.id] || []) nb[`${r.id}:${n.node_id}`] = n.status
  }
  nodePrevStatus.value = nb
  runPrevStatus.value = rb
}

// The polling function only does "fetch + diff"; all state-change → UI reactions converge into onNodeChanged /
function syncPolling() {
  if (!autoRefresh.value) return
  const hasActive = runs.value.some((r) => ['running', 'waiting_gate'].includes(r.status))
  if (hasActive && !polling.active.value) polling.start()
  else if (!hasActive && polling.active.value) polling.stop()
}

// The polling function only does "fetch + diff"; all state-change → UI reactions converge into onNodeChanged /
// onRunChanged callbacks (once SSE is ready, subscribe's onEvent dispatches to the same set).
async function pollOnce() {
  const id = route.params.id as string
  const { data: rs } = await listFeatureRuns(id)
  const newRuns: any[] = rs || []
  for (const r of newRuns) {
    const prev = runPrevStatus.value[r.id]
    if (prev === undefined) runPrevStatus.value[r.id] = r.status // new run (someone else forked/reran): record baseline without announcing
    else if (prev !== r.status) onRunChanged(prev, r)
  }
  runs.value = newRuns
  const ar = activeRun.value
  if (ar != null && newRuns.some((r) => r.id === ar)) {
    const { data: ns } = await getRunNodes(ar)
    const newNodes: any[] = ns || []
    for (const n of newNodes) {
      const key = `${ar}:${n.node_id}`
      const prev = nodePrevStatus.value[key]
      if (prev !== undefined && prev !== n.status) onNodeChanged({ node_id: n.node_id, status: prev }, n)
      nodePrevStatus.value[key] = n.status
    }
    nodes.value[ar] = newNodes
  }
  syncPolling()
}

// Run-level changes: terminal state → terminal toast + stop polling + one full reload (refreshing artifacts/releases)
function onRunChanged(prev: string, run: any) {
  runPrevStatus.value[run.id] = run.status
  if (['done', 'failed', 'rejected'].includes(run.status)) {
    if (run.status === 'done') toast(t('fd.runDoneToast', { id: run.id }), 'success')
    else toast(t('fd.runUndoneToast', { id: run.id }), 'error')
    load()
  }
}

// Node-level changes: toast announcement / waiting_gate title prefix + system notification
function onNodeChanged(prev: { node_id: string; status: string }, next: any) {
  const rid = activeRun.value
  if (rid != null) nodePrevStatus.value[`${rid}:${next.node_id}`] = next.status
  const progressed = ['pending', 'running', 'waiting_gate'].includes(prev.status)
  if (next.status === 'done' && progressed) {
    toast(t('fd.nodeDoneToast', { rid, node: next.node_id }), 'success')
  } else if (next.status === 'failed') {
    toast(t('fd.nodeFailedToast', { rid, node: next.node_id }), 'error')
  } else if (next.status === 'rejected') {
    toast(t('fd.nodeRejectedToast', { rid, node: next.node_id }), 'error')
  } else if (next.status === 'waiting_gate') {
    toast(t('fd.nodeGateToast', { rid, node: next.node_id, title: next.title || '' }).trim(), 'warning')
    notifyGate(rid!, next)
  }
}

const polling = usePolling(pollOnce)
const degraded = polling.degraded

watch(autoRefresh, (v) => {
  if (v) syncPolling()
  else polling.stop() // explicit user opt-out is the bottom line for a sense of control
})

// User switches to a historical run: polling follows, first silently fetching that run's nodes and resetting its baseline to avoid stale false diffs
watch(activeRun, async (rid) => {
  if (rid == null || !pageData.value) return
  try {
    const { data: ns } = await getRunNodes(rid)
    nodes.value[rid] = ns || []
    for (const n of ns || []) nodePrevStatus.value[`${rid}:${n.node_id}`] = n.status
  } catch { /* silent: the next polling cycle covers it */ }
})

// Cross-page visibility of gate readiness: document.title prefix (minimal solution)
const waitingGate = computed(() => runs.value.some((r) => r.status === 'waiting_gate'))
const baseTitle = document.title
watch(waitingGate, () => {
  document.title = waitingGate.value ? t('fd.titleWaitingGate', { title: baseTitle }) : baseTitle
})
onUnmounted(() => {
  document.title = baseTitle
})

// System notification (native Notification): sent only when document.hidden and permission granted;
// the permission prompt is asked once at the first waiting_gate (denied means never asked again)
let notifAsked = false
function notifyGate(rid: number, node: any) {
  if (!('Notification' in window)) return
  if (Notification.permission === 'default' && !notifAsked) {
    notifAsked = true
    Notification.requestPermission()
    return
  }
  if (Notification.permission !== 'granted' || !document.hidden) return
  const n = new Notification(t('fd.notifTitle', { rid }), {
    body: t('fd.notifBody', { node: node.node_id, title: node.title || '' }),
  })
  n.onclick = () => {
    window.focus()
    n.close()
  }
}

// Refresh right after actions: one tick if polling is active (not waiting for the next cycle), otherwise a full page reload
function refreshAfterOp() {
  if (polling.active.value) polling.tick()
  else load()
}

const activeRunRow = computed(() => runs.value.find((r) => r.id === activeRun.value) || null)

// ---------- D: pause / resume ----------
async function pauseRun() {
  const run = activeRunRow.value
  if (!run || acting.value || !canWrite.value) return
  acting.value = true
  try {
    await pauseRunApi(run.id)
    toast(t('fd.pausedToast', { id: run.id }), 'success')
    refreshAfterOp()
  } catch {
    // 400 (state mismatch, e.g. already paused elsewhere) → interceptor toasts errMsg; refresh here corrects local state
    refreshAfterOp()
  } finally {
    acting.value = false
  }
}
async function resumeRun() {
  const run = activeRunRow.value
  if (!run || acting.value || !canWrite.value) return
  acting.value = true
  try {
    await resumeRunApi(run.id)
    toast(t('fd.resumedToast', { id: run.id }), 'success')
    polling.start() // after resume the run is active again: restore polling immediately
    refreshAfterOp()
  } catch {
    refreshAfterOp()
  } finally {
    acting.value = false
  }
}

// ---------- E4: run template pin display ----------
function pinsOf(run: any): Record<string, { name: string; version: number }> {
  try {
    const v = JSON.parse(run?.template_versions || '{}')
    return v && typeof v === 'object' ? v : {}
  } catch {
    return {} // parse failure, omit silently
  }
}
function tplPinsTitle(run: any): string {
  const pins = pinsOf(run)
  const parts = Object.entries(pins).map(([k, x]) => `${k}@v${x?.version}`)
  return parts.length ? t('fd.tplPinsTitle', { pins: parts.join(' · ') }) : ''
}
const activePins = computed(() => pinsOf(activeRunRow.value))
const activeSpecPin = computed(() => activePins.value.spec?.version ?? null)
const activePinsTitle = computed(() => tplPinsTitle(activeRunRow.value) || undefined)

async function startRun() {
  if (!canWrite.value) return
  try {
    await createFeatureRun(fid.value)
    toast(t('fd.startedToast'), 'success')
    polling.start() // enter polling after launch, not a one-off bare load
    polling.tick()
  } catch (e) { toast(errMsg(e), 'error') }
}

async function decide(runId: number, node: string, approve: boolean) {
  if (!approve && !canConfirm.value) return
  if (approve && !canConfirm.value) return
  try {
    if (approve) {
      // Gate "approve" skips confirmation: the button itself is the explicit approval action (explicitly decided in spec §5.2)
      await approveNode(runId, node, t('fd.gateApproveComment'))
    } else {
      const value = await promptDialog(t('fd.rejectLabel'), t('fd.rejectNodeTitle', { node }), '', true)
      if (value === null) return
      // §9.4 c: B4 rejection can target a shard (B4:SR{id} extended encoding); other targets keep plain node encoding
      const target = rejectTargets.value[node] || ''
      const srPick = rejectSRs.value[node] || 0
      const reject_target = target === 'B4' && srPick > 0 ? `B4:SR${srPick}` : target
      await rejectNode(runId, node, { comment: value, reject_target })
    }
    refreshAfterOp()
  } catch (e) { toast(errMsg(e), 'error') }
}

// Rejectable target steps: nodes whose step order precedes the current node.
function nodesBefore(node: any) {
  return (nodes.value[activeRun.value!] || []).filter((x: any) => x.step < node.step && x.node_id !== node.node_id)
}

async function rerun(runId: number, node: string) {
  if (!canWrite.value) return
  try { await rerunNode(runId, node); refreshAfterOp() }
  catch (e) { toast(errMsg(e), 'error') }
}

async function branch(runId: number, node: string) {
  if (!canWrite.value) return
  try {
    const { data } = await branchNode(runId, node)
    toast(t('fd.branchedToast', { id: data.run_id }), 'success')
    refreshAfterOp()
  } catch (e) { toast(errMsg(e), 'error') }
}

// Status advancement (two-step): select the target → button copy follows → danger confirmation (spelling out the irreversible consequences)
async function advance() {
  if (!canWrite.value) return
  const to = advanceTo.value
  if (!to) return
  const cur = feature.value?.state
  const ok = await confirmDialog(
    t('fd.advanceConfirmBody', { from: featureStateName(cur), to: featureStateName(to) }),
    t('fd.advanceConfirmTitle'),
    { tone: 'danger', confirmText: t('fd.advanceConfirmBtn') },
  )
  if (!ok) return
  advancing.value = true
  try {
    await advanceFeature(fid.value, to)
    advanceTo.value = ''
    toast(t('fd.advancedToast', { state: featureStateName(to) }), 'success')
    load()
  } catch (e) { toast(errMsg(e), 'error') }
  finally { advancing.value = false }
}

// ---------- PRD upload (A5: useLongTask adds the elapsed counter) ----------
const prdTask = useLongTask(async () => {
  const form = new FormData()
  const file = prdFile.value?.files?.[0]
  if (file) form.append('file', file)
  else if (prdUrl.value) form.append('url', prdUrl.value)
  else { toast(t('fd.prdMissingToast'), 'warning'); return }
  const { data } = await uploadPrd(fid.value, form)
  toast(t('fd.prdParsedToast', { n: data.chars }), 'success')
  prdDlg.value = false
  prdUrl.value = ''
  load()
}, { label: t('fd.prdTaskLabel') })

// ---------- Requirement entries ----------
function editReq(r: any) {
  if (!canWrite.value) return
  reqForm.value = { id: r.id, title: r.title, description: r.description, ambiguity: r.ambiguity }
  reqDlg.value = true
}
async function saveReq() {
  try {
    await updateRequirement(reqForm.value.id, reqForm.value)
    reqDlg.value = false
    load()
  } catch (e) { toast(errMsg(e), 'error') }
}
async function delReq(r: any) {
  if (!canWrite.value) return
  if (!(await confirmDialog(t('fd.delReqConfirm', { title: r.title }), undefined, { tone: 'danger' }))) return
  try {
    await deleteRequirement(r.id)
    load()
  } catch (e) { toast(errMsg(e), 'error') }
}
async function editRepos(r: any) {
  if (!canWrite.value) return
  try {
    currentReq.value = r
    if (!allRepos.value.length) {
      const { data } = await listReposForLink()
      allRepos.value = data
    }
    repoPick.value = (r.repos || []).map((x: any) => x.repo_id)
    repoReason.value = (r.repos || [])[0]?.reason || ''
    repoDlg.value = true
  } catch (e) { toast(errMsg(e), 'error') }
}
async function saveRepos() {
  const repos = repoPick.value.map((id) => {
    const r = allRepos.value.find((x) => x.id === id)
    return { repo_id: id, repo_name: r?.name || '', reason: repoReason.value || t('fd.manualReason') }
  })
  try {
    await replaceRequirementRepos(currentReq.value.id, repos)
    repoDlg.value = false
    toast(t('fd.attachSavedToast'), 'success')
    load()
  } catch (e) { toast(errMsg(e), 'error') }
}

// ---------- Link chain: project/sprint chips + iteration re-attach (§4.5) ----------
// Re-attach dropdown options (ensureSprints) live in useFeatureDetail; sprints arrives via ctx.

// Iteration re-attach: PUT /features/:id is a full update (project_id/title/description/iteration_id),
// so the complete feature body must be sent to keep other fields from being zeroed. Reuses the confirm pattern (reversible action + consequence note).
async function changeSprint() {
  if (!canWrite.value) return
  const to = sprintPick.value
  const name = to ? sprints.value.find((s) => s.id === to)?.name || `#${to}` : t('fd.sprintNone')
  const ok = await confirmDialog(t('fd.changeSprintConfirm', { title: feature.value?.title, name }), t('fd.reattachSprint'))
  if (!ok) {
    sprintPick.value = feature.value?.iteration_id || 0
    return
  }
  try {
    await updateFeature(fid.value, { ...feature.value, iteration_id: to })
    toast(t('fd.sprintUpdatedToast'), 'success')
    load()
  } catch (e) {
    toast(errMsg(e), 'error')
    sprintPick.value = feature.value?.iteration_id || 0
  }
}

// ---------- Microservice declaration area (§9.2): declarations ∪ inference union display ----------
// derivedRepos / repoNameOf moved into the ctx with step 6 (AcceptanceTab reads them;
// they fold into FeatureHeaderCard at step 10).
const derivedRepoIds = computed(() => new Set(derivedRepos.value.keys()))

// Union: PRD-level declarations (feature_repos) first, then the remainder from entry inference; sorted by name for stable display
const microRepos = computed(() => {
  const declared = new Set(featureRepoIds.value)
  const out: { repo_id: number; repo_name: string; declared: boolean; derived: boolean }[] = []
  for (const id of declared) {
    out.push({ repo_id: id, repo_name: repoNameOf(id), declared: true, derived: derivedRepoIds.value.has(id) })
  }
  for (const id of derivedRepoIds.value) {
    if (!declared.has(id)) out.push({ repo_id: id, repo_name: repoNameOf(id), declared: false, derived: true })
  }
  return out.sort((a, b) => a.repo_name.localeCompare(b.repo_name))
})

function openDeclare() {
  if (!canWrite.value) return
  declarePick.value = [...featureRepoIds.value]
  declareDlg.value = true
}

async function saveDeclare() {
  declaring.value = true
  try {
    await replaceFeatureRepos(fid.value, declarePick.value)
    declareDlg.value = false
    toast(t('fd.declareSavedToast'), 'success')
    load()
  } catch (e) {
    toast(errMsg(e), 'error')
  } finally {
    declaring.value = false
  }
}

// Spec/plan editing + system-requirement create/edit/delete/generate-defaults live in
// tabs/SpecTab.vue / tabs/PlanTab.vue / tabs/SysreqTab.vue (steps 7-9); the toolbars
// forward through the tab refs.

// ---------- Impact surface ----------
async function showImpact(type: string, id: number) {
  try {
    const { data } = await graphImpact(type, id, 2)
    impacts.value = data
    impactTitle.value = `${type}#${id}`
    impactDlg.value = true
  } catch (e) { toast(errMsg(e), 'error') }
}

// Deep-link consumption (?run= / ?tab=spec&sr=) lives in useFeatureDetail (plan §6.3:
// permanently shell-level); the query watchers and pending state moved with it.
</script>
