<template>
  <div>
    <div class="flex justify-end mb-3">
      <DeniedButton
        class="btn btn-primary btn-sm"
        data-testid="templates-create"
        :denied="!canWrite"
        :denied-reason="deniedText"
        @click="openCreate"
      >{{ t('tpl.create') }}</DeniedButton>
    </div>

    <!-- Generation strategy (template-mgmt spec 2026-11-20 §2): spec/plan superpowers
         toggles. Writers get a switch; read-only visitors get a state capsule (never a
         disabled control — it stays keyboard/screen-reader meaningful). -->
    <div
      v-if="canWrite || engines.spec || engines.plan"
      class="rounded-lg border border-base-200 p-3 mb-3"
      :data-testid="'tpl-strategy'"
    >
      <p class="text-xs font-medium text-base-content/60 mb-2">{{ t('tpl.superTitle') }}</p>
      <div class="space-y-2">
        <div v-for="k in routableKinds" :key="k" class="flex items-center gap-3">
          <template v-if="canWrite">
            <input
              :id="`super-${k}`"
              :data-testid="`templates-super-toggle-${k}`"
              type="checkbox"
              role="switch"
              class="toggle"
              :checked="engines[k] === 'superpowers'"
              :aria-label="t('tpl.superAria', { kind: tplKindName(k) })"
              @change="toggleEngine(k as 'spec' | 'plan')"
            />
            <label :for="`super-${k}`" class="text-sm">{{ t('tpl.superLabel', { kind: tplKindName(k) }) }}</label>
          </template>
          <template v-else>
            <span
              :data-testid="`templates-super-state-${k}`"
              class="badge badge-ghost badge-sm"
              :title="t('tpl.superReadOnly')"
            >{{ engines[k] === 'superpowers' ? t('tpl.superStateOn') : t('tpl.superStateOff') }}</span>
            <span class="text-sm text-base-content/60">{{ t('tpl.superLabel', { kind: tplKindName(k) }) }}</span>
          </template>
          <p class="text-xs text-base-content/40 hidden sm:block">
            {{ engines[k] === 'superpowers' ? t('tpl.superOnHint') : t('tpl.superOffHint') }}
          </p>
        </div>
      </div>
    </div>

    <!-- Kind filter (microservice-filter precedent: horizontal category = a filter,
         top-right). Kind options come from the template kinds themselves. -->
    <div class="flex justify-end mb-3">
      <select
        v-model="kindFilter"
        data-testid="templates-kind-filter"
        class="select select-bordered select-sm w-44"
        :aria-label="t('tpl.kindFilterAria')"
      >
        <option value="">{{ t('tpl.kindFilterAll') }}</option>
        <option v-for="k in kindOptions" :key="k" :value="k">{{ tplKindName(k) }}</option>
      </select>
    </div>

    <!-- Fallback banner: visible when a routable kind's engine is ON (informational —
         the custom templates below stay fully editable and serve as the degraded path). -->
    <div
      v-if="fallbackKinds.length"
      data-testid="templates-fallback-banner"
      aria-live="polite"
      class="rounded-lg bg-info/10 border border-info/30 p-2 text-xs text-info leading-relaxed mb-3"
    >
      {{ t('tpl.fallbackBanner', { kind: fallbackKinds.map(tplKindName).join(' / ') }) }}
    </div>

    <DataTable
      v-model:page="page"
      :rows="filteredList"
      :loading="loading"
      :error="error"
      :columns="7"
      :searchable="{ placeholder: t('tpl.searchPh'), predicate: matchTemplate }"
      @retry="reload"
    >
      <template #columns>
        <th>{{ t('tpl.name') }}</th><th>{{ t('tpl.type') }}</th><th>{{ t('tpl.version') }}</th><th>{{ t('tpl.isDefault') }}</th><th>{{ t('tpl.rollout') }}</th><th>{{ t('tpl.createdAt') }}</th><th></th>
      </template>
      <template #row="{ row }">
        <tr>
          <td>{{ row.name }}</td>
          <td>
            <span class="badge badge-xs badge-ghost">{{ tplKindName(row.kind) }}</span>
          </td>
          <td>v{{ row.version }}</td>
          <td><span v-if="row.is_default" class="badge badge-xs badge-success">{{ t('tpl.isDefault') }}</span></td>
          <td>
            <span v-if="row.rollout === 0" class="badge badge-xs badge-error">{{ t('tpl.badgeStopped') }}</span>
            <span v-else-if="row.rollout < 100" class="badge badge-xs badge-warning">{{ row.rollout }}%</span>
            <span v-else class="text-xs text-base-content/50">100%</span>
          </td>
          <td class="text-xs">{{ row.created_at }}</td>
          <td class="text-right whitespace-nowrap">
            <!-- E4: edit entry (GET backfill → PUT; content changes produce a new version) -->
            <DeniedButton class="btn btn-xs btn-ghost" :denied="!canWrite" :denied-reason="deniedText" @click="openEdit(row)">{{ t('tpl.edit') }}</DeniedButton>
            <button class="btn btn-xs btn-ghost" @click="preview(row)">{{ t('tpl.preview') }}</button>
            <DeniedButton
              v-if="!row.is_default"
              class="btn btn-xs btn-ghost text-primary"
              :data-testid="'templates-set-default'"
              :denied="!canWrite"
              :denied-reason="deniedText"
              :aria-label="t('tpl.setDefaultAria', { name: row.name })"
              @click="setDefault(row)"
            >{{ t('tpl.setDefault') }}</DeniedButton>
          </td>
        </tr>
      </template>
      <template #empty="{ sourceTotal }">
        <template v-if="sourceTotal === 0">
          {{ t('tpl.emptyGuide') }}<DeniedButton class="btn btn-xs btn-ghost text-primary" :denied="!canWrite" :denied-reason="deniedText" @click="openCreate">{{ t('tpl.create') }}</DeniedButton>
        </template>
        <template v-else>{{ t('tpl.emptyFiltered') }}</template>
      </template>
    </DataTable>

    <!-- S8: edit-with-live-preview editor — wide modal, left md source / right preview | diff vs previous version -->
    <AppModal :open="dlg" :title="form.id ? t('tpl.editTitle', { name: form.name }) : t('tpl.create')" max-w="max-w-5xl" @close="dlg = false">
      <div class="space-y-3">
        <div class="grid grid-cols-2 gap-3">
          <fieldset class="fieldset">
            <legend class="fieldset-legend">{{ t('tpl.name') }}<span class="text-error" aria-hidden="true">*</span></legend>
            <input
              v-model="form.name"
              class="input input-bordered w-full"
              :class="{ 'input-error': errors.name }"
              :aria-invalid="!!errors.name"
              :aria-describedby="errors.name ? 'err-name' : undefined"
            />
            <p v-if="errors.name" id="err-name" class="text-xs text-error mt-1" role="alert">{{ t('tpl.errName') }}</p>
          </fieldset>
          <fieldset class="fieldset">
            <legend class="fieldset-legend">{{ t('tpl.type') }}</legend>
            <!-- Locked in edit mode (a historical version's kind is immutable) -->
            <select v-if="!form.id" v-model="form.kind" class="select select-bordered w-full">
              <option v-for="k in kindOptions" :key="k" :value="k">{{ tplKindName(k) }}</option>
            </select>
            <p v-else class="text-sm py-2">{{ tplKindName(form.kind) }}<span class="text-xs text-base-content/40 ml-1">{{ t('tpl.kindLocked') }}</span></p>
          </fieldset>
        </div>
        <div class="grid grid-cols-2 gap-3">
          <!-- is_default only writable at create; afterwards the inline row action owns it
               (single write path, template-mgmt spec §2). -->
          <label v-if="!form.id" class="label cursor-pointer justify-start gap-2">
            <input v-model="form.is_default" type="checkbox" class="checkbox checkbox-sm" />
            <span class="label-text">{{ t('tpl.setDefault') }}</span>
          </label>
          <fieldset class="fieldset">
            <legend class="fieldset-legend">{{ t('tpl.rolloutLegend') }}</legend>
            <input
              v-model.number="form.rollout"
              type="number" min="0" max="100"
              class="input input-bordered w-32"
              :class="{ 'input-error': errors.rollout }"
              :aria-invalid="!!errors.rollout"
              :aria-describedby="errors.rollout ? 'err-rollout' : undefined"
            />
            <p v-if="errors.rollout" id="err-rollout" class="text-xs text-error mt-1" role="alert">{{ form.rollout < 0 ? t('tpl.errRolloutMin') : t('tpl.errRolloutMax') }}</p>
          </fieldset>
        </div>
        <!-- E4 versioning warning area (above the editor) -->
        <div v-if="form.id" class="rounded-lg bg-warning/10 border border-warning/30 p-2 text-xs text-warning leading-relaxed">
          {{ t('tpl.versionWarn', { version: (form.version || 1) + 1 }) }}
        </div>
        <!-- S8: variable placeholder chips, extracted live from the content being edited -->
        <div v-if="variables.length" class="flex flex-wrap items-center gap-1.5" :aria-label="t('tpl.vars')">
          <span class="text-xs text-base-content/50">{{ t('tpl.vars') }}</span>
          <KeyBadge v-for="v in variables" :key="v">{{ v }}</KeyBadge>
        </div>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('tpl.contentLegend', { syntax: varSyntax }) }}<span class="text-error" aria-hidden="true">*</span></legend>
          <div class="grid grid-cols-2 gap-3">
            <div class="flex flex-col min-w-0">
              <p class="text-xs text-base-content/40 mb-1">{{ t('tpl.mdSource') }}</p>
              <textarea
                v-model="form.content"
                class="textarea textarea-bordered w-full font-mono text-xs leading-5 min-h-[24rem]"
                :class="{ 'textarea-error': errors.content }"
                :aria-invalid="!!errors.content"
                :aria-describedby="errors.content ? 'err-content' : undefined"
              ></textarea>
              <p v-if="errors.content" id="err-content" class="text-xs text-error mt-1" role="alert">{{ t('tpl.errContent') }}</p>
            </div>
            <div class="flex flex-col min-w-0">
              <div class="flex items-center justify-between gap-2 mb-1">
                <!-- Text-noise pass (2026-11-20): the toggle beside it already says livePreview;
                     only the DIFF BASELINE (vs which version) is unique information worth a label. -->
                <p v-if="!form.id || rightMode === 'diff'" class="text-xs text-base-content/40">{{ rightMode === 'diff' ? diffLabel : t('tpl.livePreview') }}</p>
                <!-- Diff toggle only in edit mode (create has no previous version) -->
                <div v-if="form.id" class="join">
                  <button
                    class="btn btn-xs join-item"
                    :class="rightMode === 'preview' ? 'btn-primary' : 'btn-ghost'"
                    :aria-pressed="rightMode === 'preview'"
                    @click="rightMode = 'preview'"
                  >{{ t('tpl.livePreview') }}</button>
                  <button
                    class="btn btn-xs join-item"
                    :class="rightMode === 'diff' ? 'btn-primary' : 'btn-ghost'"
                    :aria-pressed="rightMode === 'diff'"
                    @click="rightMode = 'diff'"
                  >{{ t('tpl.diffPrev') }}</button>
                </div>
              </div>
              <!-- XSS-safe by construction: markdown.ts escapes everything before wrapping -->
              <div
                v-if="rightMode === 'preview'"
                class="md-body flex-1 overflow-auto rounded border border-base-200 bg-base-100 p-3 max-h-[27rem]"
                v-html="rendered"
              ></div>
              <div v-else class="flex-1 min-h-0">
                <DiffView :lines="diffLines" :empty-text="prevVersion ? t('tpl.diffSamePrev') : t('tpl.diffSameOpen')" />
              </div>
            </div>
          </div>
        </fieldset>
      </div>
      <div class="modal-action">
        <button class="btn" @click="dlg = false">{{ t('tpl.cancel') }}</button>
        <button class="btn btn-primary" :disabled="saving" @click="save">
          <span v-if="saving" class="loading loading-spinner loading-sm"></span>{{ t('tpl.save') }}
        </button>
      </div>
    </AppModal>

    <!-- S8: preview modal renders markdown (also the read-only path: !template:write users get preview only, no textarea) -->
    <AppModal :open="pvDlg" :title="t('tpl.pvTitle')" max-w="max-w-3xl" @close="pvDlg = false">
      <div class="md-body max-h-[65vh] overflow-auto" v-html="pvRendered"></div>
      <div class="modal-action"><button class="btn" @click="pvDlg = false">{{ t('tpl.close') }}</button></div>
    </AppModal>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, errMsg } from '../api/http'
