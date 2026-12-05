<template>
  <section class="card bg-base-100 shadow-sm">
    <div class="card-body p-4 gap-4">
      <div>
        <h1 class="text-base font-semibold">{{ t('docParser.title') }}</h1>
        <p class="text-xs text-base-content/50">{{ t('docParser.subtitle') }}</p>
        <p class="text-xs text-warning">{{ t('docParser.engineHint') }}</p>
      </div>

      <div v-if="loading" class="skeleton h-48 w-full"></div>
      <div v-else-if="error" class="alert alert-error text-sm">{{ error }}</div>
      <template v-else>
        <form class="flex flex-col gap-4" @submit.prevent="save">
          <div class="overflow-x-auto">
            <table class="table table-sm">
              <thead>
                <tr>
                  <th>{{ t('docParser.format') }}</th>
                  <th>{{ t('docParser.engine') }}</th>
                  <th>{{ t('docParser.imageReading') }}</th>
                  <th>{{ t('docParser.visionModel') }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="row in formatRows" :key="row.name">
                  <td class="font-medium">{{ row.name }}</td>
                  <td>
                    <select
                      v-model="draft.config.formats[row.name].engine"
                      class="select select-bordered select-xs w-full"
                      :aria-label="t('docParser.engineAria', { format: row.name })"
                      :disabled="!isAdmin || saving"
                    >
                      <option v-for="e in row.engines" :key="e.id" :value="e.id">{{ engineLabel(e.id, e.name) }}</option>
                    </select>
                  </td>
                  <td>
                    <input
                      v-model="draft.config.formats[row.name].image_read"
                      type="checkbox"
                      class="checkbox checkbox-xs"
                      :aria-label="t('docParser.imageReadingAria', { format: row.name })"
                      :disabled="!isAdmin || saving"
                    />
                  </td>
                  <td>
                    <select
                      v-model="draft.config.formats[row.name].vision_provider_id"
                      class="select select-bordered select-xs w-full"
                      :aria-label="t('docParser.visionModelAria', { format: row.name })"
                      :disabled="!isAdmin || saving || !draft.config.formats[row.name].image_read"
                    >
                      <option value="">{{ t('docParser.defaultModel') }}</option>
                      <option v-for="m in visionModels" :key="m.id" :value="m.id">{{ m.name }}</option>
                    </select>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>

          <div>
            <h2 class="text-sm font-semibold">{{ t('docParser.modelsTitle') }}</h2>
            <p class="text-xs text-base-content/50">{{ t('docParser.modelsHint') }}</p>
            <div class="flex flex-col gap-1 mt-2">
              <label v-for="m in draft.models" :key="m.id" class="flex items-center gap-2 text-sm">
                <input
                  v-model="visionOverrides[m.id]"
                  type="checkbox"
                  class="checkbox checkbox-xs"
                  :aria-label="t('docParser.visionOverrideAria', { model: m.name })"
                  :disabled="!isAdmin || saving"
                  @change="syncOverrides"
                />
                <span class="font-mono">{{ m.name }}</span>
                <span v-if="m.vision_detected" class="badge badge-success badge-xs">{{ t('docParser.detected') }}</span>
                <span v-if="m.vision_override" class="badge badge-ghost badge-xs">{{ t('docParser.manual') }}</span>
              </label>
              <p v-if="!draft.models.length" class="text-xs text-base-content/40">{{ t('docParser.noModels') }}</p>
            </div>
          </div>

          <div class="flex items-center gap-2">
            <button v-if="isAdmin" type="submit" class="btn btn-primary btn-sm" :disabled="!isDirty || saving">
              {{ saving ? t('docParser.saving') : t('docParser.save') }}
            </button>
            <button v-if="isDirty" type="button" class="btn btn-ghost btn-sm" :disabled="saving" @click="load">
              {{ t('docParser.discard') }}
            </button>
          </div>
        </form>
      </template>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  getParserConfig,
  putParserConfig,
  type ParserConfigPayload,
} from '../../api/parserConfig'
import { errMsg } from '../../api/http'
import { toast } from '../../ui/feedback'
import { useAuth } from '../../stores/auth'

const { t } = useI18n()
const auth = useAuth()
const isAdmin = computed(() => !!auth.user?.is_admin)
const loading = ref(true)
const saving = ref(false)
const error = ref('')
const draft = reactive<ParserConfigPayload>({
  config: { version: 1, formats: {}, fallback: [], vision_models: {} },
  models: [],
  engines: [],
})
const visionOverrides = reactive<Record<string, boolean>>({})

const formatRows = computed(() =>
  Object.keys(draft.config.formats).sort().map((name) => ({
    name,
    engines: draft.engines.filter((e) => e.formats.includes(name)),
  })),
)
const visionModels = computed(() => draft.models.filter((m) => m.vision))
const visionModelIds = computed(() => new Set(visionModels.value.map((m) => m.id)))

function engineLabel(id: string, fallback: string): string {
  const key = `docParser.engineName.${id}`
  return t(key, fallback) as string
}

function apply(payload: ParserConfigPayload) {
  draft.config = payload.config
  draft.models = payload.models
  draft.engines = payload.engines
  for (const key of Object.keys(visionOverrides)) delete visionOverrides[key]
  for (const m of payload.models) visionOverrides[m.id] = m.vision
  // touch the saved snapshot: `dirty` above compares against the loaded model view
  draft.models = payload.models.map((m) => ({ ...m }))
}

async function load() {
  loading.value = true
  error.value = ''
  try {
    apply(await getParserConfig())
    saved.value = JSON.stringify(snapshot())
  } catch (e) {
    error.value = errMsg(e)
  } finally {
    loading.value = false
  }
}

function snapshot() {
  return {
    config: JSON.parse(JSON.stringify(draft.config)),
    models: draft.models.map((m) => ({ ...m })),
  }
}

const saved = ref('')
const isDirty = computed(() => JSON.stringify(snapshot()) !== saved.value)

function syncOverrides() {
  const overrides: Record<string, boolean> = {}
  for (const m of draft.models) {
    const value = visionOverrides[m.id]
    if (value === undefined || value === m.vision_detected) continue
    overrides[m.id] = value
    m.vision_override = true
    m.vision = value
  }
  draft.config.vision_models = overrides
  for (const fc of Object.values(draft.config.formats)) {
    if (fc.vision_provider_id && !visionModelIds.value.has(fc.vision_provider_id)) fc.vision_provider_id = ''
  }
}

async function save() {
  if (!isAdmin.value || saving.value || !isDirty.value) return
  saving.value = true
  try {
    await putParserConfig({
      config: draft.config,
      models: draft.models,
      engines: draft.engines,
    })
    toast(t('docParser.saved'), 'success')
    await load()
  } catch (e) {
    toast(errMsg(e), 'error')
  } finally {
    saving.value = false
  }
}

onMounted(load)
</script>
