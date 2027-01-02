<template>
  <div class="rounded-box border border-base-200 p-3 flex flex-col gap-3" data-testid="kb-remote-panel">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <h3 class="text-sm font-semibold">{{ t('kb.config.remote.title') }}</h3>
      <span class="badge badge-ghost badge-xs">{{ t('kb.config.remote.globalScope') }}</span>
    </div>
    <p class="text-xs text-base-content/50">{{ t('kb.config.remote.subtitle') }}</p>

    <div class="grid gap-3 md:grid-cols-12 md:cols-2">
      <!-- Remote embedding: engine.Options.RemoteEmbedders + CurrentEmbedder -->
      <div class="rounded-box border border-base-200 p-3 flex flex-col gap-2" data-testid="kb-remote-embed">
        <label class="flex items-center gap-2 cursor-pointer">
          <input
            v-model="form.embed.enabled"
            type="checkbox"
            class="checkbox checkbox-sm"
            data-testid="kb-remote-embed-enabled"
            :disabled="!remoteCanSave"
          />
          <span class="text-sm font-semibold">{{ t('kb.config.remote.embedTitle') }}</span>
        </label>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('kb.config.remote.baseUrl') }}</legend>
          <input v-model.trim="form.embed.base_url" class="input input-bordered input-xs w-full" type="url"
                 :placeholder="t('kb.config.remote.baseUrlPlaceholder')" data-testid="kb-remote-embed-base-url"
                 :disabled="!remoteCanSave" />
          <p class="text-xs text-base-content/40 mt-1">{{ t('kb.config.remote.baseUrlHint') }}</p>
        </fieldset>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('kb.config.remote.apiKey') }}</legend>
          <input v-model="embedKey" class="input input-bordered input-xs w-full" type="password" autocomplete="off"
                 :placeholder="form.embed.api_key_set ? t('kb.config.remote.apiKeyKeep') : t('kb.config.remote.apiKeyPlaceholder')"
                 data-testid="kb-remote-embed-key" :disabled="!remoteCanSave"
                 @input="embedKeyTouched = true" />
          <div class="flex items-center gap-2 mt-1">
            <span v-if="form.embed.api_key_set" class="badge badge-success badge-xs">{{ t('kb.config.remote.apiKeySet') }}</span>
            <span v-else class="badge badge-ghost badge-xs">{{ t('kb.config.remote.apiKeyUnset') }}</span>
            <button v-if="form.embed.api_key_set" class="btn btn-ghost btn-xs" data-testid="kb-remote-embed-key-clear"
                    :disabled="!remoteCanSave" @click="clearKey('embed')">{{ t('kb.config.remote.apiKeyClear') }}</button>
          </div>
        </fieldset>
        <div class="grid grid-cols-12 cols-1 sm:cols-2 gap-2">
          <fieldset class="fieldset">
            <legend class="fieldset-legend">{{ t('kb.config.remote.model') }}</legend>
            <input v-model.trim="form.embed.model" class="input input-bordered input-xs w-full"
                   data-testid="kb-remote-embed-model" :disabled="!remoteCanSave" />
          </fieldset>
          <fieldset class="fieldset">
            <legend class="fieldset-legend">{{ t('kb.config.remote.dim') }}</legend>
            <input v-model.number="form.embed.dim" class="input input-bordered input-xs w-full" type="number" min="1"
                   data-testid="kb-remote-embed-dim" :disabled="!remoteCanSave" />
          </fieldset>
          <fieldset class="fieldset">
            <legend class="fieldset-legend">{{ t('kb.config.remote.domain') }}</legend>
            <input v-model.trim="form.embed.domain" class="input input-bordered input-xs w-full"
                   data-testid="kb-remote-embed-domain" :disabled="!remoteCanSave" />
          </fieldset>
          <fieldset class="fieldset">
            <legend class="fieldset-legend">{{ t('kb.config.remote.dialect') }}</legend>
            <select v-model="form.embed.dialect" class="select select-bordered select-xs w-full"
                    data-testid="kb-remote-embed-dialect" :disabled="!remoteCanSave">
              <option v-for="d in embedDialects" :key="d" :value="d">{{ d }}</option>
            </select>
          </fieldset>
          <fieldset class="fieldset">
            <legend class="fieldset-legend">{{ t('kb.config.remote.queryPrefix') }}</legend>
            <input v-model="form.embed.query_prefix" class="input input-bordered input-xs w-full"
                   data-testid="kb-remote-embed-query-prefix" :disabled="!remoteCanSave" />
          </fieldset>
          <fieldset class="fieldset">
            <legend class="fieldset-legend">{{ t('kb.config.remote.documentPrefix') }}</legend>
            <input v-model="form.embed.document_prefix" class="input input-bordered input-xs w-full"
                   data-testid="kb-remote-embed-document-prefix" :disabled="!remoteCanSave" />
          </fieldset>
          <fieldset class="fieldset">
            <legend class="fieldset-legend">{{ t('kb.config.remote.maxTokens') }}</legend>
            <input v-model.number="form.embed.max_tokens" class="input input-bordered input-xs w-full" type="number" min="0"
                   data-testid="kb-remote-embed-max-tokens" :disabled="!remoteCanSave" />
          </fieldset>
          <fieldset class="fieldset">
            <legend class="fieldset-legend">{{ t('kb.config.remote.timeout') }}</legend>
            <input v-model.number="form.embed.timeout_seconds" class="input input-bordered input-xs w-full" type="number" min="1" max="600"
                   data-testid="kb-remote-embed-timeout" :disabled="!remoteCanSave" />
          </fieldset>
        </div>
        <button class="btn btn-outline btn-xs self-start" data-testid="kb-remote-embed-probe"
                :disabled="!remoteCanSave || !form.embed.enabled || busy || dirty"
                @click="probe('embed')">
          <span v-if="probing === 'embed'" class="loading loading-spinner loading-xs"></span>
          {{ probing === 'embed' ? t('kb.config.remote.probing') : t('kb.config.remote.probe') }}
        </button>
        <p v-if="probeResult.embed" class="text-xs" :class="probeResult.embed.ok ? 'text-success' : 'text-error'"
           data-testid="kb-remote-embed-probe-result">{{ probeResult.embed.text }}</p>
      </div>

      <!-- Remote rerank: host-injected QueryOptions.Rerank* fields -->
      <div class="rounded-box border border-base-200 p-3 flex flex-col gap-2" data-testid="kb-remote-rerank">
        <label class="flex items-center gap-2 cursor-pointer">
          <input v-model="form.rerank.enabled" type="checkbox" class="checkbox checkbox-sm"
                 data-testid="kb-remote-rerank-enabled" :disabled="!remoteCanSave" />
          <span class="text-sm font-semibold">{{ t('kb.config.remote.rerankTitle') }}</span>
        </label>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('kb.config.remote.baseUrl') }}</legend>
          <input v-model.trim="form.rerank.base_url" class="input input-bordered input-xs w-full" type="url"
                 :placeholder="t('kb.config.remote.baseUrlPlaceholder')" data-testid="kb-remote-rerank-base-url"
                 :disabled="!remoteCanSave" />
          <p class="text-xs text-base-content/40 mt-1">{{ t('kb.config.remote.rerankBaseUrlHint') }}</p>
        </fieldset>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('kb.config.remote.apiKey') }}</legend>
          <input v-model="rerankKey" class="input input-bordered input-xs w-full" type="password" autocomplete="off"
                 :placeholder="form.rerank.api_key_set ? t('kb.config.remote.apiKeyKeep') : t('kb.config.remote.apiKeyPlaceholder')"
                 data-testid="kb-remote-rerank-key" :disabled="!remoteCanSave"
                 @input="rerankKeyTouched = true" />
          <div class="flex items-center gap-2 mt-1">
            <span v-if="form.rerank.api_key_set" class="badge badge-success badge-xs">{{ t('kb.config.remote.apiKeySet') }}</span>
            <span v-else class="badge badge-ghost badge-xs">{{ t('kb.config.remote.apiKeyUnset') }}</span>
            <button v-if="form.rerank.api_key_set" class="btn btn-ghost btn-xs" data-testid="kb-remote-rerank-key-clear"
                    :disabled="!remoteCanSave" @click="clearKey('rerank')">{{ t('kb.config.remote.apiKeyClear') }}</button>
          </div>
        </fieldset>
        <div class="grid grid-cols-12 cols-1 sm:cols-2 gap-2">
          <fieldset class="fieldset">
            <legend class="fieldset-legend">{{ t('kb.config.remote.model') }}</legend>
            <input v-model.trim="form.rerank.model" class="input input-bordered input-xs w-full"
                   data-testid="kb-remote-rerank-model" :disabled="!remoteCanSave" />
          </fieldset>
          <fieldset class="fieldset">
            <legend class="fieldset-legend">{{ t('kb.config.remote.dialect') }}</legend>
            <select v-model="form.rerank.dialect" class="select select-bordered select-xs w-full"
                    data-testid="kb-remote-rerank-dialect" :disabled="!remoteCanSave">
              <option v-for="d in rerankDialects" :key="d" :value="d">{{ d }}</option>
            </select>
          </fieldset>
          <fieldset class="fieldset">
            <legend class="fieldset-legend">{{ t('kb.config.remote.timeout') }}</legend>
            <input v-model.number="form.rerank.timeout_seconds" class="input input-bordered input-xs w-full" type="number" min="1" max="600"
                   data-testid="kb-remote-rerank-timeout" :disabled="!remoteCanSave" />
          </fieldset>
        </div>
        <button class="btn btn-outline btn-xs self-start" data-testid="kb-remote-rerank-probe"
                :disabled="!remoteCanSave || !form.rerank.enabled || busy || dirty"
                @click="probe('rerank')">
          <span v-if="probing === 'rerank'" class="loading loading-spinner loading-xs"></span>
          {{ probing === 'rerank' ? t('kb.config.remote.probing') : t('kb.config.remote.probe') }}
        </button>
        <p v-if="probeResult.rerank" class="text-xs" :class="probeResult.rerank.ok ? 'text-success' : 'text-error'"
           data-testid="kb-remote-rerank-probe-result">{{ probeResult.rerank.text }}</p>
      </div>
    </div>

    <div class="flex flex-wrap items-center gap-2">
      <DeniedButton class="btn btn-primary btn-sm" data-testid="kb-remote-save"
                    :denied="!remoteCanSave" :denied-reason="t('kb.config.remote.adminOnly')"
                    :disabled="remoteCanSave && (!dirty || busy)" @click="save">
        <span v-if="busy" class="loading loading-spinner loading-xs"></span>
        {{ busy ? t('kb.config.remote.saving') : t('kb.config.remote.save') }}
      </DeniedButton>
      <DeniedButton class="btn btn-outline btn-sm" data-testid="kb-remote-apply"
                    :denied="!canApply" :denied-reason="applyDeniedText"
                    :disabled="canApply && busy" @click="applyToProject">
        {{ t('kb.config.remote.apply') }}
      </DeniedButton>
      <span v-if="dirty" class="text-xs text-warning" data-testid="kb-remote-dirty">{{ t('kb.config.remote.unsaved') }}</span>
    </div>
    <p class="text-xs text-base-content/50" data-testid="kb-remote-activation-hint">{{ t('kb.config.remote.activationHint') }}</p>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  getKBRemoteModels, putKBRemoteModels, probeKBRemoteModel, setKBConfigOverrides,
  type KBRemoteEmbedConfig, type KBRemoteModelsView, type KBRemoteRerankConfig,
} from '../../api/kb'
import { errMsg } from '../../api/http'
import { useAuth } from '../../stores/auth'
import { useProject } from '../../stores/project'
import { rbacDeniedText } from '../labels'
import { toast } from '../feedback'
import DeniedButton from '../DeniedButton.vue'