import { toast } from '../ui/feedback'
import { useAsyncPage } from '../ui/useAsyncPage'
import DataTable from '../ui/DataTable.vue'
import AppModal from '../ui/AppModal.vue'
import DeniedButton from '../ui/DeniedButton.vue'
import DiffView from '../ui/DiffView.vue'
import KeyBadge from '../ui/KeyBadge.vue'
import { lineDiff } from '../ui/diff'
import { extractVariables, renderMarkdown } from '../ui/markdown'
import { useForm } from '../ui/useForm'
import { tplKindName, rbacDeniedText } from '../ui/labels'
import { useAuth } from '../stores/auth'

const { t } = useI18n()
const auth = useAuth()
// Template management action (template-mgmt spec 2026-11-20 §D2): lead groups + admin.
const canWrite = computed(() => auth.can('template:write'))
const deniedText = rbacDeniedText(['template:write'])

// All manageable kinds (order = filter order); routableKinds carry the engine toggle.
const kindOptions = ['requirement', 'spec', 'plan', 'testcase', 'release', 'perception']
const routableKinds = ['spec', 'plan']

const page = ref(1)
const dlg = ref(false)
const pvDlg = ref(false)
const pv = ref('')
const saving = ref(false)
const kindFilter = ref('')
// Pre-edit snapshot (decides "content changed → new version" vs "metadata only")
const original = ref<any>(null)
// Previous-version row found in the list (same name+kind, version-1); list rows carry content,
// so no extra request is needed. Null → editing v1 (no previous version exists).
const prevVersion = ref<any>(null)
// Right pane mode: live preview | diff vs previous version
const rightMode = ref<'preview' | 'diff'>('preview')

