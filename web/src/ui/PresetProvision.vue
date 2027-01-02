<template>
  <!-- PresetProvision (UI spec §4.2): five role cards + created list with
       plaintext passwords. No password element lives on the cards — the server
       generates on provision and echoes it once, we render it inline.
       Dual host: /onboard step and the members-page modal. -->
  <div class="flex flex-col gap-6">
    <div>
      <h2 class="card-title text-lg font-semibold">{{ t('preset.title') }}</h2>
      <p class="text-xs text-base-content/60 mt-1">{{ t('preset.hint') }}</p>
    </div>

    <div data-testid="preset-grid" class="grid grid-cols-12 cols-1 md:grid-cols-12 md:cols-2 lg:grid-cols-12 lg:cols-3 gap-3">
      <div
        v-for="p in PRESETS"
        :key="p.key"
        :data-testid="`preset-card-${p.key}`"
        class="card card-compact bg-base-100 shadow-sm"
      >
        <div class="card-body gap-2">
          <div class="flex items-center gap-2">
            <component :is="iconFor(p.key)" class="w-5 h-5 text-base-content/70" aria-hidden="true" />
            <span class="font-medium">{{ t(`preset.role.${p.key}`) }}</span>
          </div>
          <div class="flex gap-2 flex-wrap">
            <span v-for="g in p.groups" :key="g" class="badge badge-ghost badge-sm">{{ t(`group.${g}`) }}</span>
          </div>
          <p v-if="p.key === 'development'" class="text-xs text-base-content/50">{{ t('preset.roleIncludeArchitect') }}</p>

          <input
            v-model="cards[p.key].name"
            class="input input-bordered input-sm w-full"
            :aria-label="t('preset.name')"
          />
          <input
            v-model="cards[p.key].email"
            type="email"
            class="input input-bordered input-sm w-full"
            :class="{ 'input-error': cards[p.key].err }"
            :placeholder="t('preset.emailPh')"
            :aria-label="t('preset.email')"
            :data-testid="`preset-email-input-${p.key}`"
          />
          <p
            v-if="cards[p.key].err"
            :data-testid="`preset-email-error-${p.key}`"
            class="text-xs text-error"
            role="alert"
          >{{ cards[p.key].err }}</p>

          <button
            class="btn btn-xs btn-outline w-full"
            :disabled="!validEmail(cards[p.key].email) || cards[p.key].busy"
            :data-testid="`preset-provision-${p.key}`"
            @click="provision(p.key)"
          >
            <span v-if="cards[p.key].busy" class="loading loading-spinner loading-xs" aria-hidden="true"></span>
            {{ t('preset.provision') }}
          </button>
        </div>
      </div>
    </div>

    <div>
      <h3 class="font-semibold">{{ t('preset.createdTitle', { n: created.length }) }}</h3>
      <p class="text-xs text-base-content/50 mb-2">{{ t('preset.createdHint') }}</p>
      <p v-if="!created.length" data-testid="preset-created-empty" class="text-sm text-base-content/50 py-4 text-center border border-dashed border-base-300 rounded">
        {{ t('preset.emptyCreated') }}
      </p>
      <table v-else data-testid="preset-created-list" class="table table-zebra table-sm">
        <tbody>
          <tr v-for="(row, i) in created" :key="row.id" :data-testid="`preset-created-row-${i}`">
            <td>{{ row.name }}</td>
            <td class="text-base-content/70">{{ row.email }}</td>
            <td class="font-mono text-xs" :data-testid="`preset-password-${i}`">{{ row.password }}</td>
            <td class="whitespace-nowrap">
              <button class="btn btn-xs btn-ghost" :data-testid="`preset-password-copy-${i}`" @click="copy(row.password)">
                {{ t('common.copy') }}
              </button>
              <button class="btn btn-xs btn-ghost" :data-testid="`preset-password-regen-${i}`" :disabled="regenBusy.has(row.id)" @click="regen(row)">
                {{ t('preset.regen') }}
              </button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <div class="flex justify-end">
      <button
        class="btn btn-primary"
        :disabled="!created.length"
        data-testid="preset-finish"
        @click="$emit('finish', created)"
      >
        {{ t('preset.finish') }} →
      </button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { onMounted, reactive } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, errMsg } from '../api/http'
import { toast } from './feedback'
import { copyText } from './clipboard'
import { PRESETS, type RolePreset, type ProvisionedUser } from './presets'
import PresetIcons from './PresetIcons'

const { t } = useI18n()

// Display names come pre-filled per role and stay editable (UI spec §4.2, M4).
const cards = reactive(
  Object.fromEntries(
    PRESETS.map((p) => [p.key, { name: t(`preset.role.${p.key}`), email: '', busy: false, err: '' }]),
  ) as Record<RolePreset['key'], { name: string; email: string; busy: boolean; err: string }>,
)

const created = reactive([]) as ProvisionedUser[]
// transient regen-busy guard per row id
const regenBusy = reactive(new Set<number>())

// Emails of members that already exist server-side (spec §5.2 step 2 dedupe,
// review M3): loaded once on mount; a load failure just downgrades to
// local-list dedupe (the server still rejects duplicates).
const existingEmails = reactive(new Set<string>())
onMounted(async () => {
  try {
    const { data } = await api.get('/users')
    for (const u of (data as Array<{ email: string }>) || []) existingEmails.add(u.email.toLowerCase())
  } catch {
    /* server-side unique constraint remains the backstop */
  }
})

const EMAIL_RE = /^[^\s@]+@[^\s@]+\.[^\s@]+$/
function validEmail(v: string): boolean {
  return EMAIL_RE.test(v.trim())
}

function iconFor(key: RolePreset['key']) {
  return PresetIcons[key]
}

async function provision(key: RolePreset['key']) {
  const card = cards[key]
  const email = card.email.trim()
  if (!validEmail(email)) return
  const known = created.some((r) => r.email === email) || existingEmails.has(email.toLowerCase())
  if (known) {
    card.err = t('preset.emailTaken')
    return
  }
  card.busy = true
  card.err = ''
  const preset = PRESETS.find((p) => p.key === key)
  try {
    // Server-side generation is the only path (spec §5.2): generate_password
    // makes the backend mint the mnemonic and echo it exactly once.
    const { data } = await api.post('/users', {
      email,
      name: card.name.trim() || t(`preset.role.${key}`),
      groups: preset?.groups ?? [],
      is_admin: false,
      generate_password: true,
    })
    // The create response carries the bare user (no groups field) — the row
    // reports the preset's groups (review I1).
    created.push({ id: data.id, email, name: data.name, groups: preset?.groups ?? [], password: data.initial_password })
    existingEmails.add(email.toLowerCase())
    card.email = ''
  } catch (e: any) {
    // The real server message wins (review M3): the taken-email copy is a
    // client-side dedupe affordance, not a guess at every 4xx.
    card.err = errMsg(e)
  } finally {
    card.busy = false
  }
}

async function regen(row: ProvisionedUser) {
  if (regenBusy.has(row.id)) return
  regenBusy.add(row.id)
  try {
    const { data } = await api.post(`/users/${row.id}/password`, { generate_password: true })
    row.password = data.initial_password
    toast(t('preset.regenDone'))
  } catch (e: any) {
    toast(errMsg(e), 'error', e?.code)
  } finally {
    regenBusy.delete(row.id)
  }
}

async function copy(text: string) {
  const ok = await copyText(text)
  toast(ok ? t('common.copied') : t('common.copyFailed'), ok ? 'success' : 'error')
}

defineEmits<{ finish: [rows: ProvisionedUser[]] }>()
</script>
