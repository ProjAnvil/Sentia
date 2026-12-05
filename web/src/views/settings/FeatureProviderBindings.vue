<template>
  <section class="card bg-base-100 shadow-sm" data-testid="feature-provider-bindings">
    <div class="card-body p-5 gap-4">
      <div>
        <h3 class="font-bold text-lg">{{ t('integ.feature.title') }}</h3>
        <p class="text-xs text-base-content/50">{{ t('integ.feature.subtitle') }}</p>
      </div>
      <p v-if="!globalId" class="text-xs text-warning">{{ t('integ.feature.noGlobal') }}</p>
      <div class="overflow-x-auto">
        <table class="table table-sm">
          <thead>
            <tr>
              <th>{{ t('integ.feature.colFeature') }}</th>
              <th>{{ t('integ.feature.colEffective') }}</th>
              <th>{{ t('integ.feature.colSource') }}</th>
              <th>{{ t('integ.feature.colProvider') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="feature in PROVIDER_FEATURES" :key="feature" :data-testid="`binding-row-${feature}`">
              <td class="font-medium">{{ featureLabel(feature) }}</td>
              <td>{{ effectiveName(feature) }}</td>
              <td>
                <span class="badge badge-xs" :class="bindings[feature] ? 'badge-primary' : 'badge-ghost'">
                  {{ bindings[feature] ? t('integ.feature.sourceOwn') : t('integ.feature.sourceGlobal') }}
                </span>
              </td>
              <td>
                <select
                  class="select select-bordered select-xs w-full"
                  :value="bindings[feature] || ''"
                  :aria-label="t('integ.feature.providerAria', { feature: featureLabel(feature) })"
                  :disabled="saving"
                  @change="change(feature, ($event.target as HTMLSelectElement).value)"
                >
                  <option value="">{{ t('integ.feature.inherit') }}</option>
                  <option v-for="p in providers" :key="p.id" :value="p.id">{{ p.name }}</option>
                </select>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  bindLLMProvider,
  clearLLMProviderBinding,
  PROVIDER_FEATURES,
  type LLMProvider,
  type ProviderFeature,
} from '../../api/llmProviders'
import { errMsg } from '../../api/http'
import { toast } from '../../ui/feedback'

const props = defineProps<{
  providers: LLMProvider[]
  globalId: string
  bindings: Record<string, string>
}>()
const emit = defineEmits<{ (e: 'changed'): void }>()
const { t } = useI18n()
const saving = ref(false)

function featureLabel(feature: ProviderFeature): string {
  return t(`integ.feature.${feature}`) as string
}

function effectiveName(feature: ProviderFeature): string {
  const id = props.bindings[feature] || props.globalId
  const provider = props.providers.find((p) => p.id === id)
  return provider ? provider.name : t('integ.feature.unavailable') as string
}

async function change(feature: ProviderFeature, providerId: string) {
  if (saving.value) return
  saving.value = true
  try {
    if (providerId) {
      await bindLLMProvider(feature, providerId)
      toast(t('integ.feature.saved'), 'success')
    } else {
      await clearLLMProviderBinding(feature)
      toast(t('integ.feature.cleared'), 'success')
    }
    emit('changed')
  } catch (e) {
    toast(errMsg(e), 'error')
  } finally {
    saving.value = false
  }
}
</script>
