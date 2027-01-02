<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { draftChecklist, releaseKeys, type Checklist } from './checklist'
import MarkdownEditor from '../../ui/MarkdownEditor.vue'

const props = defineProps<{ release: any; draft?: Checklist }>()
const { t } = useI18n()
const items = computed(() => props.draft || draftChecklist(props.release))
</script>

<template>
  <section class="flex flex-col gap-2">
    <h4 class="text-sm font-semibold">{{ t('rel.checklist') }}</h4>
    <p v-if="draft" class="text-xs text-base-content/70">{{ t('rel.fill') }}</p>
    <div class="grid grid-cols-12 gap-2" :class="draft ? 'sm:cols-2' : ''">
      <div v-for="key in releaseKeys" :key="key" :data-item="key"
        class="min-w-0 rounded border border-base-300 p-2 text-xs" :class="{ 'sm:col-span-12': draft && key === 'rollback' }">
        <div class="flex items-center justify-between gap-2 flex-wrap">
          <strong>{{ t(`rel.items.${key}`) }}</strong>
          <label v-if="draft" class="flex items-center gap-2 cursor-pointer">
            <input v-model="items[key].blank" type="checkbox" class="checkbox checkbox-xs"
              :disabled="!!items[key].text.trim() && !items[key].blank"
              :aria-label="`${t(`rel.items.${key}`)} · ${t('rel.blank')}`" />
            {{ t('rel.blank') }}
          </label>
        </div>
        <template v-if="draft">
          <MarkdownEditor v-if="key === 'rollback' && !items[key].blank" v-model="items[key].text" min-height="160px" testid="md-editor-rel-rollback" />
          <textarea v-else v-model="items[key].text" :disabled="items[key].blank" rows="2"
            :aria-label="t(`rel.items.${key}`)" class="textarea w-full mt-1 text-xs"
            :placeholder="items[key].blank ? t('rel.blank') : t('rel.missing')" />
        </template>
        <slot v-else-if="key === 'rollback' && !items[key].blank && items[key].text && $slots.rollback" name="rollback" />
        <p v-else class="mt-1 whitespace-pre-wrap break-words" :class="{ 'text-base-content/60': !items[key].text.trim() }">{{ items[key].blank ? t('rel.blank') : items[key].text.trim() || t('rel.missing') }}</p>
      </div>
    </div>
  </section>
</template>