// Live generation engines (GET /templates/engines; superpowers | template).
const engines = ref<{ spec: string; plan: string }>({ spec: 'superpowers', plan: 'superpowers' })

const { form, errors, run, reset } = useForm(
  {
    // msgs are truthy markers; display copy comes from t('tpl.err*') in the template (locale-safe)
    name: [{ type: 'required', msg: 'name' }],
    content: [{ type: 'required', msg: 'content' }],
    rollout: [
      { type: 'min', value: 0, msg: 'rollout-min' },
      { type: 'max', value: 100, msg: 'rollout-max' },
    ],
  },
  { id: null as number | null, version: 0, name: '', kind: 'requirement', content: '', is_default: false, rollout: 100 },
)

const { data, loading, error, reload } = useAsyncPage(async () => {
  const [tplRes, engRes] = await Promise.all([
    api.get('/templates', { _silent: true }),
    api.get('/templates/engines', { _silent: true }),
  ])
  if (engRes.data?.spec) engines.value = { spec: engRes.data.spec, plan: engRes.data.plan }
  return tplRes.data || []
})
const list = computed(() => data.value || [])
const filteredList = computed(() =>
  kindFilter.value ? (list.value as any[]).filter((r) => r.kind === kindFilter.value) : list.value,
)

const matchTemplate = (row: any, kw: string) =>
  `${row.name} ${row.kind}`.toLowerCase().includes(kw.toLowerCase())

