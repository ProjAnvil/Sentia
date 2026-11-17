<script setup lang="ts">
// Impact-surface modal (batch3 task E step 10): the shell's impactDlg AppModal
// block moved in verbatim — §4 modal contract (props { open, row } + close
// emit; row = { type, id } is the impact-graph target, fetched here on open).
// Rows jump through jumpEntity exactly as before; depth stays 2. There is no
// saved emit — the surface is read-only.
import { ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { errMsg } from '../../../api/http'
import { graphImpact } from '../../../api/features'
import { toast } from '../../../ui/feedback'
import { jumpEntity } from '../../../ui/jump'
import { entityKeyOf } from '../../../ui/entityKeys'
import AppModal from '../../../ui/AppModal.vue'

const props = defineProps<{ open: boolean; row?: { type: string; id: number } | null }>()
const emit = defineEmits<{ close: [] }>()
const router = useRouter()
const { t } = useI18n()

const impacts = ref<any[]>([])
const impactTitle = ref('')

// immediate covers a parent mounting with open already true (the card opens it on click)
watch(() => props.open, async (v) => {
  if (!v || !props.row) return
  try {
    const { data } = await graphImpact(props.row.type, props.row.id, 2)
    impacts.value = data
    // Title: the target's human key when resolvable (cached id→key bridges), else the raw
    // type#id (graph rows are id-addressed; some entity types carry no key).
    const key = await entityKeyOf(props.row.type, props.row.id)
    impactTitle.value = key ? `${props.row.type} ${key}` : `${props.row.type}#${props.row.id}`
  } catch (e) { toast(errMsg(e), 'error') }
}, { immediate: true })
</script>

<template>
  <!-- Impact surface (AppModal; jumps all go through jumpEntity) -->
  <AppModal :open="open" :title="t('fd.impactDlgTitle', { title: impactTitle })" max-w="max-w-2xl" @close="emit('close')">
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
    <div class="modal-action"><button class="btn" @click="emit('close')">{{ t('fd.close') }}</button></div>
  </AppModal>
</template>
