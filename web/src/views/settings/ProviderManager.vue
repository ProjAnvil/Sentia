<template>
  <section data-testid="provider-manager">
    <div class="p-4 flex flex-col gap-4">
      <div class="flex items-center gap-2 flex-wrap">
        <h3 class="font-bold text-lg">{{ t('integ.provider.title') }}</h3>
        <button class="btn btn-primary btn-sm ml-auto btn-outline min-h-10" data-testid="provider-add" @click="openCreate">
          {{ t('integ.provider.add') }}
        </button>
      </div>
      <p class="text-xs text-base-content/50">{{ t('integ.provider.subtitle') }}</p>

      <label class="flex items-center gap-2 text-sm max-w-md">
        <span class="shrink-0">{{ t('integ.provider.globalLabel') }}</span>
        <select
          v-model="globalId"
          class="select select-bordered select-sm flex-1"
          :aria-label="t('integ.provider.globalLabel')"
          :disabled="saving"
          @change="changeGlobal"
        >
          <option v-for="p in providers" :key="p.id" :value="p.id">{{ p.name }}</option>
        </select>
      </label>

      <form v-if="formOpen" class="card bg-base-200/40 p-4 gap-3 flex flex-col" data-testid="provider-form" @submit.prevent="submit">
        <h4 class="font-semibold text-sm">{{ editingId ? t('integ.provider.editTitle') : t('integ.provider.formTitle') }}</h4>
        <div class="grid gap-3 md:grid-cols-12 md:cols-2">
          <label class="fieldset">
            <span class="fieldset-legend">{{ t('integ.provider.name') }}</span>
            <input v-model="form.name" class="input input-bordered input-sm w-full" :aria-label="t('integ.provider.name')" />
          </label>
          <label class="fieldset">
            <span class="fieldset-legend">{{ t('integ.provider.baseUrl') }}</span>
            <input v-model="form.base_url" class="input input-bordered input-sm w-full" :aria-label="t('integ.provider.baseUrl')" />
          </label>
          <label class="fieldset">
            <span class="fieldset-legend">{{ t('integ.provider.apiKey') }}</span>
            <input
              v-model="form.key"
              type="password"
              autocomplete="new-password"
              class="input input-bordered input-sm w-full"
              :aria-label="t('integ.provider.apiKey')"
              :placeholder="t('integ.provider.apiKeyHint')"
            />
          </label>
          <label class="fieldset">
            <span class="fieldset-legend">{{ t('integ.provider.model') }}</span>
            <input v-model="form.model" class="input input-bordered input-sm w-full" :aria-label="t('integ.provider.model')" />
          </label>
        </div>
        <div class="flex gap-2">
          <button type="submit" class="btn btn-primary btn-sm" :disabled="saving">{{ t('integ.provider.save') }}</button>
          <button type="button" class="btn btn-ghost btn-sm" :disabled="saving" @click="closeForm">{{ t('integ.provider.cancel') }}</button>
        </div>
      </form>

      <div class="overflow-x-auto table-card-rows">
        <table class="table table-sm">
          <thead>
            <tr>
              <th>{{ t('integ.provider.colName') }}</th>
              <th>{{ t('integ.provider.colBaseUrl') }}</th>
              <th>{{ t('integ.provider.colModel') }}</th>
              <th>{{ t('integ.provider.colKey') }}</th>
              <th>{{ t('integ.provider.colActions') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="p in providers" :key="p.id" :data-testid="`provider-row-${p.id}`">
              <td class="font-medium">
                {{ p.name }}
                <span v-if="p.is_global" class="badge badge-success badge-xs ml-1">{{ t('integ.provider.global') }}</span>
              </td>
              <td class="font-mono text-xs">{{ p.base_url }}</td>
              <td class="font-mono text-xs">{{ p.model }}</td>
              <td>
                <span class="badge badge-xs" :class="p.key_set ? 'badge-ghost' : 'badge-warning'">
                  {{ p.key_set ? t('integ.provider.keySet') : t('integ.provider.keyMissing') }}
                </span>
              </td>
              <td>
                <div class="flex gap-2">
                  <button class="btn btn-ghost btn-xs" :data-testid="`provider-edit-${p.id}`" @click="openEdit(p)">
                    {{ t('integ.provider.edit') }}
                  </button>
                  <button class="btn btn-ghost btn-xs" :data-testid="`provider-test-${p.id}`" :disabled="saving" @click="testStored(p)">
                    {{ t('integ.provider.test') }}
                  </button>
                  <button class="btn btn-ghost btn-xs text-error" :data-testid="`provider-delete-${p.id}`" :disabled="saving" @click="remove(p)">
                    {{ t('integ.provider.delete') }}
                  </button>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
        <p v-if="!providers.length && !loading" class="text-xs text-base-content/50">{{ t('integ.provider.empty') }}</p>
        <p v-if="error" class="text-xs text-error">{{ error }}</p>
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  createLLMProvider,
  deleteLLMProvider,
  listLLMProviders,
  setGlobalLLMProvider,
  testLLMProvider,
  updateLLMProvider,
  type LLMProvider,
} from '../../api/llmProviders'
import { errMsg } from '../../api/http'
import { confirmDialog, toast } from '../../ui/feedback'

const emit = defineEmits<{ (e: 'changed'): void }>()
const { t } = useI18n()

const providers = ref<LLMProvider[]>([])
const globalId = ref('')
const loading = ref(false)
const saving = ref(false)
const error = ref('')
const formOpen = ref(false)
const editingId = ref('')
const form = reactive({ name: '', base_url: '', key: '', model: '' })

async function load() {
  loading.value = true
  error.value = ''
  try {
    const data = await listLLMProviders()
    providers.value = data.providers
    globalId.value = data.global_id
  } catch (e) {
    error.value = errMsg(e)
  } finally {
    loading.value = false
  }
}

function openCreate() {
  editingId.value = ''
  form.name = ''
  form.base_url = ''
  form.key = ''
  form.model = ''
  formOpen.value = true
}

function openEdit(p: LLMProvider) {
  editingId.value = p.id
  form.name = p.name
  form.base_url = p.base_url
  form.key = ''
  form.model = p.model
  formOpen.value = true
}

function closeForm() {
  formOpen.value = false
  editingId.value = ''
  form.key = ''
}

async function submit() {
  if (saving.value) return
  if (!form.name.trim() || !form.model.trim() || !form.base_url.trim()) {
    toast(t('integ.provider.errRequired'), 'warning')
    return
  }
  saving.value = true
  try {
    const payload = { name: form.name, base_url: form.base_url, key: form.key, model: form.model }
    if (editingId.value) {
      await updateLLMProvider(editingId.value, payload)
      toast(t('integ.provider.updated'), 'success')
    } else {
      await createLLMProvider(payload)
      toast(t('integ.provider.created'), 'success')
    }
    closeForm()
    await load()
    emit('changed')
  } catch (e) {
    toast(errMsg(e), 'error')
  } finally {
    saving.value = false
  }
}

async function changeGlobal() {
  if (!globalId.value || saving.value) return
  saving.value = true
  try {
    await setGlobalLLMProvider(globalId.value)
    toast(t('integ.provider.globalSaved'), 'success')
    await load()
    emit('changed')
  } catch (e) {
    toast(errMsg(e), 'error')
    await load()
  } finally {
    saving.value = false
  }
}

async function remove(p: LLMProvider) {
  const ok = await confirmDialog(t('integ.provider.deleteConfirm', { name: p.name }), t('integ.provider.deleteTitle'))
  if (!ok) return
  saving.value = true
  try {
    await deleteLLMProvider(p.id)
    toast(t('integ.provider.deleted'), 'success')
    await load()
    emit('changed')
  } catch (e) {
    toast(errMsg(e), 'error')
  } finally {
    saving.value = false
  }
}

async function testStored(p: LLMProvider) {
  saving.value = true
  try {
    await testLLMProvider({ provider_id: p.id })
    toast(t('integ.provider.testOk'), 'success')
  } catch (e) {
    toast(errMsg(e), 'error')
  } finally {
    saving.value = false
  }
}

onMounted(load)
</script>