const { t } = useI18n()
const auth = useAuth()
const project = useProject()

type Kind = 'embed' | 'rerank'
type RemoteForm = { embed: KBRemoteEmbedConfig; rerank: KBRemoteRerankConfig }

const emptyEmbed = (): KBRemoteEmbedConfig => ({
  enabled: false, base_url: '', model: '', dim: 1024, domain: 'v1', dialect: 'openai',
  query_prefix: '', document_prefix: '', max_tokens: 0, timeout_seconds: 30, api_key_set: false,
})
const emptyRerank = (): KBRemoteRerankConfig => ({
  enabled: false, base_url: '', model: '', dialect: 'cohere_v1', timeout_seconds: 15, api_key_set: false,
})
const emptyView = (): KBRemoteModelsView => ({
  embed: emptyEmbed(), rerank: emptyRerank(),
  embed_dialects: ['openai', 'tei', 'infinity', 'ollama'],
  rerank_dialects: ['cohere_v1', 'cohere_v2', 'tei', 'infinity'],
})

// Normalize an unexpected payload shape to the empty view so a failed or
// partial API answer never leaves the form undefined.
function normalize(data: unknown): KBRemoteModelsView {
  const d = (data || {}) as Record<string, any>
  const base = emptyView()
  const embed = (d.embed && typeof d.embed === 'object' ? d.embed : {}) as Record<string, any>
  const rerank = (d.rerank && typeof d.rerank === 'object' ? d.rerank : {}) as Record<string, any>
  const str = (v: unknown, fallback = '') => (typeof v === 'string' ? v : fallback)
  const num = (v: unknown, fallback = 0) => (typeof v === 'number' && Number.isFinite(v) ? v : fallback)
  return {
    embed: {
      enabled: embed.enabled === true,
      base_url: str(embed.base_url), model: str(embed.model),
      dim: num(embed.dim, base.embed.dim), domain: str(embed.domain, base.embed.domain),
      dialect: str(embed.dialect, base.embed.dialect),
      query_prefix: str(embed.query_prefix), document_prefix: str(embed.document_prefix),
      max_tokens: num(embed.max_tokens), timeout_seconds: num(embed.timeout_seconds, base.embed.timeout_seconds),
      api_key_set: embed.api_key_set === true,
    },
    rerank: {
      enabled: rerank.enabled === true,
      base_url: str(rerank.base_url), model: str(rerank.model),
      dialect: str(rerank.dialect, base.rerank.dialect),
      timeout_seconds: num(rerank.timeout_seconds, base.rerank.timeout_seconds),
      api_key_set: rerank.api_key_set === true,
    },
    embed_dialects: Array.isArray(d.embed_dialects) && d.embed_dialects.length ? d.embed_dialects.map(String) : base.embed_dialects,
    rerank_dialects: Array.isArray(d.rerank_dialects) && d.rerank_dialects.length ? d.rerank_dialects.map(String) : base.rerank_dialects,
  }
}