// Kinds whose engine is superpowers (drives the fallback banner).
const fallbackKinds = computed(() => routableKinds.filter((k) => engines.value[k as 'spec' | 'plan'] === 'superpowers'))

// Optimistic toggle; a failed PUT reverts through reload + error toast.
async function toggleEngine(kind: 'spec' | 'plan') {
  const next = engines.value[kind] === 'superpowers' ? 'template' : 'superpowers'
  const prev = engines.value[kind]
  engines.value = { ...engines.value, [kind]: next }
  try {
    const { data } = await api.put('/templates/engines', { [kind]: next })
    if (data?.spec) engines.value = { spec: data.spec, plan: data.plan }
    toast(t('tpl.superToast', { kind: tplKindName(kind) }), 'success')
  } catch (e) {
    engines.value = { ...engines.value, [kind]: prev }
    toast(errMsg(e), 'error')
  }
}

// Inline set-default (metadata-only PUT: absent name/content keep their values).
async function setDefault(row: any) {
  try {
    await api.put(`/templates/${row.id}`, { is_default: true })
    toast(t('tpl.toastDefault', { name: row.name }), 'success')
    reload()
  } catch (e) { toast(errMsg(e), 'error') }
}

// S8 live preview + variable chips (extracted from the CURRENT content — always accurate)
const rendered = computed(() => renderMarkdown(form.content))
const variables = computed(() => extractVariables(form.content))
// Literal placeholder syntax for the content legend, passed as a param so the braces are never
// compiled by the Vue mustache (the tpl.varSyntax dictionary value escapes the literal braces)
const varSyntax = computed(() => t('tpl.varSyntax'))
// Diff baseline: previous version when it exists; otherwise the content at modal-open time
const diffBase = computed(() => prevVersion.value?.content ?? original.value?.content ?? '')
const diffLines = computed(() => lineDiff(diffBase.value, form.content))
const diffLabel = computed(() =>
  prevVersion.value
    ? t('tpl.diffLabelPrev', { version: prevVersion.value.version })
    : t('tpl.diffLabelFirst'),
)

