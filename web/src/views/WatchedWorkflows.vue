<template>
  <div>
    <div class="flex flex-wrap items-end gap-2 mb-3">
      <div class="min-w-0">
        <h2 class="text-lg font-bold">{{ t('watched.title') }}</h2>
        <p class="text-xs text-base-content/50 mt-1">{{ t('watched.subtitle') }}</p>
      </div>
      <button class="btn btn-sm btn-ghost ml-auto" @click="refresh">{{ t('watched.refresh') }}</button>
    </div>

    <div v-if="loading" class="py-8 flex items-center justify-center gap-2" role="status">
      <span class="loading loading-spinner"></span><span class="text-sm text-base-content/50">{{ t('common.loading') }}</span>
    </div>
    <ErrorState v-else-if="error" :error="error" :title="t('watched.loadFailed')" @retry="reloadRuns" />
    <div v-else-if="!runs.length" class="alert alert-info text-sm">{{ t('watched.empty') }}</div>
    <div v-else class="grid md:grid-cols-12 md:cols-3 gap-3">
      <div class="card bg-base-100 shadow-sm">
        <div class="card-body p-3 gap-2">
          <button
            v-for="r in runs"
            :key="r.run_id"
            class="btn btn-sm btn-ghost justify-start text-left"
            :class="r.run_id === selectedId ? 'btn-active' : ''"
            :data-testid="`watched-run-${r.run_id}`"
            @click="selectRun(r.run_id)"
          >
            <span class="truncate">{{ r.feature_name || r.run_key }}</span>
            <span class="text-xs text-base-content/50">{{ r.status }}</span>
          </button>
        </div>
      </div>

      <div class="md:col-span-2 card bg-base-100 shadow-sm" v-if="detail">
        <div class="card-body p-4">
          <div class="flex items-center justify-between flex-wrap gap-2">
            <h3 class="font-bold">{{ detail.run.feature_name || detail.run.run_key }}</h3>
            <span class="badge badge-sm badge-outline">{{ detail.run.status }}</span>
          </div>
          <p class="text-xs text-base-content/50">
            {{ t('watched.currentNode') }}：{{ detail.run.current_node }} · {{ detail.run.updated_at }}
          </p>

          <!-- Followers: participants add/remove; followers only see the list -->
          <div class="mt-3" data-testid="watched-followers">
            <p class="text-xs font-semibold text-base-content/60 mb-1">{{ t('watched.followers') }}</p>
            <div class="flex flex-wrap gap-2">
              <span v-for="w in detail.watchers" :key="w.user_id" class="badge badge-sm badge-ghost gap-2">
                {{ w.user_name }}
                <button
                  v-if="detail.permissions.can_manage_watchers"
                  class="link link-error"
                  :aria-label="t('watched.remove')"
                  :data-testid="`watched-remove-${w.user_id}`"
                  @click="removeWatcher(w.user_id)"
                >×</button>
              </span>
              <span v-if="!detail.watchers.length" class="text-xs text-base-content/50">{{ t('watched.noFollowers') }}</span>
            </div>
            <div v-if="detail.permissions.can_manage_watchers" class="flex gap-2 mt-2">
              <select v-model="candidateId" class="select select-bordered select-sm w-48" :aria-label="t('watched.followers')">
                <option :value="0">{{ t('watched.pickUser') }}</option>
                <option v-for="c in candidates" :key="c.user_id" :value="c.user_id">{{ c.user_name }}</option>
              </select>
              <button class="btn btn-sm btn-primary btn-outline min-h-10" data-testid="watched-add" @click="addWatcher">{{ t('watched.add') }}</button>
            </div>
          </div>

          <!-- Node details: a follower can comment where the thread is open -->
          <div class="mt-3">
            <p class="text-xs font-semibold text-base-content/60 mb-1">{{ t('watched.nodes') }}</p>
            <div
              v-for="n in detail.nodes"
              :key="n.node_id"
              class="flex items-center gap-2 py-1 border-b border-base-200 last:border-0 text-sm flex-wrap"
            >
              <span class="badge badge-xs badge-outline">{{ n.node_id }}</span>
              <span class="truncate">{{ n.title }}</span>
              <span class="text-xs text-base-content/50">{{ n.status }}</span>
              <button
                v-if="n.can_comment"
                class="btn btn-xs btn-ghost ml-auto"
                :data-testid="`watched-node-${n.node_id}`"
                @click="selectNode(n.node_id)"
              >{{ t('watched.comment') }}</button>
            </div>
          </div>

          <div v-if="selectedNode" class="mt-3" data-testid="watched-comments">
            <p class="text-xs font-semibold text-base-content/60 mb-1">{{ t('watched.comments') }} · {{ selectedNode }}</p>
            <div v-for="c in comments" :key="c.id" class="text-sm py-1 border-b border-base-200">
              <span class="font-medium">{{ c.author }}</span>：{{ c.body }}
            </div>
            <p v-if="!comments.length" class="text-xs text-base-content/50">{{ t('watched.noComments') }}</p>
            <div class="flex gap-2 mt-2">
              <input v-model="commentBody" class="input input-bordered input-sm flex-1" :aria-label="t('watched.comment')" />
              <button class="btn btn-sm btn-primary" data-testid="watched-post" @click="postComment">{{ t('watched.post') }}</button>
            </div>
          </div>

          <div class="mt-3">
            <p class="text-xs font-semibold text-base-content/60 mb-1">{{ t('watched.changes') }}</p>
            <div v-for="e in detail.events" :key="e.id" class="text-xs py-1 border-b border-base-200 last:border-0 flex gap-2 flex-wrap">
              <span class="text-base-content/50">{{ e.ts }}</span>
              <span class="badge badge-xs badge-ghost">{{ e.action }}</span>
              <span>{{ e.user_name }}</span>
              <span class="text-base-content/60">{{ e.detail }}</span>
            </div>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