const view = ref<KBRemoteModelsView>(emptyView())
const form = reactive<RemoteForm>({ embed: emptyEmbed(), rerank: emptyRerank() })
const baseline = ref('')
const embedKey = ref('')
const rerankKey = ref('')
const embedKeyTouched = ref(false)
const rerankKeyTouched = ref(false)
const embedDialects = computed(() => view.value.embed_dialects)
const rerankDialects = computed(() => view.value.rerank_dialects)
const busy = ref(false)
const probing = ref<Kind | ''>('')
const probeResult = reactive<Record<Kind, { ok: boolean; text: string } | null>>({ embed: null, rerank: null })

const remoteCanSave = computed(() =>
  !!auth.user?.is_admin ||
  (auth.grantedActions || []).some((a) => a === 'org:write' || a === 'matrix:write'),
)
const canApply = computed(() => project.projectId > 0 && auth.can('kb:write'))
const applyDeniedText = computed(() =>
  !project.projectId ? t('kb.config.modelsRerankNeedProject') : rbacDeniedText(['kb:write']),
)
const dirty = computed(() => JSON.stringify(form) !== baseline.value || embedKeyTouched.value || rerankKeyTouched.value)

function applyView(next: KBRemoteModelsView) {
  view.value = next
  Object.assign(form.embed, next.embed)
  Object.assign(form.rerank, next.rerank)
  embedKey.value = ''
  rerankKey.value = ''
  embedKeyTouched.value = false
  rerankKeyTouched.value = false
  baseline.value = JSON.stringify(form)
}