// No permission guards: both entries are DeniedButtons, which intercept a denied click
// with an explaining toast before these handlers can run (disabled-semantics matrix).
function openCreate() {
  original.value = null
  prevVersion.value = null
  rightMode.value = 'preview'
  reset({ id: null, version: 0, name: '', kind: 'requirement', content: '', is_default: false, rollout: 100 })
  dlg.value = true
}

// E4: GET /templates/:id backfill → PUT /templates/:id (content changes produce a new version)
async function openEdit(row: any) {
  try {
    const { data } = await api.get(`/templates/${row.id}`)
    original.value = data
    prevVersion.value =
      (list.value as any[]).find((r) => r.name === data.name && r.kind === data.kind && r.version === data.version - 1) || null
    rightMode.value = 'preview'
    reset({
      id: data.id, version: data.version, name: data.name, kind: data.kind,
      content: data.content, is_default: !!data.is_default, rollout: data.rollout ?? 100,
    })
    dlg.value = true
  } catch (e) { toast(errMsg(e), 'error') }
}

async function save() {
  await run(async () => {
    saving.value = true
    try {
      if (form.id) {
        const { data } = await api.put(`/templates/${form.id}`, {
          name: form.name,
          content: form.content,
          rollout: form.rollout,
        })
        // Save toast distinguishes "new version / metadata only" (E4)
        if (data.version > (original.value?.version || 0)) {
          toast(t('tpl.toastNewVer', { name: data.name, version: data.version }), 'success')
        } else {
          toast(t('tpl.toastMeta', { version: data.version }), 'success')
        }
      } else {
        // Create success is silent (success-toast layering): the modal closes and the
        // list reloads — the immediate visible change is the feedback itself.
        await api.post('/templates', { ...form })
      }
      dlg.value = false
      reload()
    } catch (e) { toast(errMsg(e), 'error') }
    finally { saving.value = false }
  })
}
function preview(row: any) { pv.value = row.content; pvDlg.value = true }
const pvRendered = computed(() => renderMarkdown(pv.value))
</script>
