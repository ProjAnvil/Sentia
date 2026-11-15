<template>
  <!-- Table (structure frozen for e2e): checkbox first column, tbody's 2nd column is the
       entity column (helpers.tableRows anchors on it); search mode adds a dynamic group
       column whose name button jumps back to that group's view. -->
  <p v-if="searchMode" class="text-xs text-base-content/50 mb-1">
    {{ t('apis.searchNotice', { kw: keyword, total }) }}<template v-if="truncated">{{ t('apis.searchTruncated', { shown }) }}</template>{{ t('apis.searchJump') }}
  </p>

  <div class="card bg-base-100 shadow-sm">
    <table class="table table-zebra">
      <thead>
        <tr>
          <th class="w-8">
            <input type="checkbox" class="checkbox checkbox-xs" :aria-label="t('apis.selectAll')" :checked="allChecked" :disabled="!rows.length" @change="toggleAll" />
          </th>
          <th>{{ t('apis.colName') }}</th><th>{{ t('apis.colType') }}</th><th>{{ t('apis.colMethodPath') }}</th><th v-if="searchMode">{{ t('apis.groups') }}</th><th>{{ t('apis.colNote') }}</th><th></th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="row in rows" :key="row.id">
          <td><input v-model="checkedIds" type="checkbox" class="checkbox checkbox-xs" :value="row.id" :aria-label="row.name" /></td>
          <td>{{ row.name }}</td>
          <td><span class="badge badge-xs badge-ghost">{{ row.type }}</span></td>
          <td><code class="text-xs">{{ row.method ? row.method + ' ' : '' }}{{ row.endpoint }}</code></td>
          <td v-if="searchMode">
            <button v-if="row.group" class="btn btn-xs btn-ghost text-primary px-1" :title="t('apis.jumpGroupTitle', { name: row.group.name })" @click="$emit('jump-group', row.group.id)">{{ row.group.name }}</button>
            <span v-else class="text-xs text-base-content/40">—</span>
          </td>
          <td class="max-w-[16rem]"><span v-if="row.note" class="text-xs text-base-content/60 line-clamp-1" :title="row.note">{{ row.note }}</span></td>
          <td class="text-right whitespace-nowrap">
            <!-- UIUX-H/PM busy states: editingId spins the edit button while openEdit's
                 GET /knot/apis/:id fetches the parameter trees; actingId locks del/dup
                 against double clicks. Real :disabled — transient states, not denials. -->
            <DeniedButton
              class="btn btn-xs btn-ghost text-primary"
              :denied="!canWrite"
              :denied-reason="deniedText"
              :disabled="editingId === row.id"
              @click="$emit('edit', row)"
            ><span v-if="editingId === row.id" class="loading loading-spinner loading-xs"></span>{{ t('apis.edit') }}</DeniedButton>
            <DeniedButton
              class="btn btn-xs btn-ghost"
              :denied="!canWrite"
              :denied-reason="deniedText"
              :disabled="actingId === row.id"
              @click="$emit('dup', row)"
            >{{ t('apis.dup') }}</DeniedButton>
            <DeniedButton
              class="btn btn-xs btn-ghost text-error"
              :denied="!canWrite"
              :denied-reason="deniedText"
              :disabled="actingId === row.id"
              @click="$emit('del', row)"
            >{{ t('apis.del') }}</DeniedButton>
          </td>
        </tr>
        <tr v-if="!rows.length">
          <td :colspan="searchMode ? 7 : 6" class="text-center text-sm text-base-content/40 py-8">
            {{ keyword ? t('apis.emptyFiltered') : t('apis.emptyGroup') }}
          </td>
        </tr>
      </tbody>
    </table>
  </div>
</template>

<script setup lang="ts">
// Rows come precomputed (search results or the current group's flat view); the component
// owns only the select-all checkbox state derived from the v-model checkedIds.
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import DeniedButton from '../../ui/DeniedButton.vue'
import type { ApiItem } from './types'

const props = defineProps<{
  rows: ApiItem[]
  searchMode: boolean
  keyword: string
  total: number
  shown: number
  truncated: boolean
  canWrite: boolean
  deniedText: string
  /** row whose edit fetch (GET /knot/apis/:id) is in flight — its edit button spins */
  editingId: number | null
  /** row with a del/dup mutation in flight — its action buttons disable (double-click lock) */
  actingId: number | null
}>()

defineEmits<{
  'jump-group': [id: number]
  edit: [row: ApiItem]
  dup: [row: ApiItem]
  del: [row: ApiItem]
}>()

const checkedIds = defineModel<number[]>({ required: true })

const { t } = useI18n()

const allChecked = computed(() => props.rows.length > 0 && props.rows.every((a) => checkedIds.value.includes(a.id)))
function toggleAll() {
  checkedIds.value = allChecked.value ? [] : props.rows.map((a) => a.id)
}
</script>
