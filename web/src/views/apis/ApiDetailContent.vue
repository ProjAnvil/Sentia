<template>
  <!-- API design content shared by the list slide-over (ApiDetailPanel) and the full design
       detail page. When `detail` is supplied the parent owns the fetch; otherwise this component
       fetches GET /knot/apis/:id itself. Markup is the original ApiDetailPanel body so the
       existing data-testid hooks stay stable. -->
  <div v-if="shownLoading" class="text-xs text-base-content/40 py-6 text-center">{{ t('common.loading') }}</div>
  <template v-else-if="shownDetail">
    <div class="flex items-center gap-2 flex-wrap text-xs mb-3">
      <span class="badge badge-ghost badge-xs">{{ shownDetail.type }}</span>
      <code class="bg-base-200 rounded px-1.5 py-0.5">{{ shownDetail.method ? shownDetail.method + ' ' : '' }}{{ shownDetail.endpoint }}</code>
      <span v-if="shownDetail.note" class="text-base-content/60" :title="shownDetail.note">{{ shownDetail.note }}</span>
    </div>

    <section v-for="sec in sections" :key="sec.key" class="mb-4" :data-testid="`api-detail-${sec.key}`">
      <div class="flex items-center gap-2 mb-1">
        <h4 class="font-semibold text-sm">{{ sec.title }}</h4>
        <span v-if="!sec.nodes.length" class="text-xs text-base-content/40">{{ t('apis.detailNoParams') }}</span>
      </div>
      <template v-if="sec.nodes.length">
        <div class="overflow-x-auto rounded border border-base-200 mb-2">
          <table class="table table-sm">
            <thead><tr><th>{{ t('apis.detailColName') }}</th><th>{{ t('apis.detailColType') }}</th><th class="w-14">{{ t('apis.detailColRequired') }}</th><th>{{ t('apis.detailColDesc') }}</th></tr></thead>
            <tbody>
              <tr v-for="n in flatten(sec.nodes)" :key="n.path">
                <td class="text-xs" :style="{ paddingLeft: `${8 + n.depth * 16}px` }">
                  <span :class="n.depth ? 'text-base-content/70' : 'font-medium'">{{ n.node.name }}</span>
                </td>
                <td>
                  <span class="badge badge-xs" :class="['object', 'array'].includes(n.node.type) ? 'badge-primary badge-outline' : 'badge-ghost'">{{ n.node.type }}</span>
                </td>
                <td><span v-if="n.node.required" class="badge badge-xs badge-error badge-outline">*</span></td>
                <td class="text-xs text-base-content/60">{{ n.node.description || '—' }}</td>
              </tr>
            </tbody>
          </table>
        </div>
        <details open>
          <summary class="text-xs text-base-content/50 cursor-pointer select-none">{{ t('apis.detailJsonPreview') }}</summary>
          <!-- eslint-disable-next-line vue/no-v-html — tokens come from our own JSON.stringify, escaped in highlightJson -->
          <pre
            class="text-xs bg-base-200 rounded p-2 mt-1 max-h-64 overflow-auto font-mono leading-relaxed"
            data-testid="api-detail-json"
            v-html="highlightJson(sec.sample)"
          ></pre>
        </details>
      </template>
    </section>
  </template>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '../../api/http'
import { paramRowsToNodes, nodesToSampleText, type ParamNode, type ParamRow } from '../../ui/knotSchema'
import { highlightJson } from '../../ui/jsonHighlight'

interface DetailRow {
  id: number
  name: string
  endpoint: string
  method: string
  type: string
  note: string | null
  parameters?: ParamRow[]
}

const props = defineProps<{
  apiId: number | null
  /** When provided, the parent owns the fetch (ApiDetailPanel needs the name for its title). */
  detail?: DetailRow | null
  loading?: boolean
}>()

const { t } = useI18n()
const ownDetail = ref<DetailRow | null>(null)
const ownLoading = ref(false)
const parentOwns = computed(() => props.detail !== undefined)

const shownDetail = computed(() => (parentOwns.value ? props.detail : ownDetail.value))
const shownLoading = computed(() => (parentOwns.value ? !!props.loading : ownLoading.value))

watch(
  () => props.apiId,
  async (id) => {
    if (parentOwns.value || !id) return
    ownLoading.value = true
    ownDetail.value = null
    try {
      const { data } = await api.get(`/knot/apis/${id}`, { _silent: true })
      ownDetail.value = data?.data || data || null
    } catch {
      ownDetail.value = null
    } finally {
      ownLoading.value = false
    }
  },
  { immediate: true },
)

const sections = computed(() => [
  { key: 'request', title: t('apis.detailRequest'), nodes: paramRowsToNodes(shownDetail.value?.parameters || [], 'request') },
  { key: 'response', title: t('apis.detailResponse'), nodes: paramRowsToNodes(shownDetail.value?.parameters || [], 'response') },
].map((s) => ({ ...s, sample: nodesToSampleText(s.nodes) })))

// Flatten the tree for the table (depth drives indentation)
function flatten(nodes: ParamNode[], depth = 0, out: { node: ParamNode; depth: number; path: string }[] = []) {
  for (const n of nodes) {
    out.push({ node: n, depth, path: `${depth}:${n.name}` })
    if (n.children?.length) flatten(n.children, depth + 1, out)
  }
  return out
}
</script>
