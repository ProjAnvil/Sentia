<template>
  <!-- Settings → Chat Settings: the admin-owned organization baseline for chat
       agent tools. Read-only for members; explicit save/discard for admins. -->
  <section class="card bg-base-100 shadow-sm" data-testid="chat-settings-page">
    <div class="card-body p-4 gap-4">
      <div>
        <h1 class="text-base font-semibold">{{ t('settings.chatSettings.title') }}</h1>
        <p class="text-xs text-base-content/50">{{ t('settings.chatSettings.subtitle') }}</p>
      </div>

      <div class="alert alert-info text-xs" role="note">
        <div class="flex flex-col gap-1">
          <span>{{ t('settings.chatSettings.policyHint') }}</span>
          <span>{{ t('settings.chatSettings.effectHint') }}</span>
          <span>{{ t('settings.chatSettings.scopeNote') }}</span>
        </div>
      </div>
      <div v-if="!isAdmin" role="status" class="alert alert-warning text-xs" data-testid="chat-settings-admin-only">
        {{ t('settings.chatSettings.adminOnly') }}
      </div>

      <div v-if="loading" class="skeleton h-48 w-full" data-testid="chat-settings-loading"></div>
      <div v-else-if="loadError" role="alert" class="alert alert-error text-sm" data-testid="chat-settings-error">
        <span>{{ loadError }}</span>
        <button type="button" class="btn btn-xs btn-outline" @click="load">{{ t('settings.chatSettings.retry') }}</button>
      </div>
      <template v-else>
        <div class="flex flex-col gap-5">
          <section v-for="group in groups" :key="group.key">
            <h2 class="text-sm font-semibold">{{ group.title }}</h2>
            <p class="text-xs text-base-content/50 mb-2">{{ group.hint }}</p>
            <p v-if="!group.rows.length" class="text-xs text-base-content/40 py-4 text-center">
              {{ t('settings.chatSettings.empty') }}
            </p>
            <article
              v-for="row in group.rows"
              :key="row.name"
              class="border border-base-300 rounded-lg p-3 mb-2 flex flex-col gap-2"
              data-testid="chat-settings-row"
              :data-tool="row.name"
            >
              <div class="flex items-center gap-2 flex-wrap">
                <span class="font-mono text-sm">{{ row.name }}</span>
                <span class="badge badge-xs badge-ghost">
                  {{ row.risk === 'write' ? t('settings.chatSettings.riskWrite') : t('settings.chatSettings.riskReadonly') }}
                </span>
                <span v-if="row.override" class="badge badge-xs badge-warning" data-testid="chat-settings-override">
                  {{ t('settings.chatSettings.custom') }}
                </span>
                <span class="text-xs text-base-content/50 ml-auto">
                  {{ t('settings.chatSettings.defaultLabel', { policy: policyLabel(row.default) }) }}
                </span>
              </div>
              <p class="text-xs text-base-content/60">{{ row.description }}</p>
              <div class="join self-start" role="group" :aria-label="t('settings.chatSettings.policyLabel')">
                <button
                  v-for="p in policies"
                  :key="p"
                  type="button"
                  class="join-item btn btn-xs"
                  :class="row.effective === p ? 'btn-primary' : 'btn-ghost'"
                  :data-testid="`chat-settings-policy-${p}`"
                  :aria-pressed="row.effective === p"
                  :disabled="!isAdmin || saving"
                  @click="choose(row, p)"
                >{{ policyLabel(p) }}</button>
              </div>
            </article>
          </section>
        </div>

        <div class="flex items-center gap-2">
          <button
            v-if="isAdmin"
            type="button"
            class="btn btn-primary btn-sm"
            data-testid="chat-settings-save"
            :disabled="!dirty || saving"
            @click="save"
          >{{ saving ? t('settings.chatSettings.saving') : t('settings.chatSettings.save') }}</button>
          <button
            v-if="dirty"
            type="button"
            class="btn btn-ghost btn-sm"
            data-testid="chat-settings-discard"
            :disabled="saving"
            @click="load"
          >{{ t('settings.chatSettings.discard') }}</button>
        </div>
      </template>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, errMsg } from '../../api/http'
import { toast } from '../../ui/feedback'
import { useAuth } from '../../stores/auth'

const { t } = useI18n()
const auth = useAuth()
const isAdmin = computed(() => !!auth.user?.is_admin)
const loading = ref(true)
const saving = ref(false)
const loadError = ref('')

type Policy = 'ask' | 'allow' | 'deny'
interface PolicyRow {
  name: string
  description: string
  risk: string
  default: string
  override: string
  effective: string
}
const policies: Policy[] = ['ask', 'allow', 'deny']
const rows = ref<PolicyRow[]>([])
const saved = ref<PolicyRow[]>([])

function clone(list: PolicyRow[]): PolicyRow[] {
  return list.map((r) => ({ ...r }))
}
function policyLabel(p: string): string {
  return t(`settings.chatSettings.policy_${p}`) as string
}

const groups = computed(() => [
  {
    key: 'write',
    title: t('settings.chatSettings.groupWrite'),
    hint: t('settings.chatSettings.askDesc'),
    rows: rows.value.filter((r) => r.risk === 'write'),
  },
  {
    key: 'readonly',
    title: t('settings.chatSettings.groupReadonly'),
    hint: t('settings.chatSettings.allowDesc'),
    rows: rows.value.filter((r) => r.risk !== 'write'),
  },
])
const dirty = computed(() =>
  rows.value.some((r) => r.effective !== saved.value.find((s) => s.name === r.name)?.effective),
)

async function load() {
  loading.value = true
  loadError.value = ''
  try {
    const { data } = await api.get('/chat/tool-policies', { _silent: true })
    const list = (data.policies || []) as PolicyRow[]
    rows.value = clone(list)
    saved.value = clone(list)
  } catch (e) {
    loadError.value = t('settings.chatSettings.loadFailed', { msg: errMsg(e) })
  } finally {
    loading.value = false
  }
}

function choose(row: PolicyRow, policy: Policy) {
  if (!isAdmin.value || saving.value || row.effective === policy) return
  row.effective = policy
}

async function save() {
  if (!isAdmin.value || saving.value || !dirty.value) return
  saving.value = true
  try {
    for (const row of rows.value) {
      const before = saved.value.find((s) => s.name === row.name)
      if (!before || before.effective === row.effective) continue
      // Sending "" clears the baseline so the manifest default applies again.
      await api.put(
        '/chat/tool-policies',
        { tool: row.name, policy: row.effective === row.default ? '' : row.effective },
        { _silent: true },
      )
    }
    toast(t('settings.chatSettings.savedToast'), 'success')
    await load()
  } catch (e) {
    toast(t('settings.chatSettings.saveFailed', { msg: errMsg(e) }), 'error')
    // A partial save is possible; reload so the UI matches the stored baseline.
    await load()
  } finally {
    saving.value = false
  }
}

onMounted(load)
</script>
