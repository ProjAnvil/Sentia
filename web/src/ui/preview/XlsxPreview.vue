<template>
  <div class="xlsx-preview flex flex-col gap-2">
    <div v-if="loading" class="py-10 text-center">
      <span class="loading loading-spinner loading-md"></span>
    </div>
    <ErrorState v-else-if="error" :error="error" :title="t('fd.prdPreviewLoadFailed')" @retry="resetAndLoad()" />

    <template v-else>
      <!-- sheet switcher (daisyUI tabs-bordered; role=tablist per the FeatureDetail tab contract) -->
      <div v-if="sheets.length > 1" class="overflow-x-auto">
        <div role="tablist" class="tabs tabs-bordered" :aria-label="t('fd.prdXlsxSheetsAria')">
          <button
            v-for="(s, i) in sheets"
            :key="s.name"
            role="tab"
            type="button"
            class="tab whitespace-nowrap"
            :class="{ 'tab-active': i === current }"
            :aria-selected="i === current"
            @click="switchSheet(i)"
          >{{ s.name }}</button>
        </div>
      </div>

      <!-- DataTable renders the active sheet (client pagination + region a11y come free);
           column widths ride DataTable's existing overflow-x behavior, no bespoke table -->
      <DataTable
        v-if="table.rows.length"
        v-model:page="page"
        :rows="tableRows"
        :page-size="20"
        :columns="table.header.length"
        size="sm"
        :region-label="t('fd.prdXlsxTableAria')"
      >
        <template #columns>
          <th v-for="(h, i) in table.header" :key="i" class="whitespace-nowrap">{{ h }}</th>
        </template>
        <template #row="{ row }">
          <tr>
            <td v-for="(c, i) in row.cells" :key="i" class="whitespace-nowrap text-xs">{{ c }}</td>
          </tr>
        </template>
      </DataTable>
      <p v-else class="text-sm text-base-content/40 py-6 text-center">{{ t('fd.prdXlsxEmpty') }}</p>
    </template>
  </div>
</template>

<script setup lang="ts">
// XlsxPreview (PRD multiformat spec §8): SheetJS (xlsx 0.20.3 from the official CDN tarball —
// supply-chain ruling, npm's frozen 0.18.5 carries two open CVEs) reads the fetched blob into a
// workbook; the pure workbook→sheet-table mapping lives in xlsxTable.ts (unit-tested there).
// Each sheet renders through the existing ui/DataTable (tabs-bordered switches sheets; the
// pager + scroll region are DataTable's own capabilities).
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import * as XLSX from 'xlsx'
import DataTable from '../DataTable.vue'
import ErrorState from '../ErrorState.vue'
import { usePrdBlob } from './usePrdBlob'
import { workbookToSheets, type SheetTable } from './xlsxTable'
import type { PrdPreviewFile } from './kind'

const props = defineProps<{ featureId: number | string; doc: PrdPreviewFile }>()
const { t } = useI18n()

const handle = usePrdBlob({ featureId: () => props.featureId, docId: () => props.doc.id })
const { blob, loading, load } = handle

// XLSX.read failure (corrupt zip / not a spreadsheet): same ErrorState shape as fetch errors
const parseError = ref<any>(null)
const error = computed(() => handle.error.value || parseError.value)

const sheets = ref<SheetTable[]>([])
const current = ref(0)
const page = ref(1) // DataTable client mode needs the v-model binding; sheet switch resets it

const table = computed(() => sheets.value[current.value] || { name: '', header: [], rows: [] })
// DataTable's row contract: stable id for keys/flash; cells carry the column values.
const tableRows = computed(() => table.value.rows.map((cells, i) => ({ id: i, cells })))

function switchSheet(i: number) {
  current.value = i
  page.value = 1
}

async function parse() {
  if (!blob.value) return
  try {
    // SheetJS reads ArrayBuffer inputs
    const wb = XLSX.read(await blob.value.arrayBuffer())
    sheets.value = workbookToSheets(wb)
    current.value = 0
    page.value = 1
  } catch (e) {
    parseError.value = e
  }
}

async function resetAndLoad() {
  parseError.value = null
  await load()
  await parse()
}

onMounted(resetAndLoad)
</script>