// WatchedWorkflows: read-only change feed for workflow followers. Followers can
// comment on node details; participants also manage the follower list.
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, errMsg } from '../api/http'
import { useAsyncPage } from '../ui/useAsyncPage'
import { toast } from '../ui/feedback'
import ErrorState from '../ui/ErrorState.vue'

const { t } = useI18n()
const { data, loading, error, reload: reloadRuns } = useAsyncPage(async () => {
  const { data } = await api.get('/watch/runs', { _silent: true })
  return data || []
})
const runs = computed<any[]>(() => (data.value as any[]) || [])
const detail = ref<any>(null)
const selectedId = ref(0)
const candidates = ref<any[]>([])
const candidateId = ref(0)
const selectedNode = ref('')
const comments = ref<any[]>([])
const commentBody = ref('')

// useAsyncPage reloads on mount; deriving the list from `data` avoids a race
// between that reload and the initial run selection.
watch(runs, (list) => {
  if (!list.length) return
  const deep = Number(new URLSearchParams(window.location.search).get('run') || 0)
  const first = deep && list.some((r) => r.run_id === deep) ? deep : list[0].run_id
  if (first && first !== selectedId.value) selectRun(first)
}, { immediate: true })

async function refresh() {
  await reloadRuns()
  if (selectedId.value) await selectRun(selectedId.value)
}

async function selectRun(id: number) {
  selectedId.value = id
  selectedNode.value = ''
  comments.value = []
  try {
    const { data } = await api.get(`/watch/runs/${id}`, { _silent: true })
    detail.value = data
    if (data?.permissions?.can_manage_watchers) {
      const res = await api.get(`/watch/runs/${id}/candidates`, { _silent: true })
      candidates.value = res.data || []
    } else {
      candidates.value = []
    }
  } catch (e) {
    toast(errMsg(e), 'error')
  }
}

async function addWatcher() {
  if (!candidateId.value || !selectedId.value) return
  try {
    await api.post(`/watch/runs/${selectedId.value}/watchers`, { user_id: candidateId.value })
    candidateId.value = 0
    await selectRun(selectedId.value)
  } catch (e) {
    toast(errMsg(e), 'error')
  }
}

async function removeWatcher(uid: number) {
  try {
    await api.delete(`/watch/runs/${selectedId.value}/watchers/${uid}`)
    await selectRun(selectedId.value)
  } catch (e) {
    toast(errMsg(e), 'error')
  }
}

async function selectNode(node: string) {
  selectedNode.value = node
  try {
    const { data } = await api.get(`/watch/runs/${selectedId.value}/nodes/${node}/comments`, { _silent: true })
    comments.value = data || []
  } catch (e) {
    toast(errMsg(e), 'error')
  }
}

async function postComment() {
  const body = commentBody.value.trim()
  if (!body || !selectedNode.value) return
  try {
    await api.post(`/watch/runs/${selectedId.value}/nodes/${selectedNode.value}/comments`, { body })
    commentBody.value = ''
    await selectNode(selectedNode.value)
  } catch (e) {
    toast(errMsg(e), 'error')
  }
}
</script>
