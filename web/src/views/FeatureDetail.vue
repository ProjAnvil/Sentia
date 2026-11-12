<template>
  <div>
    <!-- Four-state contract: skeleton / error (retry + go back) / not found (go back) / content -->
    <PageSkeleton v-if="loading" variant="detail" />
    <ErrorState v-else-if="error" :error="error" title="功能详情加载失败">
      <button class="btn btn-sm btn-outline" @click="load">重试</button>
      <button class="btn btn-sm" @click="router.push('/features')">返回功能列表</button>
    </ErrorState>
    <NotFoundState
      v-else-if="notFound"
      title="找不到该功能"
      desc="该功能可能已被删除，或链接不正确。"
      :back-to="{ text: '返回功能列表', to: '/features' }"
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
              title="查看项目"
              @click="jumpEntity(router, 'project', feature.project_id, feature.project_name)"
            >{{ feature.project_name }}</button>
            <button
              v-if="feature.sprint_name"
              class="badge badge-ghost badge-sm hover:badge-primary"
              title="查看迭代（展开该迭代行）"
              @click="jumpEntity(router, 'sprint', feature.iteration_id, feature.sprint_name)"
            >{{ feature.sprint_name }}</button>
            <span v-else class="badge badge-ghost badge-sm text-base-content/40">未挂迭代</span>
            <!-- Sprint re-attach (§4.5 gap closed): PUT /features/:id updates iteration_id -->
            <select
              v-model="sprintPick"
              class="select select-bordered select-xs w-36"
              :disabled="!canWrite"
              :title="canWrite ? '改挂迭代' : deniedText"
              aria-label="改挂迭代"
              @change="changeSprint"
            >
              <option :value="0">（不挂迭代）</option>
              <option v-for="sp in sprints" :key="sp.id" :value="sp.id">{{ sp.name }}</option>
            </select>
            <button class="btn btn-xs btn-ghost ml-auto" @click="showImpact('feature', feature.id)">影响面</button>
          </div>
          <pre class="whitespace-pre-wrap text-sm bg-base-200 rounded p-3 mt-2 max-h-64 overflow-auto">{{ feature.description }}</pre>

          <!-- Microservice declaration area (§9.2): PRD-level feature_repos declarations ∪ entry-level requirement_repos inference -->
          <div class="flex items-start gap-2 mt-3 flex-wrap">
            <span class="text-xs text-base-content/50 mt-1.5 shrink-0" title="本 PRD 涉及的微服务（repo）">微服务</span>
            <div class="flex flex-wrap gap-1.5 items-center">
              <span v-for="m in microRepos" :key="m.repo_id" class="flex items-center gap-1">
                <button
                  class="badge badge-outline badge-sm hover:badge-primary"
                  :title="`查看微服务 ${m.repo_name}`"
                  @click="jumpEntity(router, 'repo', m.repo_id, m.repo_name)"
                >{{ m.repo_name }}</button>
                <span v-if="m.declared && m.derived" class="text-[10px] text-base-content/40">{{ repoSourceName('declared') }}+{{ repoSourceName('derived') }}</span>
                <span v-else class="text-[10px] text-base-content/40">{{ repoSourceName(m.declared ? 'declared' : 'derived') }}</span>
              </span>
              <span v-if="!microRepos.length" class="text-xs text-base-content/40 py-1">（未声明；B2 挂靠需求条目后自动并入）</span>
              <button
                class="btn btn-xs btn-ghost"
                :class="{ 'btn-disabled': !canWrite }"
                :title="canWrite ? '声明本 PRD 涉及的微服务（feature_repos，PRD 级）' : deniedText"
                @click="openDeclare"
              >声明</button>
            </div>
          </div>
          <div class="flex items-center gap-2 mt-3 flex-wrap">
            <button
              class="btn btn-primary btn-sm"
              :class="{ 'btn-disabled': !canWrite }"
              :title="!canWrite ? deniedText : undefined"
              :disabled="runs.some((r: any) => r.status === 'running' || r.status === 'waiting_gate')"
              @click="startRun"
            >启动 Workflow</button>
            <button class="btn btn-primary btn-sm" :disabled="!artifacts.spec_frozen" :title="!artifacts.spec_frozen ? 'spec 未冻结' : undefined" @click="router.push('/pipelines/new?feature=' + fid)">下发执行</button>
            <button class="btn btn-sm" :class="{ 'btn-disabled': !canWrite }" :title="canWrite ? undefined : deniedText" @click="prdDlg = true">上传 PRD</button>
            <!-- Status advancement (two-step): pick the target in the select first, button copy follows, then click and confirm via danger -->
            <select v-model="advanceTo" class="select select-bordered select-sm w-44">
              <option value="">手动推进状态…</option>
              <option v-for="s in nextStates" :key="s" :value="s">{{ featureStateName(s) }}</option>
            </select>
            <button class="btn btn-sm" :class="{ 'btn-disabled': !canWrite }" :title="!canWrite ? deniedText : undefined" :disabled="!advanceTo || advancing" @click="advance">
              <span v-if="advancing" class="loading loading-spinner loading-sm"></span>
              {{ advanceTo ? `推进到「${featureStateName(advanceTo)}」` : '推进' }}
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
                Workflow 运行
                <!-- E4: spec pin of the current run (the full pin sits in the run menu item's title) -->
                <span v-if="activeSpecPin" class="badge badge-ghost badge-xs font-mono" :title="activePinsTitle">spec@v{{ activeSpecPin }}</span>
              </h4>
              <div class="flex items-center gap-2 ml-auto flex-wrap">
                <label class="label cursor-pointer gap-1">
                  <span class="label-text text-xs">{{ autoRefresh ? '自动刷新' : '已暂停' }}</span>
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
                  <span v-if="acting" class="loading loading-spinner loading-sm"></span>暂停
                </button>
                <button
                  v-if="activeRunRow && activeRunRow.status === 'paused'"
                  class="btn btn-primary btn-sm"
                  :disabled="acting || !canWrite"
                  :title="!canWrite ? deniedText : undefined"
                  @click="resumeRun"
                >
                  <span v-if="acting" class="loading loading-spinner loading-sm"></span>恢复
                </button>
              </div>
            </div>
            <!-- Polling degraded banner: appears after ≥3 consecutive failures, disappears on recovery -->
            <div v-if="degraded" class="alert alert-warning text-sm mb-2 transition-all duration-200 ease-out">
              实时刷新暂时不可用（网络异常），正在自动重试…
            </div>
            <div v-if="!runs.length" class="text-sm text-base-content/40 py-6 text-center">尚未启动 workflow</div>
            <div v-else class="flex gap-4">
              <ul class="menu w-40 shrink-0">
                <li v-for="r in runs" :key="r.id">
                  <a :class="{ active: activeRun === r.id }" :title="tplPinsTitle(r)" @click="activeRun = r.id">
                    <span class="flex-1">Run #{{ r.id }}</span>
                    <span v-if="r.status === 'paused'" class="badge badge-warning badge-xs">{{ runStatusName(r.status) }}</span>
                  </a>
                </li>
              </ul>
              <div class="flex-1 max-h-[560px] overflow-y-auto pr-2">
                <!-- D: the second of three paused presentations — warning bar atop the node panel -->
                <div v-if="activeRunRow?.status === 'paused'" role="status" class="alert alert-warning text-xs mb-2 py-2">
                  Run #{{ activeRunRow.id }} 已手动暂停：节点进度保留，恢复后从断点继续。暂停期间不进入任何人的待审批列表。
                </div>
                <ul class="steps steps-vertical w-full">
                  <li v-for="n in nodes[activeRun] || []" :key="n.node_id" class="step" :class="stepClass(n)" data-content="">
                    <div class="w-full text-left">
                      <div class="flex items-center gap-2 flex-wrap">
                        <span class="font-medium">{{ n.node_id }} {{ n.title }}</span>
                        <span class="badge badge-ghost badge-xs">{{ groupName(n.gate_role) }}</span>
                        <span class="badge badge-xs" :class="nodeStatusBadgeClass(n.status)">{{ nodeStatusName(n.status) }}</span>
                      </div>
                      <div v-if="n.gate_comment" class="text-xs text-warning mt-1">意见：{{ n.gate_comment }}</div>
                      <div v-if="n.error" class="text-xs text-error mt-1">{{ n.error }}</div>
                      <div v-if="n.status === 'waiting_gate'" class="flex gap-2 mt-2 flex-wrap items-center">
                        <button class="btn btn-success btn-xs" :class="{ 'btn-disabled': !canConfirm }" :title="canConfirm ? undefined : confirmDeniedText" @click="decide(activeRun!, n.node_id, true)">通过</button>
                        <select v-model="rejectTargets[n.node_id]" class="select select-bordered select-xs w-32">
                          <option value="">重跑本节点</option>
                          <option v-for="t in nodesBefore(n)" :key="t.node_id" :value="t.node_id">驳回至 {{ t.node_id }}</option>
                        </select>
                        <!-- §9.4 c: B4 rejection can target a shard rerun (reject_target extended encoding B4:SR{id}) -->
                        <select
                          v-if="rejectTargets[n.node_id] === 'B4' && sysreqs.length"
                          v-model.number="rejectSRs[n.node_id]"
                          class="select select-bordered select-xs w-48"
                          title="分片驳回：只重跑所选系统需求的 spec 分片；选「整节点」则全部分片重跑"
                          aria-label="B4 驳回分片"
                        >
                          <option :value="0">{{ REJECT_SHARD_NONE }}</option>
                          <option v-for="sr in sysreqs" :key="sr.id" :value="sr.id">B4:SR{{ sr.id }} · {{ sr.repo_name }} {{ sr.title }}</option>
                        </select>
                        <button class="btn btn-error btn-xs" :class="{ 'btn-disabled': !canConfirm }" :title="canConfirm ? undefined : confirmDeniedText" @click="decide(activeRun!, n.node_id, false)">驳回</button>
                        <button class="btn btn-xs" @click="branch(activeRun!, n.node_id)">分叉</button>
                      </div>
                      <div v-if="n.status === 'failed' || n.status === 'rejected'" class="mt-2">
                        <button class="btn btn-xs" :class="{ 'btn-disabled': !canWrite }" :title="canWrite ? undefined : deniedText" @click="rerun(activeRun!, n.node_id)">重跑此步</button>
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
              <h4 class="font-semibold mb-2">需求条目（B1 产出）</h4>
              <table class="table table-zebra table-sm">
                <thead><tr><th>标题</th><th>歧义</th><th>挂靠服务</th><th class="w-20">用例</th><th class="w-24"></th></tr></thead>
                <tbody>
                  <tr v-for="r in requirements" :key="r.id">
                    <td class="text-xs">{{ r.title }}</td>
                    <td class="text-warning text-xs max-w-20 truncate" :title="r.ambiguity">{{ r.ambiguity }}</td>
                    <td>
                      <span v-for="rr in r.repos || []" :key="rr.repo_id" class="badge badge-xs badge-outline mr-1">{{ rr.repo_name }}</span>
                    </td>
                    <td>{{ r.case_count }}</td>
                    <td class="whitespace-nowrap text-right">
                      <button class="btn btn-xs btn-ghost" :class="{ 'btn-disabled': !canWrite }" :title="canWrite ? '调整挂靠（B2 确认）' : deniedText" @click="editRepos(r)">挂靠</button>
                      <button class="btn btn-xs btn-ghost" :class="{ 'btn-disabled': !canWrite }" :title="canWrite ? undefined : deniedText" @click="editReq(r)">编辑</button>
                      <button class="btn btn-xs btn-ghost text-error" :class="{ 'btn-disabled': !canWrite }" :title="canWrite ? undefined : deniedText" @click="delReq(r)">删除</button>
                    </td>
                  </tr>
                </tbody>
              </table>
            </div>
          </div>

          <div class="card bg-base-100 shadow-sm">
            <div class="card-body p-5">
              <div class="flex items-center gap-2 mb-2 flex-wrap">
                <!-- B1: tabs role=tablist + arrow-key switching -->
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
                <div class="ml-auto flex items-center gap-1 flex-wrap">
                  <template v-if="tab === 'spec'">
                    <!-- §9.4/§9.8: the backend returns specs flat; the frontend groups them by system-requirement shard -->
                    <select
                      v-if="specGroups.length > 1"
                      v-model.number="specGroupSR"
                      class="select select-bordered select-xs w-52"
                      title="系统需求分片分组；legacy = 分片前的 feature 级全量文档（只读保留）"
                      aria-label="spec 分组（系统需求分片）"
                      @change="onSpecGroupChange"
                    >
                      <option v-for="g in specGroups" :key="g.srId" :value="g.srId" :title="g.srId > 0 ? `SR${g.srId}` : undefined">{{ specGroupLabel(g) }}</option>
                    </select>
                    <select v-if="groupVersions.length > 1" v-model.number="specViewVer" class="select select-bordered select-xs w-28" @change="viewSpecVersion">
                      <option v-for="v in groupVersions" :key="v.version" :value="v.version">v{{ v.version }}{{ v.frozen ? '（冻结）' : '' }}</option>
                    </select>
                    <!-- A2: version-compare toggle (shown only with ≥2 versions in a group) -->
                    <button v-if="groupVersions.length > 1" class="btn btn-xs" :class="compareMode ? 'btn-primary' : ''" @click="toggleCompare">{{ compareMode ? '退出对比' : '对比' }}</button>
                    <span v-if="legacyReadonly" class="text-xs text-base-content/40" title="分片前 feature 级全量文档，只读保留（规格 §9.4 a）；分片 spec 请在对应系统需求分组编辑">legacy 只读</span>
                    <button v-if="!compareMode && !legacyReadonly" class="btn btn-xs" @click="editSpec">{{ editingSpec ? '取消' : '编辑' }}</button>
                    <button v-if="!compareMode && !legacyReadonly && editingSpec" class="btn btn-xs btn-primary" @click="saveSpec">保存新版本</button>
                  </template>
                  <!-- System requirements tab toolbar (§9.3): default split + create -->
                  <template v-if="tab === 'sysreq'">
                    <button
                      class="btn btn-xs"
                      :class="{ 'btn-disabled': !canWrite }"
                      :disabled="generating"
                      :title="canWrite ? '按「需求条目 × 微服务」1:1 展开补齐缺失组合（幂等）' : deniedText"
                      @click="generateDefaults"
                    ><span v-if="generating" class="loading loading-spinner loading-xs"></span>一键默认拆分</button>
                    <button
                      class="btn btn-xs btn-primary"
                      :class="{ 'btn-disabled': !canWrite }"
                      :title="canWrite ? undefined : deniedText"
                      @click="openSysreq()"
                    >新建系统需求</button>
                  </template>
                  <template v-if="tab === 'plan'">
                    <!-- §9.4 g: plans shard symmetrically — pick the shard to write when saving a new version (0 = legacy full) -->
                    <select
                      v-if="sysreqs.length"
                      v-model.number="planShardSR"
                      class="select select-bordered select-xs w-52"
                      title="保存的 plan 写入该系统需求分片（version 分片内递增）；未分片(legacy) = feature 级全量"
                      aria-label="plan 保存分片"
                    >
                      <option :value="0">{{ SPEC_LEGACY_GROUP_LABEL }}（feature 全量）</option>
                      <option v-for="sr in sysreqs" :key="sr.id" :value="sr.id">{{ sr.repo_name }} · {{ sr.title }}</option>
                    </select>
                    <button class="btn btn-xs" @click="editPlan">{{ editingPlan ? '取消' : '编辑' }}</button>
                    <button v-if="editingPlan" class="btn btn-xs btn-primary" @click="savePlan">保存新版本</button>
                  </template>
                  <!-- C2: "new test case" on the cases tab header -->
                  <button
                    v-if="tab === 'cases'"
                    class="btn btn-xs btn-primary"
                    :class="{ 'btn-disabled': !canTestCase }"
                    :title="canTestCase ? undefined : caseDeniedText"
                    @click="openCaseCreate"
                  >新建用例</button>
                  <!-- sidebar IA §4: executions tab header — new pipeline preselects this feature (PipelinesNew ?feature=) -->
                  <button
                    v-if="tab === 'exec'"
                    class="btn btn-xs btn-primary"
                    :title="`为本功能新建执行流水线（预选 Feature #${fid}）`"
                    @click="router.push(`/pipelines/new?feature=${fid}`)"
                  >{{ t('sysreq.execNew') }}</button>
                </div>
              </div>

              <!-- §9.4 g: B5 shard plan version list (reads the latest B5 node's OutputJSON.plans;
                   the backend has no standalone plan-version endpoint, this is a read-only view of shard version numbers) -->
              <div v-if="tab === 'plan' && planShards.length" class="flex flex-wrap gap-1.5 mb-2">
                <span
                  v-for="p in planShards"
                  :key="p.system_requirement_id"
                  class="badge badge-xs badge-ghost font-mono"
                  :title="planShardLabel(p)"
                >{{ planShardLabel(p) }}</span>
              </div>

              <!-- A2: spec compare mode (base→target + ⇄ swap + DiffView), in-group version compare -->
              <template v-if="tab === 'spec' && compareMode">
                <div class="flex items-center gap-2 flex-wrap text-xs">
                  <select v-model.number="diffBase" class="select select-bordered select-xs w-28" aria-label="对比基准版本">
                    <option v-for="v in groupVersions" :key="v.version" :value="v.version">v{{ v.version }}{{ v.frozen ? '（冻结）' : '' }}</option>
                  </select>
                  <span>→</span>
                  <select v-model.number="diffTarget" class="select select-bordered select-xs w-28" aria-label="对比目标版本">
                    <option v-for="v in groupVersions" :key="v.version" :value="v.version">v{{ v.version }}{{ v.frozen ? '（冻结）' : '' }}</option>
                  </select>
                  <button class="btn btn-xs btn-ghost" title="交换 base 与 target" @click="swapDiff">⇄ 交换</button>
                </div>
                <p v-if="diffCollapsedHint" class="text-xs text-base-content/50 mt-1">内容较长，仅展示变更区与前后 200 行</p>
                <div class="transition-all duration-200 ease-out mt-2">
                  <DiffView :lines="diffLines" empty-text="两个版本内容相同" />
                </div>
              </template>

              <textarea v-else-if="tab === 'spec' && editingSpec" v-model="specDraft" class="textarea textarea-bordered w-full font-mono text-xs" rows="14"></textarea>
              <textarea v-else-if="tab === 'plan' && editingPlan" v-model="planDraft" class="textarea textarea-bordered w-full font-mono text-xs" rows="14"></textarea>
              <pre v-else-if="tab === 'spec'" class="text-xs whitespace-pre-wrap bg-base-200 rounded p-3 max-h-72 overflow-auto">{{ specView }}</pre>
              <pre v-else-if="tab === 'plan'" class="text-xs whitespace-pre-wrap bg-base-200 rounded p-3 max-h-72 overflow-auto">{{ artifacts.plan || '（暂无）' }}</pre>
              <pre v-else-if="tab === 'exploration'" class="text-xs whitespace-pre-wrap bg-base-200 rounded p-3 max-h-72 overflow-auto">{{ artifacts.exploration || '（暂无）' }}</pre>

              <!-- C1/§9.4 f: B7 acceptance report = structured matrix (default) + AI conclusion (collapsible).
                   With system requirements → top-level rows = system requirements (grouped by repo) + requirement-entry summary +
                   the entry-level legacy test-case section; without, falls back to the requirement-entry matrix (same basis as the B7 engine). -->
              <div v-else-if="tab === 'acceptance'" class="transition-all duration-200 ease-out">
                <!-- Stats bar -->
                <div class="flex flex-wrap gap-1.5 mb-3 text-xs">
                  <span class="badge badge-sm badge-ghost">{{ matrixSharded ? '系统需求' : '需求' }} {{ matrixSharded ? sysreqs.length : requirements.length }}</span>
                  <span class="badge badge-sm badge-success">已覆盖 {{ coveredCount }}</span>
                  <span class="badge badge-sm" :class="uncoveredCount ? 'badge-warning' : 'badge-ghost'">未覆盖 {{ uncoveredCount }}</span>
                  <span class="badge badge-sm badge-success">通过 {{ resultCount.pass }}</span>
                  <span class="badge badge-sm" :class="resultCount.fail ? 'badge-error' : 'badge-ghost'">失败 {{ resultCount.fail }}</span>
                  <span class="badge badge-sm badge-ghost">未执行 {{ resultCount.none }}</span>
                </div>
                <p v-if="!requirements.length && !sysreqs.length" class="text-sm text-base-content/40 py-6 text-center">B1 尚未产出需求条目</p>
                <!-- Shard matrix: top-level rows = system requirements, grouped by repo -->
                <div v-else-if="matrixSharded" class="overflow-x-auto max-h-80 overflow-y-auto rounded border border-base-200">
                  <div v-for="g in sysreqGroups" :key="g.repoId" class="p-2 border-b border-base-200 last:border-b-0">
                    <div class="flex items-center gap-2 mb-1">
                      <button
                        class="link link-hover text-xs font-semibold"
                        :title="`查看微服务 ${g.repoName}`"
                        @click="jumpEntity(router, 'repo', g.repoId, g.repoName)"
                      >{{ g.repoName }}</button>
                      <span class="badge badge-xs badge-ghost">{{ g.items.length }} 条</span>
                    </div>
                    <table class="table table-sm">
                      <thead><tr><th>系统需求</th><th>用例与结果</th><th class="w-20">覆盖状态</th></tr></thead>
                      <tbody>
                        <tr
                          v-for="m in shardRows(g)"
                          :key="m.sr.id"
                          :class="m.cases.length ? (m.hasFail ? 'bg-error/5' : '') : 'bg-warning/10'"
                        >
                          <td class="text-xs align-top">
                            {{ m.sr.title }}
                            <span v-if="m.sr.requirement_id" class="text-base-content/40" :title="`溯源条目：${m.sr.requirement_title || '#' + m.sr.requirement_id}`">（{{ m.sr.requirement_title || `#${m.sr.requirement_id}` }}）</span>
                            <span v-if="reqAmbiguity(m.sr.requirement_id)" class="text-warning" :title="`歧义：${reqAmbiguity(m.sr.requirement_id)}`">⚠</span>
                          </td>
                          <td class="align-top">
                            <span v-if="!m.cases.length" class="text-xs text-base-content/40">（无关联用例）</span>
                            <div v-else class="flex flex-wrap gap-1">
                              <span
                                v-for="c in m.cases"
                                :key="c.id"
                                class="badge badge-sm"
                                :class="c.result === 'pass' ? 'badge-success' : c.result === 'fail' ? 'badge-error' : 'badge-ghost'"
                                :title="c.env_runtime || '执行环境未标注'"
                              >{{ c.title }} · {{ testResultName(c.result) }}</span>
                            </div>
                          </td>
                          <td class="align-top">
                            <span v-if="m.cases.length" class="badge badge-sm badge-success">覆盖</span>
                            <span v-else class="badge badge-sm badge-warning">未覆盖 ⚠</span>
                          </td>
                        </tr>
                      </tbody>
                    </table>
                  </div>
                </div>
                <!-- Matrix (legacy fallback): requirements × test_cases computed frontend-side -->
                <div v-else class="overflow-x-auto max-h-80 overflow-y-auto rounded border border-base-200">
                  <table class="table table-sm">
                    <thead><tr><th>需求条目</th><th>用例与结果</th><th class="w-20">覆盖状态</th></tr></thead>
                    <tbody>
                      <tr
                        v-for="m in matrix"
                        :key="m.req.id"
                        :class="m.cases.length ? (m.hasFail ? 'bg-error/5' : '') : 'bg-warning/10'"
                      >
                        <td class="text-xs align-top">
                          {{ m.req.title }}
                          <span v-if="m.req.ambiguity" class="text-warning" :title="m.req.ambiguity">⚠</span>
                        </td>
                        <td class="align-top">
                          <span v-if="!m.cases.length" class="text-xs text-base-content/40">（无关联用例）</span>
                          <div v-else class="flex flex-wrap gap-1">
                            <span
                              v-for="c in m.cases"
                              :key="c.id"
                              class="badge badge-sm"
                              :class="c.result === 'pass' ? 'badge-success' : c.result === 'fail' ? 'badge-error' : 'badge-ghost'"
                              :title="c.env_runtime || '执行环境未标注'"
                            >{{ c.title }} · {{ testResultName(c.result) }}</span>
                          </div>
                        </td>
                        <td class="align-top">
                          <span v-if="m.cases.length" class="badge badge-sm badge-success">覆盖</span>
                          <span v-else class="badge badge-sm badge-warning">未覆盖 ⚠</span>
                        </td>
                      </tr>
                    </tbody>
                  </table>
                </div>
                <!-- Requirement-entry summary (one level up from shards) + entry-level legacy test-case section -->
                <template v-if="matrixSharded">
                  <div class="mt-3">
                    <h5 class="text-xs font-semibold mb-1">需求条目汇总</h5>
                    <ul class="text-xs space-y-1">
                      <li v-for="s in reqSummary" :key="s.req.id" class="flex items-center gap-1 flex-wrap">
                        <span>{{ s.req.title }}</span>
                        <span v-if="s.req.ambiguity" class="text-warning" :title="s.req.ambiguity">⚠</span>
                        <span class="text-base-content/50">：{{ s.total ? `系统需求 ${s.total} 条，已覆盖 ${s.covered} 条` : '无系统需求分片' }}</span>
                      </li>
                      <li v-if="!reqSummary.length" class="text-base-content/40">（B1 尚未产出需求条目）</li>
                    </ul>
                  </div>
                  <div v-if="legacyMatrix.length" class="mt-3">
                    <h5 class="text-xs font-semibold mb-1">条目级存量用例（未挂分片）</h5>
                    <table class="table table-sm">
                      <tbody>
                        <tr v-for="m in legacyMatrix" :key="m.req.id" :class="m.hasFail ? 'bg-error/5' : ''">
                          <td class="text-xs w-40 align-top">{{ m.req.title }}</td>
                          <td class="align-top">
                            <div class="flex flex-wrap gap-1">
                              <span
                                v-for="c in m.cases"
                                :key="c.id"
                                class="badge badge-sm"
                                :class="c.result === 'pass' ? 'badge-success' : c.result === 'fail' ? 'badge-error' : 'badge-ghost'"
                                :title="c.env_runtime || '执行环境未标注'"
                              >{{ c.title }} · {{ testResultName(c.result) }}</span>
                            </div>
                          </td>
                        </tr>
                      </tbody>
                    </table>
                  </div>
                </template>
                <!-- Inline gate approval: accept / reject back to B6 -->
                <div class="flex items-center justify-between mt-3 flex-wrap gap-2">
                  <button
                    class="btn btn-error btn-outline btn-sm"
                    :class="{ 'btn-disabled': !canConfirm }"
                    :disabled="!b7GateRun"
                    :title="!canConfirm ? confirmDeniedText : (!b7GateRun ? 'B7 未处于等待审批状态' : '驳回后 workflow 将重新生成测试用例（B6）')"
                    @click="rejectB7"
                  >驳回至 B6（重新生成用例）</button>
                  <button
                    class="btn btn-success btn-sm"
                    :class="{ 'btn-disabled': !canConfirm }"
                    :disabled="!b7GateRun"
                    :title="!canConfirm ? confirmDeniedText : (!b7GateRun ? 'B7 未处于等待审批状态' : undefined)"
                    @click="approveB7"
                  >通过验收（B7 审批）→</button>
                </div>
                <!-- AI conclusions and risks (collapsible, hidden when absent; no markdown rendering, zero deps) -->
                <details v-if="artifacts.acceptance" class="collapse collapse-arrow bg-base-200 rounded mt-3">
                  <summary class="collapse-title text-sm font-medium py-2">AI 结论与风险（LLM 摘要）</summary>
                  <div class="collapse-content">
                    <pre class="text-xs whitespace-pre-wrap">{{ artifacts.acceptance }}</pre>
                  </div>
                </details>
              </div>

              <!-- System requirements tab (§9.3): microservice-level requirement units grouped by repo; input to B4 shard generation -->
              <div v-if="tab === 'sysreq'">
                <div class="flex flex-wrap gap-1.5 mb-3 text-xs">
                  <span class="badge badge-sm badge-ghost">{{ requirementLayerName('system') }} {{ sysreqs.length }}</span>
                  <span class="badge badge-sm badge-ghost">微服务 {{ sysreqGroups.length }}</span>
                </div>
                <div class="overflow-x-auto max-h-80 overflow-y-auto rounded border border-base-200">
                  <div v-for="g in sysreqGroups" :key="g.repoId" class="p-2 border-b border-base-200 last:border-b-0">
                    <div class="flex items-center gap-2 mb-1">
                      <button
                        class="link link-hover text-xs font-semibold"
                        :title="`查看微服务 ${g.repoName}`"
                        @click="jumpEntity(router, 'repo', g.repoId, g.repoName)"
                      >{{ g.repoName }}</button>
                      <span class="badge badge-xs badge-ghost">{{ g.items.length }} 条</span>
                    </div>
                    <table class="table table-sm">
                      <thead><tr><th>标题</th><th class="w-44">溯源条目</th><th>描述</th><th class="w-24"></th></tr></thead>
                      <tbody>
                        <tr v-for="sr in g.items" :key="sr.id">
                          <td class="text-xs">
                            {{ sr.title }}
                            <!-- §9.4: chip of this shard's latest spec version; click jumps to the Spec tab's matching group -->
                            <button
                              v-if="shardSpecMap.get(sr.id)"
                              class="badge badge-xs font-mono ml-1 hover:badge-primary"
                              :class="shardSpecMap.get(sr.id)!.frozen ? 'badge-outline' : 'badge-warning'"
                              :title="`该分片最新 spec v${shardSpecMap.get(sr.id)!.version}${shardSpecMap.get(sr.id)!.frozen ? '（已冻结）' : '（未冻结）'}，点击查看`"
                              @click="jumpEntity(router, 'spec', Number(fid), sr.title, { sr: String(sr.id) })"
                            >spec v{{ shardSpecMap.get(sr.id)!.version }}</button>
                          </td>
                          <td class="text-xs">
                            <template v-if="sr.requirement_id">
                              {{ sr.requirement_title || `#${sr.requirement_id}` }}
                              <span v-if="reqAmbiguity(sr.requirement_id)" class="text-warning" :title="`歧义：${reqAmbiguity(sr.requirement_id)}`">⚠</span>
                            </template>
                            <span v-else class="text-base-content/40">—（技术性需求）</span>
                          </td>
                          <td class="text-xs max-w-48 truncate" :title="sr.description">{{ sr.description || '—' }}</td>
                          <td class="text-right whitespace-nowrap">
                            <button class="btn btn-xs btn-ghost" :class="{ 'btn-disabled': !canWrite }" :title="canWrite ? undefined : deniedText" @click="openSysreq(sr)">编辑</button>
                            <button class="btn btn-xs btn-ghost text-error" :class="{ 'btn-disabled': !canWrite }" :title="canWrite ? undefined : deniedText" @click="delSysreq(sr)">删除</button>
                          </td>
                        </tr>
                      </tbody>
                    </table>
                  </div>
                </div>
                <!-- Empty-state policy (§8.5/§9.8): empty attach = nothing to generate; guide back to B2, no silent heuristic filling -->
                <p v-if="!sysreqGroups.length" class="text-sm text-base-content/40 py-6 text-center">
                  暂无系统需求——
                  <button
                    class="btn btn-xs btn-ghost text-primary"
                    :class="{ 'btn-disabled': !canWrite || !hasRequirementRepos }"
                    :title="!hasRequirementRepos ? '需求条目尚未挂靠微服务，请先在 B2 确认挂靠' : (canWrite ? undefined : deniedText)"
                    @click="generateDefaults"
                  >按需求条目一键默认拆分</button>
                  <span v-if="!hasRequirementRepos" class="block mt-1 text-xs">需求条目尚未挂靠微服务，请先在 B2 确认挂靠。</span>
                </p>
              </div>

                <!-- cases tab: "edit" on rows; the dialog is TestCaseDialog -->
              <div v-if="tab === 'cases'">
                <table class="table table-zebra table-sm">
                  <thead><tr><th>用例</th><th class="w-28">结果</th><th class="w-16"></th></tr></thead>
                  <tbody>
                    <tr v-for="c in artifacts.test_cases || []" :key="c.id">
                      <td class="text-xs">{{ c.title }}</td>
                      <td>
                        <select v-model="c.result" class="select select-bordered select-xs w-full" :disabled="!canTestCase" @change="saveCaseResult(c)">
                          <option value="">未执行</option><option value="pass">通过</option><option value="fail">失败</option>
                        </select>
                      </td>
                      <td class="text-right">
                        <button
                          class="btn btn-xs btn-ghost"
                          :class="{ 'btn-disabled': !canTestCase }"
                          :title="canTestCase ? undefined : caseDeniedText"
                          @click="editingCaseId = c.id; caseDlg = true"
                        >编辑</button>
                      </td>
                    </tr>
                  </tbody>
                </table>
              </div>
              <div v-if="tab === 'releases'">
                <div v-for="rel in artifacts.releases || []" :key="rel.id" class="mb-3">
                  <div class="flex items-center gap-2">
                    <b>{{ rel.version }}</b>
                    <span class="badge badge-xs" :class="releaseStatusBadgeClass(rel.status)">{{ releaseStatusName(rel.status) }}</span>
                    <button class="btn btn-xs btn-ghost" :class="{ 'btn-disabled': !canWrite }" :title="canWrite ? undefined : deniedText" @click="editRelease(rel)">编辑</button>
                    <button v-if="rel.status === 'draft'" class="btn btn-xs btn-ghost text-primary" :disabled="archiving === rel.id" @click="archiveRelease(rel)">
                      <span v-if="archiving === rel.id" class="loading loading-spinner loading-xs"></span>归档
                    </button>
                  </div>
                  <pre class="text-xs whitespace-pre-wrap bg-base-200 rounded p-2 mt-1 max-h-40 overflow-auto">{{ rel.release_note }}</pre>
                </div>
                <p v-if="!(artifacts.releases || []).length" class="text-xs text-base-content/40">（暂无）</p>
              </div>

              <!-- Executions tab (sidebar IA §4): this feature's agent pipelines — #id/branch,
                   stage dots (daisyUI status), status badge, time; row click → PipelineDetail;
                   5s polling while the tab is active (same contract as PipelineDetail) -->
              <div v-if="tab === 'exec'">
                <div v-if="execLoading && !execPipelines.length" class="py-10 text-center">
                  <span class="loading loading-spinner loading-md"></span>
                </div>
                <p v-else-if="execError" class="text-sm text-error py-6 text-center">
                  {{ t('sysreq.execLoadFailed') }}
                  <button class="btn btn-xs btn-ghost text-primary" @click="loadExecPipelines()">{{ t('sysreq.retry') }}</button>
                </p>
                <template v-else>
                  <table class="table table-zebra table-sm">
                    <thead>
                      <tr>
                        <th>{{ t('sysreq.execColPipeline') }}</th>
                        <th>{{ t('sysreq.execColStage') }}</th>
                        <th>{{ t('sysreq.execColStatus') }}</th>
                        <th>{{ t('sysreq.execColTime') }}</th>
                      </tr>
                    </thead>
                    <tbody>
                      <tr
                        v-for="p in execPipelines"
                        :key="p.id"
                        class="cursor-pointer hover:bg-base-200"
                        tabindex="0"
                        :aria-label="`查看流水线 #${p.id}`"
                        :title="`查看流水线 #${p.id}`"
                        @click="router.push(`/pipelines/${p.id}`)"
                        @keydown.enter="router.push(`/pipelines/${p.id}`)"
                      >
                        <td>
                          <div class="font-mono text-xs">#{{ p.id }}</div>
                          <div class="text-xs text-base-content/60 truncate max-w-48" :title="p.branch_name">{{ p.branch_name }}</div>
                        </td>
                        <td>
                          <div class="flex items-center gap-1.5">
                            <span
                              v-for="(st, i) in PIPELINE_STAGES"
                              :key="st"
                              class="status"
                              :class="stageDotClass(p, i)"
                              :title="PIPELINE_STAGE_NAMES[st]"
                            ></span>
                          </div>
                        </td>
                        <td><span class="badge badge-sm" :class="pipelineStatusBadgeClass(p.status)">{{ pipelineStatusName(p.status) }}</span></td>
                        <td class="text-xs">{{ fmtDate(p.created_at) }}</td>
                      </tr>
                    </tbody>
                  </table>
                  <p v-if="!execPipelines.length" class="text-sm text-base-content/40 py-6 text-center">
                    {{ t('sysreq.execEmpty') }}
                    <button class="btn btn-xs btn-ghost text-primary" @click="router.push(`/pipelines/new?feature=${fid}`)">{{ t('sysreq.execNew') }}</button>
                  </p>
                </template>
              </div>
              <span v-if="tab === 'spec' && artifacts.spec_frozen" class="badge badge-sm badge-info ml-2">spec 已冻结</span>
            </div>
          </div>
        </div>
      </div>
    </template>

    <!-- Upload PRD (AppModal; A5 elapsed counter, cancelling doesn't abort the request) -->
    <AppModal :open="prdDlg" title="上传 PRD" @close="prdDlg = false">
      <div class="space-y-3">
        <input ref="prdFile" type="file" accept=".pdf,.txt,.md" class="file-input file-input-bordered w-full" />
        <div class="divider text-xs">或</div>
        <input v-model="prdUrl" class="input input-bordered w-full" placeholder="PRD 链接（http/https）" />
        <!-- A5: elapsed counter (>10s appends a second-line hint); the sync endpoint can't be aborted, so the copy promises no cancel -->
        <p v-if="prdTask.running.value" class="text-xs text-base-content/60">{{ prdTask.hint.value || '解析 PRD 中…' }}</p>
        <p v-if="prdTask.slow.value" class="text-xs text-base-content/40">任务较大，可能需要 1–2 分钟，可先处理其他页面</p>
      </div>
      <div class="modal-action">
        <button class="btn" :disabled="prdTask.running.value" @click="prdDlg = false">取消</button>
        <button class="btn btn-primary" :disabled="prdTask.running.value" @click="prdTask.run()">
          <span v-if="prdTask.running.value" class="loading loading-spinner loading-sm"></span>解析并写入
        </button>
      </div>
    </AppModal>

    <!-- Requirement editing (AppModal) -->
    <AppModal :open="reqDlg" title="编辑需求条目" @close="reqDlg = false">
      <div class="space-y-3">
        <fieldset class="fieldset"><legend class="fieldset-legend">标题</legend><input v-model="reqForm.title" class="input input-bordered w-full" /></fieldset>
        <fieldset class="fieldset"><legend class="fieldset-legend">描述</legend><textarea v-model="reqForm.description" class="textarea textarea-bordered w-full" rows="4"></textarea></fieldset>
        <fieldset class="fieldset"><legend class="fieldset-legend">歧义标注</legend><input v-model="reqForm.ambiguity" class="input input-bordered w-full" /></fieldset>
      </div>
      <div class="modal-action">
        <button class="btn" @click="reqDlg = false">取消</button>
        <button class="btn btn-primary" @click="saveReq">保存</button>
      </div>
    </AppModal>

    <!-- B2 attach adjustment (AppModal) -->
    <AppModal :open="repoDlg" title="调整服务挂靠" @close="repoDlg = false">
      <p class="text-xs text-base-content/50 mb-3">B2 确认：推荐可修改或拒绝（全部取消 = 拒绝挂靠）</p>
      <div class="space-y-2 max-h-64 overflow-y-auto">
        <label v-for="r in allRepos" :key="r.id" class="flex items-center gap-2">
          <input v-model="repoPick" type="checkbox" class="checkbox checkbox-sm" :value="r.id" />
          <span class="text-sm">{{ r.name }}</span>
          <span class="text-xs text-base-content/50 truncate">{{ r.description }}</span>
        </label>
      </div>
      <fieldset class="fieldset mt-3"><legend class="fieldset-legend">推荐理由</legend><input v-model="repoReason" class="input input-bordered w-full" placeholder="选填" /></fieldset>
      <div class="modal-action">
        <button class="btn" @click="repoDlg = false">取消</button>
        <button class="btn btn-primary" @click="saveRepos">保存</button>
      </div>
    </AppModal>

    <!-- Release editing (AppModal) -->
    <AppModal :open="relDlg" :title="`编辑发布单 ${relForm.version || ''}`" @close="relDlg = false">
      <div class="space-y-3">
        <fieldset class="fieldset"><legend class="fieldset-legend">Release Note</legend><textarea v-model="relForm.release_note" class="textarea textarea-bordered w-full" rows="6"></textarea></fieldset>
        <fieldset class="fieldset"><legend class="fieldset-legend">回滚说明</legend><textarea v-model="relForm.rollback_note" class="textarea textarea-bordered w-full" rows="4"></textarea></fieldset>
      </div>
      <div class="modal-action">
        <button class="btn" @click="relDlg = false">取消</button>
        <button class="btn btn-primary" @click="saveRelease">保存</button>
      </div>
    </AppModal>

    <!-- Impact surface (AppModal; jumps all go through jumpEntity) -->
    <AppModal :open="impactDlg" :title="`影响面 · ${impactTitle}`" max-w="max-w-2xl" @close="impactDlg = false">
      <div class="max-h-[60vh] overflow-y-auto">
        <table class="table table-zebra table-sm">
          <thead><tr><th>物料</th><th>名称</th><th>跳数</th><th>方向</th></tr></thead>
          <tbody>
            <tr
              v-for="(it, i) in impacts"
              :key="i"
              class="hover cursor-pointer"
              tabindex="0"
              :aria-label="`跳转到 ${it.type} ${it.name}`"
              @click="jumpEntity(router, it.type, it.id, it.name)"
              @keydown.enter="jumpEntity(router, it.type, it.id, it.name)"
            >
              <td><span class="badge badge-xs badge-outline">{{ it.type }}</span></td>
              <td class="text-xs">{{ it.name }}</td>
              <td>{{ it.depth }}</td>
              <td class="text-xs">{{ it.via === 'out' ? '→ 下游' : '→ 上游' }}</td>
            </tr>
          </tbody>
        </table>
        <p v-if="!impacts.length" class="text-sm text-base-content/40 text-center py-6">无关联物料</p>
      </div>
      <div class="modal-action"><button class="btn" @click="impactDlg = false">关闭</button></div>
    </AppModal>

    <!-- Microservice declarations (§9.2): feature_repos full replacement (ADR 0003 style, PUT /features/:id/repos) -->
    <AppModal :open="declareDlg" title="声明 PRD 微服务范围" @close="declareDlg = false">
      <p class="text-xs text-base-content/50 mb-3">
        PRD 级声明只增不减：B2 挂靠新微服务时自动并入；取消勾选并保存即手动移除声明。与条目级挂靠（B2）并存展示。
      </p>
      <div class="space-y-2 max-h-64 overflow-y-auto">
        <label v-for="r in allRepos" :key="r.id" class="flex items-center gap-2">
          <input v-model="declarePick" type="checkbox" class="checkbox checkbox-sm" :value="r.id" />
          <span class="text-sm">{{ r.name }}</span>
          <span v-if="derivedRepoIds.has(r.id)" class="text-xs text-base-content/40">（条目已挂靠）</span>
        </label>
        <p v-if="!allRepos.length" class="text-xs text-base-content/40">（尚无代码库可声明）</p>
      </div>
      <div class="modal-action">
        <button class="btn" @click="declareDlg = false">取消</button>
        <button class="btn btn-primary" :disabled="declaring" @click="saveDeclare">
          <span v-if="declaring" class="loading loading-spinner loading-sm"></span>保存
        </button>
      </div>
    </AppModal>

    <!-- System requirement create/edit (§9.3): feature required field hidden (it's the current PRD), repo required,
         requirement optional dropdown (ambiguous entries marked with ⚠) -->
    <AppModal :open="sysreqDlg" :title="sysreqForm.id ? '编辑系统需求' : '新建系统需求'" @close="sysreqDlg = false">
      <div class="space-y-3">
        <p class="text-xs text-base-content/40 -mt-2">* 为必填；归属功能：{{ feature?.title }}</p>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">微服务<span class="text-error" aria-hidden="true">*</span></legend>
          <select
            v-model="sysreqForm.repo_id"
            class="select select-bordered w-full"
            :class="{ 'select-error': sysreqErrors.repo_id }"
            :aria-invalid="!!sysreqErrors.repo_id"
            :aria-describedby="sysreqErrors.repo_id ? 'err-sysreq-repo' : undefined"
          >
            <option disabled :value="0">选择微服务</option>
            <option v-for="r in allRepos" :key="r.id" :value="r.id">{{ r.name }}</option>
          </select>
          <p v-if="sysreqErrors.repo_id" id="err-sysreq-repo" class="text-xs text-error mt-1" role="alert">{{ sysreqErrors.repo_id }}</p>
        </fieldset>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">标题<span class="text-error" aria-hidden="true">*</span></legend>
          <input
            v-model="sysreqForm.title"
            class="input input-bordered w-full"
            :class="{ 'input-error': sysreqErrors.title }"
            :aria-invalid="!!sysreqErrors.title"
            :aria-describedby="sysreqErrors.title ? 'err-sysreq-title' : undefined"
          />
          <p v-if="sysreqErrors.title" id="err-sysreq-title" class="text-xs text-error mt-1" role="alert">{{ sysreqErrors.title }}</p>
        </fieldset>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">溯源需求条目</legend>
          <select v-model="sysreqForm.requirement_id" class="select select-bordered w-full" aria-label="溯源需求条目（可选）">
            <option :value="0">（无对应条目）</option>
            <option v-for="r in requirements" :key="r.id" :value="r.id">
              {{ r.title }}<template v-if="r.ambiguity">（歧义⚠）</template>
            </option>
          </select>
          <p class="text-xs text-base-content/40 mt-1">可选：溯源到本 PRD 的{{ requirementLayerName('business') }}条目；同一（条目 × 微服务）可拆多条。</p>
        </fieldset>
        <fieldset class="fieldset"><legend class="fieldset-legend">描述</legend><textarea v-model="sysreqForm.description" class="textarea textarea-bordered w-full" rows="4"></textarea></fieldset>
      </div>
      <div class="modal-action">
        <button class="btn" @click="sysreqDlg = false">取消</button>
        <button class="btn btn-primary" :disabled="sysreqSaving" @click="saveSysreq">
          <span v-if="sysreqSaving" class="loading loading-spinner loading-sm"></span>保存
        </button>
      </div>
    </AppModal>

    <!-- C2: test-case edit dialog (presetFeatureId=current feature) -->
    <TestCaseDialog :open="caseDlg" :case-id="editingCaseId" :preset-feature-id="Number(fid)" @close="caseDlg = false" @saved="onCaseSaved" />
  </div>
</template>

<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { api, errMsg } from '../api/http'
import { toast, promptDialog, confirmDialog } from '../ui/feedback'
import { useAsyncPage } from '../ui/useAsyncPage'
import { usePolling } from '../ui/usePolling'
import { useLongTask } from '../ui/useLongTask'
import PageSkeleton from '../ui/PageSkeleton.vue'
import ErrorState from '../ui/ErrorState.vue'
import NotFoundState from '../ui/NotFoundState.vue'
import AppModal from '../ui/AppModal.vue'
import DiffView from '../ui/DiffView.vue'
import TestCaseDialog from '../ui/TestCaseDialog.vue'
import { lineDiff, diffCollapsed } from '../ui/diff'
import { jumpEntity } from '../ui/jump'
import { groupSpecVersions, specGroupLabel, type SpecGroup } from '../ui/specGroups'
import { useForm } from '../ui/useForm'
import {
  featureStateName, featureStateBadgeClass, runStatusName, nodeStatusName, nodeStatusBadgeClass,
  testResultName, releaseStatusName, releaseStatusBadgeClass, rbacDeniedText, repoSourceName,
  requirementLayerName, REJECT_SHARD_NONE, SPEC_LEGACY_GROUP_LABEL, groupName,
  pipelineStatusName, pipelineStatusBadgeClass,
} from '../ui/labels'
import { fmtDate } from '../ui/format'
import { PIPELINE_STAGES, PIPELINE_STAGE_NAMES, stageDotClass } from '../ui/pipelineStage'
import { useAuth } from '../stores/auth'

const auth = useAuth()
// RBAC v2 DR6: the PRD chain (entries/attach/spec/plan/shard) belongs to prd:write; the dual check covers status-advancement feature:write entries
const canWrite = computed(() => auth.can('feature:write') && auth.can('prd:write'))
const canConfirm = computed(() => auth.can('gate:confirm'))
const canTestCase = computed(() => auth.can('testcase:write'))
const deniedText = rbacDeniedText(['feature:write'])
const confirmDeniedText = rbacDeniedText(['gate:confirm'])
const caseDeniedText = rbacDeniedText(['testcase:write'])

const route = useRoute()
const router = useRouter()
const { t } = useI18n()
const fid = computed(() => route.params.id as string)
const feature = ref<any>(null)
const runs = ref<any[]>([])
const nodes = ref<Record<number, any[]>>({})
const requirements = ref<any[]>([])
const artifacts = ref<any>({})
const advanceTo = ref('')
const advancing = ref(false)
const activeRun = ref<number | null>(null)
const rejectTargets = ref<Record<string, string>>({})
// §9.4 c: B4 rejection shard (0 = whole node; reject_target assembled as B4:SR{id})
const rejectSRs = ref<Record<string, number>>({})
const tab = ref('spec')
const tabs = [
  { key: 'spec', name: 'Spec' }, { key: 'sysreq', name: '系统需求' },
  { key: 'plan', name: 'Plan' }, { key: 'exploration', name: '探索报告' },
  { key: 'acceptance', name: '验收报告' }, { key: 'cases', name: '用例' },
  { key: 'releases', name: '发布单' },
  // sidebar IA §4: executions tab — this feature's agent pipelines (global list lives at /system-requirements)
  { key: 'exec', name: '执行', i18nKey: 'sysreq.execTab' },
]
// Tab label: legacy tabs keep their zh baseline; the S6 tab carries an i18n key (zh+en dictionaries).
function tabLabel(tb: { key: string; name: string; i18nKey?: string }): string {
  return tb.i18nKey ? t(tb.i18nKey) : tb.name
}
const allStates = ['draft', 'specified', 'planned', 'in_test', 'accepted', 'released', 'archived']
const allRepos = ref<any[]>([])

// Edit state
const editingSpec = ref(false)
const editingPlan = ref(false)
const specDraft = ref('')
const planDraft = ref('')
const specVersions = ref<any[]>([])
const specViewVer = ref<number | null>(null)
const specView = ref('')

// ---------- Spec shard grouping (§9.4 b/§9.8: backend returns flat, frontend groups by system requirement) ----------
// Current group: 0 = legacy full group; >0 = system-requirement shard id. version increments within a shard;
// version lookups always happen within the group (version numbers may repeat across groups).
const specGroupSR = ref(0)
const specGroups = computed<SpecGroup[]>(() => groupSpecVersions(specVersions.value))
const specGroup = computed(() => specGroups.value.find((g) => g.srId === specGroupSR.value) || null)
const groupVersions = computed(() => specGroup.value?.versions || [])
// The legacy full group is read-only (§9.4 a: existing NULL rows kept read-only); purely legacy features (no
// shards) keep the original editing channel to avoid regression.
const legacyReadonly = computed(() => specGroupSR.value === 0 && specGroups.value.some((g) => g.srId > 0))

// System requirement → that shard's latest spec version row (for sysreq tab chips / matrix display)
const shardSpecMap = computed(() => {
  const m = new Map<number, any>()
  for (const v of specVersions.value) {
    const srId = Number(v.system_requirement_id) || 0
    if (srId <= 0) continue
    const cur = m.get(srId)
    if (!cur || v.version > cur.version) m.set(srId, v)
  }
  return m
})

// plan shard: target shard for saves (0 = legacy full) + the B5 shard version list (read-only display)
const planShardSR = ref(0)
const planShards = computed<any[]>(() => {
  for (const r of runs.value) {
    for (const n of nodes.value[r.id] || []) {
      if (n.node_id !== 'B5' || !n.output_json) continue
      try {
        const out = JSON.parse(n.output_json)
        if (Array.isArray(out.plans) && out.plans.length) return out.plans
      } catch { /* silently ignore invalid JSON */ }
    }
  }
  return []
})
function planShardLabel(p: any): string {
  const srId = Number(p?.system_requirement_id) || 0
  if (!srId) return `feature 全量 plan v${p?.plan_version ?? '?'}`
  const sr = sysreqs.value.find((s: any) => s.id === srId)
  const name = sr ? `${sr.repo_name} · ${sr.title}` : `SR${srId}`
  return `${name} plan v${p?.plan_version ?? '?'}`
}

// A2: spec compare mode (base=second-newest, target=newest)
const compareMode = ref(false)
const diffBase = ref<number | null>(null)
const diffTarget = ref<number | null>(null)

const prdDlg = ref(false)
const prdFile = ref<HTMLInputElement>()
const prdUrl = ref('')
const reqDlg = ref(false)
const reqForm = ref<any>({})
const repoDlg = ref(false)
const repoPick = ref<number[]>([])
const repoReason = ref('')
const currentReq = ref<any>(null)
const relDlg = ref(false)
const relForm = ref<any>({})
const impactDlg = ref(false)
const impacts = ref<any[]>([])
const impactTitle = ref('')
const archiving = ref<number | null>(null)

// C2: test-case dialog
const caseDlg = ref(false)
const editingCaseId = ref<number | null>(null)

// ---------- Executions tab (sidebar IA §4): this feature's agent pipelines ----------
// Data: the existing GET /pipelines list filtered client-side by feature_id (zero backend change;
// _skipProject keeps the filter independent of the global project switcher). While the tab is
// active it polls every 5s (usePolling, same visibility/backoff contract as PipelineDetail).
const execPipelines = ref<any[]>([])
const execLoading = ref(false)
const execError = ref<any>(null)
const execPolling = usePolling(async () => {
  await fetchExecPipelines(true)
})
async function fetchExecPipelines(silent = false) {
  if (!silent) {
    execLoading.value = true
    execError.value = null
  }
  try {
    const { data } = await api.get('/pipelines', { _silent: true, _skipProject: true })
    execPipelines.value = (data.pipelines || []).filter((p: any) => p.feature_id === Number(fid.value))
  } catch (e: any) {
    if (!silent) execError.value = e
  } finally {
    if (!silent) execLoading.value = false
  }
}
watch(
  tab,
  (tb) => {
    if (tb === 'exec') {
      if (!execPipelines.value.length) fetchExecPipelines()
      execPolling.start()
    } else {
      execPolling.stop()
    }
  },
  { immediate: true },
)
// Same-component param change (/features/A → /features/B) never remounts the page, so watching
// tab alone would keep feature A's rows on screen until the next poll tick: reset and refetch on
// fid change (S6 review minor). fetchExecPipelines reads fid at call time, so it filters by the new id.
watch(fid, () => {
  execPipelines.value = []
  execError.value = null
  if (tab.value === 'exec') fetchExecPipelines()
})

// ---------- Link chain (§4.5/§9.2/§9.3) ----------
// Sprint re-attach dropdown (PUT /features/:id with the full body updates iteration_id)
const sprints = ref<any[]>([])
const sprintPick = ref(0)
// PRD-level microservice declarations (feature_repos): GET/PUT /features/:id/repos
const featureRepoIds = ref<number[]>([])
const declareDlg = ref(false)
const declarePick = ref<number[]>([])
const declaring = ref(false)
// System-requirement entities (§9.3)
const sysreqs = ref<any[]>([])
const sysreqDlg = ref(false)
const sysreqSaving = ref(false)
const generating = ref(false)
const { form: sysreqForm, errors: sysreqErrors, run: runSysreqForm, reset: resetSysreqForm } = useForm(
  {
    title: [{ type: 'required', msg: '请输入标题' }],
    repo_id: [{ type: 'custom', msg: '请选择微服务', check: (v) => Number(v) > 0 }],
  },
  { id: null as number | null, repo_id: 0, requirement_id: 0, title: '', description: '' },
)

// D: pause/resume re-entrancy guard
const acting = ref(false)
const workflowCard = ref<HTMLElement>()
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

// ---------- Page four states (P0-1) ----------
// Main request + dependent requests (runs/requirements/artifacts/specs) keep Promise.all semantics:
// any failure puts the whole page into ErrorState, and one retry refetches everything. Route param changes auto-reload via skeleton.
const { data: pageData, loading, error, notFound, reload: load } = useAsyncPage(async () => {
  const id = route.params.id as string
  // The link-chain trio is fetched together: feature_repos (declarations), system requirements, and all repos (name resolution and the declaration dropdown;
  // _skipProject: exempt from the global project switcher's filter, so cross-project PRDs can still see declarable microservices).
  // The two new endpoints are non-fatal (catch resolves to empty): a 404 on the feature itself still goes to NotFound, the link area degrades to empty,
  // never escalating new-endpoint errors into a whole-page failure.
  const [{ data: f }, { data: rs }, { data: reqs }, { data: art }, { data: sv }, { data: fr }, { data: srs }, { data: ars }] = await Promise.all([
    api.get(`/features/${id}`, { _silent: true }),
    api.get(`/features/${id}/runs`, { _silent: true }),
    api.get(`/features/${id}/requirements`, { _silent: true }),
    api.get(`/features/${id}/artifacts`, { _silent: true }),
    api.get(`/features/${id}/specs`, { _silent: true }),
    api.get(`/features/${id}/repos`, { _silent: true }).catch(() => ({ data: null as any })),
    api.get(`/features/${id}/system-requirements`, { _silent: true }).catch(() => ({ data: null as any })),
    api.get('/repos', { _silent: true, _skipProject: true }),
  ])
  const nodesMap: Record<number, any[]> = {}
  for (const r of rs || []) {
    const { data } = await api.get(`/runs/${r.id}/nodes`, { _silent: true })
    nodesMap[r.id] = data || []
  }
  return { f, rs, reqs, art, sv, fr, srs, ars, nodesMap }
}, { watchDeps: () => route.params.id })

watch(pageData, (d) => { if (d) applyPage(d) })

function applyPage(d: typeof pageData.value) {
  feature.value = d.f
  runs.value = d.rs || []
  nodes.value = d.nodesMap || {}
  requirements.value = d.reqs || []
  artifacts.value = d.art
  specVersions.value = d.sv || []
  featureRepoIds.value = d.fr?.repoIds || []
  sysreqs.value = d.srs || []
  allRepos.value = d.ars || []
  sprintPick.value = d.f?.iteration_id || 0
  ensureSprints() // re-attach dropdown options (silent, all iterations)
  // Group validity: current group → first shard group → legacy group (the shard era focuses shards by default),
  // the view lands on that group's newest version; version increments within a shard, lookups always stay in-group.
  if (!specGroups.value.some((g) => g.srId === specGroupSR.value)) {
    specGroupSR.value = specGroups.value.find((g) => g.srId > 0)?.srId ?? specGroups.value[0]?.srId ?? 0
  }
  syncSpecView()
  if (!runs.value.some((r) => r.id === activeRun.value)) activeRun.value = runs.value[0]?.id ?? null
  resetBaselines()
  syncPolling()
  consumePendingRun() // ?run= deep link (P1-7 / C3)
  consumePendingSpec() // ?tab=spec&sr= group deep link (§9.4)
}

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

// ---------- A2: spec version compare (in-group basis) ----------
function specContentOf(v: number | null): string {
  return groupVersions.value.find((x) => x.version === v)?.content ?? ''
}
// Land the view on the current group's newest version and reset the compare base (shared by group switch / page reload)
function syncSpecView() {
  const vs = groupVersions.value
  specViewVer.value = vs[0]?.version ?? null
  specView.value = vs[0]?.content ?? ''
  resetDiffDefaults()
}
function onSpecGroupChange() {
  editingSpec.value = false // the draft belongs to the original group; switching groups cancels editing
  syncSpecView()
}
function resetDiffDefaults() {
  // defaults: base=second-newest, target=newest (in-group)
  diffTarget.value = groupVersions.value[0]?.version ?? null
  diffBase.value = groupVersions.value[1]?.version ?? diffTarget.value
}
function toggleCompare() {
  compareMode.value = !compareMode.value
  if (compareMode.value) {
    resetDiffDefaults()
    editingSpec.value = false
  }
}
function swapDiff() {
  const b = diffBase.value
  diffBase.value = diffTarget.value
  diffTarget.value = b
}
const diffLines = computed(() => {
  if (!compareMode.value || diffBase.value == null || diffTarget.value == null) return []
  return lineDiff(specContentOf(diffBase.value), specContentOf(diffTarget.value))
})
const diffCollapsedHint = computed(() => {
  if (!compareMode.value || diffBase.value == null || diffTarget.value == null) return false
  return diffCollapsed(specContentOf(diffBase.value), specContentOf(diffTarget.value))
})

// ---------- C1/§9.4 f: B7 acceptance matrix (computed frontend-side, same basis as the B7 engine) ----------
// With system requirements → the aggregation key becomes bySysReq: top-level rows = system requirements (grouped by repo, rendered via
// sysreqGroups + shardRows), plus a requirement-entry summary and the entry-level legacy test-case section; without system requirements
// it falls back to byReq for compatibility (matrix, unchanged behavior).
const allCases = computed<any[]>(() => artifacts.value.test_cases || [])
const matrixSharded = computed(() => sysreqs.value.length > 0)
function shardCases(srId: number): any[] {
  return allCases.value.filter((c: any) => Number(c.system_requirement_id) === srId)
}
// System-requirement rows within a repo group (system requirement × test case)
function shardRows(g: { items: any[] }) {
  return g.items.map((sr: any) => {
    const cases = shardCases(sr.id)
    return { sr, cases, hasFail: cases.some((c: any) => c.result === 'fail') }
  })
}
// Requirement-entry summary: entry → shard count / covered shard count
const reqSummary = computed(() =>
  requirements.value.map((r) => {
    const srs = sysreqs.value.filter((sr: any) => sr.requirement_id === r.id)
    const covered = srs.filter((sr: any) => shardCases(sr.id).length > 0).length
    return { req: r, total: srs.length, covered }
  }),
)
// Entry-level legacy test cases (migration-window leftovers not yet attached to shards), keeping the entry × test-case basis
const legacyMatrix = computed(() =>
  requirements.value
    .map((r) => {
      const cases = allCases.value.filter((c: any) => !Number(c.system_requirement_id) && c.requirement_id === r.id)
      return { req: r, cases, hasFail: cases.some((c: any) => c.result === 'fail') }
    })
    .filter((m) => m.cases.length),
)
// Legacy fallback matrix (when the feature has no system requirements)
const matrix = computed(() =>
  requirements.value.map((r) => {
    const cases = allCases.value.filter((c: any) => c.requirement_id === r.id)
    return { req: r, cases, hasFail: cases.some((c: any) => c.result === 'fail') }
  }),
)
const coveredCount = computed(() =>
  matrixSharded.value
    ? sysreqs.value.filter((sr: any) => shardCases(sr.id).length > 0).length
    : matrix.value.filter((m) => m.cases.length).length,
)
const uncoveredCount = computed(() =>
  matrixSharded.value ? sysreqs.value.length - coveredCount.value : matrix.value.length - coveredCount.value,
)
const resultCount = computed(() => {
  const all: any[] = artifacts.value.test_cases || []
  return {
    pass: all.filter((c) => c.result === 'pass').length,
    fail: all.filter((c) => c.result === 'fail').length,
    none: all.filter((c) => !c.result).length,
  }
})
// Runs with a B7 node in waiting_gate (the enable condition for approve/reject buttons)
const b7GateRun = computed(() =>
  runs.value.find((r) => (nodes.value[r.id] || []).some((n: any) => n.node_id === 'B7' && n.status === 'waiting_gate')) || null,
)

async function approveB7() {
  const run = b7GateRun.value
  if (!run || !canConfirm.value) return
  try {
    // Gate "approve" skips confirmation: the button itself is the explicit approval action (same as the existing decide() convention)
    await api.post(`/runs/${run.id}/nodes/B7/approve`, { comment: '确认' })
    toast('B7 验收已通过，进入 B8 发布文档', 'success')
    refreshAfterOp()
  } catch (e) { toast(errMsg(e), 'error') }
}
async function rejectB7() {
  const run = b7GateRun.value
  if (!run || !canConfirm.value) return
  const value = await promptDialog('驳回意见（必填）', '驳回验收至 B6', '', true)
  if (value === null) return
  try {
    await api.post(`/runs/${run.id}/nodes/B7/reject`, { comment: value, reject_target: 'B6' })
    toast('已驳回至 B6：workflow 将重新生成测试用例', 'success')
    refreshAfterOp()
  } catch (e) { toast(errMsg(e), 'error') }
}

// ---------- C2: test-case create/edit ----------
function openCaseCreate() {
  if (!canTestCase.value) return
  editingCaseId.value = null
  caseDlg.value = true
}
function onCaseSaved() {
  caseDlg.value = false
  load()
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
  const { data: rs } = await api.get(`/features/${id}/runs`, { _silent: true })
  const newRuns: any[] = rs || []
  for (const r of newRuns) {
    const prev = runPrevStatus.value[r.id]
    if (prev === undefined) runPrevStatus.value[r.id] = r.status // new run (someone else forked/reran): record baseline without announcing
    else if (prev !== r.status) onRunChanged(prev, r)
  }
  runs.value = newRuns
  const ar = activeRun.value
  if (ar != null && newRuns.some((r) => r.id === ar)) {
    const { data: ns } = await api.get(`/runs/${ar}/nodes`, { _silent: true })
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
    if (run.status === 'done') toast(`Run #${run.id} 已完成`, 'success')
    else toast(`Run #${run.id} 未完成，可在节点上重跑`, 'error')
    load()
  }
}

// Node-level changes: toast announcement / waiting_gate title prefix + system notification
function onNodeChanged(prev: { node_id: string; status: string }, next: any) {
  const rid = activeRun.value
  if (rid != null) nodePrevStatus.value[`${rid}:${next.node_id}`] = next.status
  const progressed = ['pending', 'running', 'waiting_gate'].includes(prev.status)
  if (next.status === 'done' && progressed) {
    toast(`Run #${rid}：${next.node_id} 已完成`, 'success')
  } else if (next.status === 'failed') {
    toast(`Run #${rid}：${next.node_id} 执行失败`, 'error')
  } else if (next.status === 'rejected') {
    toast(`Run #${rid}：${next.node_id} 已被驳回`, 'error')
  } else if (next.status === 'waiting_gate') {
    toast(`Run #${rid} 等待审批：${next.node_id} ${next.title || ''}`.trim(), 'warning')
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
    const { data: ns } = await api.get(`/runs/${rid}/nodes`, { _silent: true })
    nodes.value[rid] = ns || []
    for (const n of ns || []) nodePrevStatus.value[`${rid}:${n.node_id}`] = n.status
  } catch { /* silent: the next polling cycle covers it */ }
})

// Cross-page visibility of gate readiness: document.title prefix (minimal solution)
const waitingGate = computed(() => runs.value.some((r) => r.status === 'waiting_gate'))
const baseTitle = document.title
watch(waitingGate, () => {
  document.title = waitingGate.value ? `[待审批] ${baseTitle}` : baseTitle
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
  const n = new Notification(`Sentia · Run #${rid} 等待审批`, {
    body: `${node.node_id} ${node.title || ''} 已就绪，点击进入审批`,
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
    await api.post(`/runs/${run.id}/pause`)
    toast(`Run #${run.id} 已暂停，可随时恢复`, 'success')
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
    await api.post(`/runs/${run.id}/resume`)
    toast(`Run #${run.id} 已恢复，从断点继续`, 'success')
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
  return parts.length ? `模板 pin：${parts.join(' · ')}` : ''
}
const activePins = computed(() => pinsOf(activeRunRow.value))
const activeSpecPin = computed(() => activePins.value.spec?.version ?? null)
const activePinsTitle = computed(() => tplPinsTitle(activeRunRow.value) || undefined)

async function startRun() {
  if (!canWrite.value) return
  try {
    await api.post(`/features/${fid.value}/runs`, {})
    toast('workflow 已启动', 'success')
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
      await api.post(`/runs/${runId}/nodes/${node}/approve`, { comment: '确认' })
    } else {
      const value = await promptDialog('驳回意见（必填）', `驳回 ${node}`, '', true)
      if (value === null) return
      // §9.4 c: B4 rejection can target a shard (B4:SR{id} extended encoding); other targets keep plain node encoding
      const target = rejectTargets.value[node] || ''
      const srPick = rejectSRs.value[node] || 0
      const reject_target = target === 'B4' && srPick > 0 ? `B4:SR${srPick}` : target
      await api.post(`/runs/${runId}/nodes/${node}/reject`, { comment: value, reject_target })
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
  try { await api.post(`/runs/${runId}/nodes/${node}/rerun`); refreshAfterOp() }
  catch (e) { toast(errMsg(e), 'error') }
}

async function branch(runId: number, node: string) {
  if (!canWrite.value) return
  try {
    const { data } = await api.post(`/runs/${runId}/nodes/${node}/branch`)
    toast(`已分叉为 Run #${data.run_id}`, 'success')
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
    `当前状态「${featureStateName(cur)}」将推进为「${featureStateName(to)}」。状态只能向前推进，完成后无法回退。`,
    '推进功能状态？',
    { tone: 'danger', confirmText: '确认推进' },
  )
  if (!ok) return
  advancing.value = true
  try {
    await api.post(`/features/${fid.value}/advance`, { to })
    advanceTo.value = ''
    toast(`已推进到「${featureStateName(to)}」`, 'success')
    load()
  } catch (e) { toast(errMsg(e), 'error') }
  finally { advancing.value = false }
}

async function saveCaseResult(row: any) {
  if (!canTestCase.value) return
  try {
    await api.put(`/test-cases/${row.id}`, row)
    toast('已保存', 'success')
  } catch (e) { toast(errMsg(e), 'error') }
}

// Archive the release (danger confirm: locked read-only, irreversible)
async function archiveRelease(rel: any) {
  const ok = await confirmDialog(
    '归档后发布单将锁定为只读，不能再编辑或重发 Webhook。此操作不可撤销。',
    `归档发布单 ${rel.version}？`,
    { tone: 'danger', confirmText: '确认归档' },
  )
  if (!ok) return
  archiving.value = rel.id
  try {
    await api.post(`/releases/${rel.id}/archive`)
    toast(`发布单 ${rel.version} 已归档`, 'success')
    load()
  } catch (e) { toast(errMsg(e), 'error') }
  finally { archiving.value = null }
}

// ---------- PRD upload (A5: useLongTask adds the elapsed counter) ----------
const prdTask = useLongTask(async () => {
  const form = new FormData()
  const file = prdFile.value?.files?.[0]
  if (file) form.append('file', file)
  else if (prdUrl.value) form.append('url', prdUrl.value)
  else { toast('请选择文件或填写链接', 'warning'); return }
  const { data } = await api.post(`/features/${fid.value}/prd`, form)
  toast(`PRD 已解析（${data.chars} 字）`, 'success')
  prdDlg.value = false
  prdUrl.value = ''
  load()
}, { label: '解析 PRD' })

// ---------- Requirement entries ----------
function editReq(r: any) {
  if (!canWrite.value) return
  reqForm.value = { id: r.id, title: r.title, description: r.description, ambiguity: r.ambiguity }
  reqDlg.value = true
}
async function saveReq() {
  try {
    await api.put(`/requirements/${reqForm.value.id}`, reqForm.value)
    reqDlg.value = false
    load()
  } catch (e) { toast(errMsg(e), 'error') }
}
async function delReq(r: any) {
  if (!canWrite.value) return
  if (!(await confirmDialog(`删除需求条目 ${r.title}？`))) return
  try {
    await api.delete(`/requirements/${r.id}`)
    load()
  } catch (e) { toast(errMsg(e), 'error') }
}
async function editRepos(r: any) {
  if (!canWrite.value) return
  try {
    currentReq.value = r
    if (!allRepos.value.length) {
      const { data } = await api.get('/repos', { _skipProject: true })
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
    return { repo_id: id, repo_name: r?.name || '', reason: repoReason.value || '人工确认' }
  })
  try {
    await api.put(`/requirements/${currentReq.value.id}/repos`, repos)
    repoDlg.value = false
    toast('挂靠已保存', 'success')
    load()
  } catch (e) { toast(errMsg(e), 'error') }
}

// ---------- Link chain: project/sprint chips + iteration re-attach (§4.5) ----------
// Re-attach dropdown options: all iterations (_skipProject, exempt from the global switcher's filter; the feature may not be in the currently selected project)
async function ensureSprints() {
  if (sprints.value.length) return
  try {
    const { data } = await api.get('/sprints', { _skipProject: true, _silent: true })
    sprints.value = data || []
  } catch { /* silent: dropdown options retry on next load, don't break the detail page */ }
}

// Iteration re-attach: PUT /features/:id is a full update (project_id/title/description/iteration_id),
// so the complete feature body must be sent to keep other fields from being zeroed. Reuses the confirm pattern (reversible action + consequence note).
async function changeSprint() {
  if (!canWrite.value) return
  const to = sprintPick.value
  const name = to ? sprints.value.find((s) => s.id === to)?.name || `#${to}` : '（不挂迭代）'
  const ok = await confirmDialog(`将「${feature.value?.title}」的迭代改挂为「${name}」？`, '改挂迭代')
  if (!ok) {
    sprintPick.value = feature.value?.iteration_id || 0
    return
  }
  try {
    await api.put(`/features/${fid.value}`, { ...feature.value, iteration_id: to })
    toast('迭代已更新', 'success')
    load()
  } catch (e) {
    toast(errMsg(e), 'error')
    sprintPick.value = feature.value?.iteration_id || 0
  }
}

// ---------- Microservice declaration area (§9.2): declarations ∪ inference union display ----------
// Entry-level inference source: requirements[].repos (B2 requirement_repos)
const derivedRepos = computed(() => {
  const m = new Map<number, string>()
  for (const r of requirements.value) {
    for (const rr of r.repos || []) m.set(rr.repo_id, rr.repo_name)
  }
  return m
})
const derivedRepoIds = computed(() => new Set(derivedRepos.value.keys()))

function repoNameOf(id: number): string {
  // Prefer the current repo.name (renames take effect immediately); the B2 snapshot name is only a fallback for deleted repos
  return allRepos.value.find((r) => r.id === id)?.name || derivedRepos.value.get(id) || `#${id}`
}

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
    await api.put(`/features/${fid.value}/repos`, { repoIds: declarePick.value })
    declareDlg.value = false
    toast('微服务声明已保存', 'success')
    load()
  } catch (e) {
    toast(errMsg(e), 'error')
  } finally {
    declaring.value = false
  }
}

// ---------- System requirements tab (§9.3) ----------
// Default-split availability judged by whether the requirement entry (B2 requirement_repos) already has attachments
const hasRequirementRepos = computed(() => requirements.value.some((r) => (r.repos || []).length))

// Grouped by repo (backend return order preserved; no in-group sorting)
const sysreqGroups = computed(() => {
  const groups: { repoId: number; repoName: string; items: any[] }[] = []
  const idx = new Map<number, number>()
  for (const sr of sysreqs.value) {
    const rid = sr.repo_id || 0
    if (!idx.has(rid)) {
      idx.set(rid, groups.length)
      groups.push({ repoId: rid, repoName: sr.repo_name || repoNameOf(rid), items: [] })
    }
    groups[idx.get(rid)!].items.push(sr)
  }
  return groups
})

function reqAmbiguity(rid: number): string {
  return requirements.value.find((r) => r.id === rid)?.ambiguity || ''
}

function openSysreq(sr?: any) {
  if (!canWrite.value) return
  if (sr) {
    resetSysreqForm({
      id: sr.id,
      repo_id: sr.repo_id,
      requirement_id: sr.requirement_id || 0,
      title: sr.title,
      description: sr.description || '',
    })
  } else {
    resetSysreqForm({ repo_id: 0, requirement_id: 0, title: '', description: '' })
  }
  sysreqDlg.value = true
}

async function saveSysreq() {
  await runSysreqForm(async () => {
    sysreqSaving.value = true
    try {
      const body = {
        title: sysreqForm.title,
        description: sysreqForm.description,
        repo_id: sysreqForm.repo_id,
        requirement_id: sysreqForm.requirement_id || 0, // 0 = technical requirement with no matching entry
      }
      if (sysreqForm.id) await api.put(`/system-requirements/${sysreqForm.id}`, body)
      else await api.post(`/features/${fid.value}/system-requirements`, body)
      sysreqDlg.value = false
      toast('系统需求已保存', 'success')
      load()
    } catch (e) { toast(errMsg(e), 'error') }
    finally { sysreqSaving.value = false }
  })
}

async function delSysreq(sr: any) {
  if (!canWrite.value) return
  if (!(await confirmDialog(`删除系统需求「${sr.title}」？`, '删除系统需求'))) return
  try {
    await api.delete(`/system-requirements/${sr.id}`)
    toast('已删除', 'success')
    load()
  } catch (e) { toast(errMsg(e), 'error') }
}

// One-click default split (§9.3): requirement × repo expanded 1:1 to fill gaps, idempotent; has confirmation (generating entities is a write)
async function generateDefaults() {
  if (!canWrite.value || generating.value) return
  const ok = await confirmDialog(
    '将按「需求条目 × 微服务」1:1 展开补齐缺失的系统需求（幂等：已存在的组合不重复生成），生成后可继续编辑、拆分或改挂。',
    '一键默认拆分系统需求？',
  )
  if (!ok) return
  generating.value = true
  try {
    // Endpoint spelling follows the backend's actual route (the /generate-defaults subpath, not the spec's colon form)
    const { data } = await api.post(`/features/${fid.value}/system-requirements/generate-defaults`)
    toast(data?.created != null ? `已补齐 ${data.created} 条系统需求` : '已按默认规则拆分', 'success')
    load()
  } catch (e) { toast(errMsg(e), 'error') }
  finally { generating.value = false }
}

// ---------- spec / plan editing (§9.4: shard-era saves carry system_requirement_id) ----------
function editSpec() {
  if (!canWrite.value) return
  // The draft starts from the currently viewed version (group's newest / selected version)
  if (!editingSpec.value) specDraft.value = specView.value || artifacts.value.spec || ''
  editingSpec.value = !editingSpec.value
}
async function saveSpec() {
  try {
    const body: { content: string; system_requirement_id?: number } = { content: specDraft.value }
    if (specGroupSR.value > 0) body.system_requirement_id = specGroupSR.value // 0/omitted = legacy full group
    const { data } = await api.put(`/features/${fid.value}/spec`, body)
    toast(`Spec v${data.version} 已保存`, 'success')
    editingSpec.value = false
    load()
  } catch (e) { toast(errMsg(e), 'error') }
}
function viewSpecVersion() {
  const v = groupVersions.value.find((x) => x.version === specViewVer.value)
  if (v) specView.value = v.content
}
function editPlan() {
  if (!canWrite.value) return
  if (!editingPlan.value) planDraft.value = artifacts.value.plan || ''
  editingPlan.value = !editingPlan.value
}
async function savePlan() {
  try {
    const body: { content: string; system_requirement_id?: number } = { content: planDraft.value }
    if (planShardSR.value > 0) body.system_requirement_id = planShardSR.value // symmetric B5 shard (§9.4 g)
    const { data } = await api.put(`/features/${fid.value}/plan`, body)
    toast(`Plan v${data.version} 已保存`, 'success')
    editingPlan.value = false
    load()
  } catch (e) { toast(errMsg(e), 'error') }
}

// ---------- Releases ----------
function editRelease(rel: any) {
  if (!canWrite.value) return
  relForm.value = { ...rel }
  relDlg.value = true
}
async function saveRelease() {
  try {
    await api.put(`/releases/${relForm.value.id}`, relForm.value)
    relDlg.value = false
    toast('发布单已保存', 'success')
    load()
  } catch (e) { toast(errMsg(e), 'error') }
}

// ---------- Impact surface ----------
async function showImpact(type: string, id: number) {
  try {
    const { data } = await api.get('/graph/impact', { params: { entity_type: type, entity_id: id, depth: 2 } })
    impacts.value = data
    impactTitle.value = `${type}#${id}`
    impactDlg.value = true
  } catch (e) { toast(errMsg(e), 'error') }
}

// ---------- P1-7 / C3: ?run= deep-links to activeRun and scrolls to the Workflow card ----------
// Record pending before the page finishes loading; consume it once applyPage has data (the query may arrive before the data)
let pendingRunQuery = 0
watch(
  () => route.query.run,
  (q) => {
    const runId = Number(Array.isArray(q) ? q[0] : q)
    if (runId > 0) pendingRunQuery = runId
    consumePendingRun()
  },
  { immediate: true },
)

function consumePendingRun() {
  if (!pendingRunQuery) return
  if (!runs.value.some((r) => r.id === pendingRunQuery)) return // data not ready; retry after applyPage
  activeRun.value = pendingRunQuery
  pendingRunQuery = 0
  workflowCard.value?.scrollIntoView({ block: 'start', behavior: 'smooth' })
  router.replace({ query: {} })
}

// ---------- System requirement → spec group deep link (§9.4: ?tab=spec&sr=<system-requirement id>) ----------
// Entry via jumpEntity(router, 'spec', featureId, title, { sr }); same pattern as ?run=:
// the query may arrive before the data; record pending first, consume after applyPage (other query keys preserved).
let pendingSpecSR = 0
let pendingTab = ''
watch(
  () => [route.query.tab, route.query.sr],
  ([t, s]) => {
    const tq = Array.isArray(t) ? t[0] : t
    const sr = Number(Array.isArray(s) ? s[0] : s)
    pendingTab = typeof tq === 'string' ? tq : ''
    pendingSpecSR = sr > 0 ? sr : 0
    if (pageData.value) consumePendingSpec()
  },
  { immediate: true },
)
function consumePendingSpec() {
  if (!pageData.value) return
  if (pendingTab && tabs.some((x) => x.key === pendingTab)) tab.value = pendingTab
  if (pendingSpecSR > 0) {
    // Switch only if the group exists (when spec hasn't generated shards yet, land on the default group instead of stalling navigation)
    if (specGroups.value.some((g) => g.srId === pendingSpecSR)) specGroupSR.value = pendingSpecSR
    syncSpecView()
  }
  if (!pendingTab && !pendingSpecSR) return
  pendingTab = ''
  pendingSpecSR = 0
  const q = { ...route.query } as Record<string, any>
  delete q.tab
  delete q.sr
  router.replace({ query: q })
}
</script>