function clearKey(kind: Kind) {
  if (kind === 'embed') {
    embedKey.value = ''
    embedKeyTouched.value = true
  } else {
    rerankKey.value = ''
    rerankKeyTouched.value = true
  }
}

async function load() {
  try {
    const { data } = await getKBRemoteModels()
    applyView(normalize(data))
  } catch {
    // Interceptor already toasted. Keep the empty form so the panel stays usable.
  }
}

async function save() {
  if (!remoteCanSave.value || !dirty.value || busy.value) return
  busy.value = true
  try {
    const payload = {
      embed: { ...form.embed },
      rerank: { ...form.rerank },
      ...(embedKeyTouched.value ? { embed_api_key: embedKey.value.trim() } : {}),
      ...(rerankKeyTouched.value ? { rerank_api_key: rerankKey.value.trim() } : {}),
    }
    const { data } = await putKBRemoteModels(payload)
    applyView(normalize(data))
    probeResult.embed = null
    probeResult.rerank = null
    toast(t('kb.config.remote.saved'), 'success')
  } catch {
    // Interceptor already toasted; keep the draft so the user can retry.
  } finally {
    busy.value = false
  }
}

async function probe(kind: Kind) {
  if (busy.value || probing.value || dirty.value) return
  probing.value = kind
  probeResult[kind] = null
  try {
    const { data } = await probeKBRemoteModel(kind)
    const detail = kind === 'embed'
      ? t('kb.config.remote.probeEmbedOk', { dim: data.dim, ms: data.latency_ms })
      : t('kb.config.remote.probeRerankOk', { samples: data.samples, ms: data.latency_ms })
    probeResult[kind] = { ok: true, text: detail }
  } catch (e: any) {
    probeResult[kind] = { ok: false, text: errMsg(e) || t('kb.config.remote.probeFailed') }
  } finally {
    probing.value = ''
  }
}

// Activate the selected remote components for the current project. The catalog
// settings stay the single switch; this is a convenience write of overrides.
async function applyToProject() {
  if (!canApply.value || busy.value) return
  const values: Record<string, string> = {}
  if (form.embed.enabled && form.embed.model) {
    values.embedder = 'remote'
    values.embed_model = form.embed.model
  }
  if (form.rerank.enabled && form.rerank.model) {
    values.rerank_enabled = 'on'
    values.rerank_type = 'cross_encoder'
    values.rerank_model = form.rerank.model
  }
  if (!Object.keys(values).length) return
  busy.value = true
  try {
    await setKBConfigOverrides(project.projectId, values)
    toast(t('kb.config.remote.applied'), 'success')
  } catch {
    // Interceptor already toasted.
  } finally {
    busy.value = false
  }
}

onMounted(load)
</script>
