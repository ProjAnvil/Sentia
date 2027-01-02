<template>
  <!-- Table (structure frozen for e2e): checkbox first column, tbody's 2nd column is the
       entity column (helpers.tableRows anchors on it); search mode adds a dynamic group
       column whose name button jumps back to that group's view. -->
  <p v-if="searchMode" class="text-xs text-base-content/50 mb-1">
    {{ t('apis.searchNotice', { kw: keyword, total }) }}<template v-if="truncated">{{ t('apis.searchTruncated', { shown }) }}</template>{{ t('apis.searchJump') }}
  </p>

  <div class="card bg-base-100 shadow-sm table-card-rows">
    <table class="table table-zebra">
      <thead>
        <tr>
          <th class="w-8">
            <!-- Tri-state header (2026-12-07): mixed announces a partial selection;
                 clicking mixed selects the whole current page. -->
            <input
              type="checkbox"
              class="checkbox checkbox-xs"
              :aria-label="t('apis.selectAll')"
              :aria-checked="allChecked ? 'true' : someChecked ? 'mixed' : 'false'"
              :checked="allChecked"
              :indeterminate.prop="someChecked"
              :disabled="!rows.length"
              @change="toggleAll"
            />
          </th>
          <th>{{ t('apis.colName') }}</th><th>{{ t('designs.designId') }}</th><th>{{ t('apis.colType') }}</th><th>{{ t('apis.colMethodPath') }}</th><th v-if="searchMode">{{ t('apis.groups') }}</th><th>{{ t('apis.colNote') }}</th><th></th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="row in rows" :key="row.id" class="cursor-pointer hover:bg-base-200/60" @click="onRowClick(row, $event)">
          <td><input v-model="checkedIds" type="checkbox" class="checkbox checkbox-xs" :value="row.id" :aria-label="row.name" /></td>
          <td><button class="link link-hover" :title="t('apis.openDetailTitle')" data-testid="api-open" @click="$emit('open', row)">{{ row.name }}</button></td>
          <td>
            <div class="flex flex-col items-start gap-2">
              <DesignIdCell :design-id="designOf(row.id)?.design_id" />
              <DesignStatusCell :status="designStatusOf(row.id)" />
            </div>
          </td>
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
          </td>
        </tr>
        <tr v-if="!rows.length">
          <td :colspan="searchMode ? 8 : 7" class="text-center text-sm text-base-content/40 py-8">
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
import DesignIdCell from '../designs/DesignIdCell.vue'
import DesignStatusCell from '../designs/DesignStatusCell.vue'
import { normalizeDesignStatus, type DesignRegistryRow } from '../designs/status'
import { isRowInteractiveClick } from '../designs/useDesignRowNav'
import type { ApiItem } from './types'

const props = withDefaults(defineProps<{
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
  /** row with a dup mutation in flight — its action button disables (double-click lock) */
  actingId: number | null
  /** app_design_registry rows for api designs (DS key + product-level status) */
  designRows?: DesignRegistryRow[]
}>(), { designRows: () => [] })

const emit = defineEmits<{
  'jump-group': [id: number]
  open: [row: ApiItem]
  edit: [row: ApiItem]
  dup: [row: ApiItem]
  /** Row click on any non-interactive cell opens the unified design detail page. */
  'open-design': [designId: string]
}>()

const checkedIds = defineModel<number[]>({ required: true })

const { t } = useI18n()

// The registry is keyed by the source API id. A missing row degrades to a dash and the
// confirmed default (API designs are seeded as active); it never hides a table row.
const designByRef = computed(() => {
  const m = new Map<number, DesignRegistryRow>()
  for (const r of props.designRows) m.set(r.ref_id, r)
  return m
})
function designOf(id: number): DesignRegistryRow | undefined {
  return designByRef.value.get(id)
}
function designStatusOf(id: number): string {
  return normalizeDesignStatus(designOf(id)?.status)
}

// The row is the navigation target for the unified design detail page. Checkboxes,
// the name button (slide-over), group jump and edit/copy own their own clicks.
function onRowClick(row: ApiItem, e: MouseEvent) {
  if (isRowInteractiveClick(e)) return
  const designId = designOf(row.id)?.design_id
  if (designId) emit('open-design', designId)
}

const allChecked = computed(() => props.rows.length > 0 && props.rows.every((a) => checkedIds.value.includes(a.id)))
const someChecked = computed(
  () => !allChecked.value && props.rows.some((a) => checkedIds.value.includes(a.id)),
)
// Mixed → select all on the current page; all → clear. Never keeps off-page ids:
// useApisData already clips checkedIds to the visible rows on group/search change.
function toggleAll() {
  checkedIds.value = allChecked.value ? [] : props.rows.map((a) => a.id)
}
</script>
