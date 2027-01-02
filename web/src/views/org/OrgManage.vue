<template>
  <!-- Org chart standalone page (tab redo 2026-11-20; promoted from Settings 2026-11-21):
       dual-pane drag tree replacing the old user-group checkbox table. lg+: independent-
       scroll grid columns (min-w-0 + overflow guards the flex/grid blowout); <lg: a
       members/structure tab pair plus a drawer-end node picker as the attach landing zone.
       Native HTML5 DnD only — daisyUI 5 ships no tree/drag components, no new npm deps.
       Read-only viewers (project admin, no org:write) get the tree alone: no members
       pane, no drag, a read-only badge in the tree header. -->
  <div class="drawer drawer-end min-w-0" :class="{ 'drawer-open': !!pickUser }">
    <input
      type="checkbox"
      class="drawer-toggle"
      :checked="!!pickUser"
      :aria-label="t('org.pickNodeTitle')"
      @change="pickUser = null"
    />
    <div class="drawer-content min-w-0">
      <!-- mobile pane switcher (<lg only): ARIA tabs like the page-level tab pattern.
           Read-only viewers (no org:write) get no members pane at all — the tree is
           their whole page, so the switcher is admin-write-only too. -->
      <div
        v-if="!isDesktop && canOrg"
        class="tabs tabs-bordered mb-3"
        role="tablist"
        :aria-label="t('org.mobileTabsLabel')"
        @keydown="onMobileTabKeydown"
      >
        <button role="tab" class="tab" :class="{ 'tab-active': mobilePane === 'members' }" :aria-selected="mobilePane === 'members'" :tabindex="mobilePane === 'members' ? 0 : -1" @click="mobilePane = 'members'">{{ t('org.mobileMembers') }}</button>
        <button role="tab" class="tab" :class="{ 'tab-active': mobilePane === 'structure' }" :aria-selected="mobilePane === 'structure'" :tabindex="mobilePane === 'structure' ? 0 : -1" @click="mobilePane = 'structure'">{{ t('org.mobileStructure') }}</button>
      </div>

      <div class="min-w-0" :class="isDesktop && canOrg ? 'grid grid-cols-12 gap-4' : ''">
        <section v-if="canOrg" v-show="isDesktop || mobilePane === 'members'" class="min-w-0 lg:col-span-5 min-h-0 lg:max-h-[calc(100dvh-10.5rem)] flex flex-col">
          <MembersPane
            :users="users"
            :loading="usersLoading"
            :error="usersError"
            :keyword="keyword"
            :tree="tree"
            :attach-counts="attachCounts"
            :can-write="canOrg"
            :denied-reason="orgDeniedText"
            :is-desktop="isDesktop"
            @search="onSearch"
            @retry="loadUsers(keyword.trim())"
            @drag-start="onDragStart"
            @drag-end="onDragEnd"
            @attach="(u, n) => doAttach(u, n)"
            @pick-node="(u) => (pickUser = u)"
            @invite="openInvite"
            @preset="presetDlg = true"
            @edit-groups="(u) => editGroups(u)"
            @reset-pwd="(u) => resetPwd(u)"
            @del="(u) => delUser(u)"
          />
        </section>

        <section v-show="isDesktop || mobilePane === 'structure' || !canOrg" class="min-w-0 lg:col-span-7 min-h-0 lg:max-h-[calc(100dvh-10.5rem)] flex flex-col">
          <div
            class="card bg-base-100 shadow-sm flex flex-col min-h-0 flex-1 transition-shadow"
            :class="dragUserId != null ? 'ring-1 ring-primary/30' : ''"
            data-testid="org-tree-pane"
          >
            <!-- fixed header: title (+ read-only badge) + lead legend + new-root action -->
            <div class="p-3 border-b border-base-300 flex items-center gap-2 flex-wrap">
              <h3 class="font-semibold text-sm shrink-0">{{ t('org.treeTitle') }}</h3>
              <!-- read-only state announcement (2026-11-21): project admins see the tree
                   but hold no org:write — the badge says "look, don't edit" instead of a
                   page of grayed buttons with no explanation -->
              <span v-if="!canOrg" class="badge badge-ghost badge-xs shrink-0" data-testid="org-readonly-badge">{{ t('org.readonlyBadge') }}</span>
              <div class="flex items-center gap-2 min-w-0" data-testid="org-lead-legend">
                <span class="badge badge-primary badge-soft badge-xs shrink-0">{{ t('org.legendLead') }}</span>
                <span class="text-xs text-base-content/60 truncate">{{ t('org.legendText') }}</span>
              </div>
              <DeniedButton
                class="btn btn-primary btn-xs ml-auto shrink-0"
                :denied="!canOrg"
                :denied-reason="orgDeniedText"
                data-testid="org-new-root"
                @click="openCreate(null)"
              >{{ t('org.newRoot') }}</DeniedButton>
            </div>
            <div class="flex-1 min-h-0 overflow-y-auto p-2">
              <div v-if="loading" class="flex flex-col gap-2 p-1">
                <div v-for="i in 4" :key="i" class="skeleton h-8 w-full"></div>
              </div>
              <ErrorState v-else-if="error" :error="error" @retry="reload" />
              <div v-else-if="!tree.length" class="text-center py-8" data-testid="org-tree-empty">
                <div class="text-sm text-base-content/50 mb-1">{{ t('org.emptyTree') }}</div>
                <div class="text-xs text-base-content/40 mb-4">{{ t('org.emptyTreeHint') }}</div>
                <DeniedButton
                  class="btn btn-primary btn-sm btn-outline min-h-10"
                  :denied="!canOrg"
                  :denied-reason="orgDeniedText"
                  data-testid="org-tree-empty-create"
                  @click="openCreate(null)"
                >{{ t('org.newRoot') }}</DeniedButton>
              </div>
              <OrgNodeTree v-else :nodes="tree" :can-write="canOrg" :denied-title="orgDeniedText" :collapsed="collapsedSet" :drop="drop" :loading-members-ids="loadingMembersIds" />
            </div>
          </div>
        </section>
      </div>
    </div>

    <!-- <lg attach landing zone: drawer-end node picker (the desktop inline dropdown lives
         in each member row; the drawer is the touch counterpart) -->
    <div class="drawer-side z-30">
      <div class="drawer-overlay" @click="pickUser = null"></div>
      <aside class="bg-base-100 min-h-full w-72 p-3 flex flex-col gap-2" :aria-label="t('org.pickNodeTitle')">
        <div class="flex items-center gap-2">
          <h4 class="font-semibold text-sm flex-1 truncate">{{ pickUser ? pickUser.name : '' }}</h4>
          <button class="btn btn-ghost btn-xs btn-square" :aria-label="t('common.close')" @click="pickUser = null">✕</button>
        </div>
        <div class="text-xs text-base-content/50">{{ t('org.pickNodeTitle') }}</div>
        <ul class="menu menu-sm flex-nowrap p-0 gap-2 overflow-y-auto">
          <li v-if="!flatNodes.length"><span class="text-xs text-base-content/40">{{ t('org.emptyTree') }}</span></li>
          <li v-for="n in flatNodes" :key="n.id">
            <button
              class="text-sm"
              :data-testid="`org-drawer-item-${n.id}`"
              @click="pickUser && doAttach(pickUser, n); pickUser = null"
            >
              <span class="truncate inline-block" :style="{ paddingLeft: n.depth * 12 + 'px' }">
                <span v-if="n.type === 'group'" class="badge badge-ghost badge-xs mr-1">{{ t('org.typeGroup') }}</span>{{ n.name }}
              </span>
            </button>
          </li>
        </ul>
      </aside>
    </div>
  </div>

  <!-- create node (root or child) -->
  <AppModal :open="createDlg.open" :title="createDlg.parent ? t('org.createChildTitle', { name: createDlg.parent.name }) : t('org.createRootTitle')" data-testid="org-create-modal" @close="createDlg.open = false">
    <fieldset class="fieldset">
      <legend class="fieldset-legend">{{ t('org.nameLabel') }}<span class="text-error" aria-hidden="true">*</span></legend>
      <input v-model="createDlg.name" class="input input-bordered w-full" :aria-invalid="!createDlg.name.trim() && createTouched" data-testid="org-create-name" @keyup.enter="saveCreate" />
      <p v-if="!createDlg.name.trim() && createTouched" class="text-xs text-error mt-1" role="alert">{{ t('org.errNameRequired') }}</p>
    </fieldset>
    <fieldset class="fieldset">
      <legend class="fieldset-legend">{{ t('org.typeLabel') }}</legend>
      <div class="flex gap-3">
        <label class="label cursor-pointer gap-2">
          <input v-model="createDlg.type" type="radio" class="radio radio-sm" value="department" data-testid="org-create-type-department" />
          <span class="label-text text-sm">{{ t('org.typeDepartment') }}</span>
        </label>
        <label class="label cursor-pointer gap-2">
          <input v-model="createDlg.type" type="radio" class="radio radio-sm" value="group" data-testid="org-create-type-group" />
          <span class="label-text text-sm">{{ t('org.typeGroup') }}</span>
        </label>
      </div>
    </fieldset>
    <fieldset v-if="createDlg.parent" class="fieldset">
      <legend class="fieldset-legend">{{ t('org.parentLabel') }}</legend>
      <div class="text-sm text-base-content/60">{{ createDlg.parent.name }}</div>
    </fieldset>
    <div class="modal-action">
      <button class="btn" @click="createDlg.open = false">{{ t('common.cancel') }}</button>
      <button class="btn btn-primary" :disabled="saving" data-testid="org-create-save" @click="saveCreate">
        <span v-if="saving" class="loading loading-spinner loading-sm"></span>{{ t('org.save') }}
      </button>
    </div>
  </AppModal>

  <!-- rename node -->
  <AppModal :open="renameDlg.open" :title="renameDlg.node ? t('org.renameTitle', { name: renameDlg.node.name }) : ''" data-testid="org-rename-modal" @close="renameDlg.open = false">
    <fieldset class="fieldset">
      <legend class="fieldset-legend">{{ t('org.nameLabel') }}<span class="text-error" aria-hidden="true">*</span></legend>
      <input v-model="renameDlg.name" class="input input-bordered w-full" :aria-invalid="!renameDlg.name.trim() && renameTouched" data-testid="org-rename-name" @keyup.enter="saveRename" />
      <p v-if="!renameDlg.name.trim() && renameTouched" class="text-xs text-error mt-1" role="alert">{{ t('org.errNameRequired') }}</p>
    </fieldset>
    <div class="modal-action">
      <button class="btn" @click="renameDlg.open = false">{{ t('common.cancel') }}</button>
      <button class="btn btn-primary" :disabled="saving" data-testid="org-rename-save" @click="saveRename">
        <span v-if="saving" class="loading loading-spinner loading-sm"></span>{{ t('org.save') }}
      </button>
    </div>
  </AppModal>

  <!-- move node: single-select target; self + descendants excluded (cycle guard UX),
       the "(as root)" entry sends parent_id 0 -->
  <AppModal :open="moveDlg.open" :title="moveDlg.node ? t('org.moveTitle', { name: moveDlg.node.name }) : ''" data-testid="org-move-modal" @close="moveDlg.open = false">
    <p class="text-xs text-base-content/50 -mt-1 mb-2">{{ t('org.moveHint') }}</p>
    <div class="max-h-72 overflow-y-auto rounded border border-base-200 p-2 flex flex-col gap-2" role="radiogroup" :aria-label="t('org.parentLabel')">
      <label class="label cursor-pointer justify-start gap-2 py-1">
        <input v-model="moveDlg.target" type="radio" class="radio radio-sm" :value="ROOT_TARGET" data-testid="org-move-target-root" />
        <span class="label-text text-sm">{{ t('org.moveRoot') }}</span>
      </label>
      <label v-for="n in moveCandidates" :key="n.id" class="label cursor-pointer justify-start gap-2 py-1">
        <input v-model="moveDlg.target" type="radio" class="radio radio-sm" :value="n.id" :data-testid="`org-move-target-${n.id}`" />
        <span class="label-text text-sm truncate" :style="{ paddingLeft: n.depth * 12 + 'px' }">
          <span v-if="n.type === 'group'" class="badge badge-ghost badge-xs mr-1">{{ t('org.typeGroup') }}</span>{{ n.name }}
        </span>
      </label>
    </div>
    <div class="modal-action">
      <button class="btn" @click="moveDlg.open = false">{{ t('common.cancel') }}</button>
      <button class="btn btn-primary" :disabled="saving || moveDlg.target === undefined" data-testid="org-move-save" @click="saveMove">
        <span v-if="saving" class="loading loading-spinner loading-sm"></span>{{ t('org.save') }}
      </button>
    </div>
  </AppModal>

  <!-- Invite member (onboarding UI spec §4.5, restored 2026-11-20): autogen by
       default, manual password in an advanced fold; success reveals the plaintext
       exactly once before the modal closes. -->
  <AppModal :open="inviteDlg" :title="t('org.invite')" data-testid="org-invite-modal" @close="closeInvite">
    <div v-if="!createdCred" class="flex flex-col gap-3">
      <p class="text-xs text-base-content/40 -mt-2">{{ t('org.requiredHint') }}</p>
      <fieldset class="fieldset">
        <legend class="fieldset-legend">{{ t('org.email') }}<span class="text-error" aria-hidden="true">*</span></legend>
        <input
          v-model="inviteForm.email"
          class="input input-bordered w-full"
          :class="{ 'input-error': inviteErrors.email }"
          :aria-invalid="!!inviteErrors.email"
          data-testid="org-invite-email-input"
        />
        <p v-if="inviteErrors.email" class="text-xs text-error mt-1" role="alert">{{ t('org.errEmail') }}</p>
      </fieldset>
      <fieldset class="fieldset">
        <legend class="fieldset-legend">{{ t('org.name') }}<span class="text-error" aria-hidden="true">*</span></legend>
        <input
          v-model="inviteForm.name"
          class="input input-bordered w-full"
          :class="{ 'input-error': inviteErrors.name }"
          :aria-invalid="!!inviteErrors.name"
          data-testid="org-invite-name-input"
        />
        <p v-if="inviteErrors.name" class="text-xs text-error mt-1" role="alert">{{ t('org.errName') }}</p>
      </fieldset>
      <fieldset class="fieldset border-t border-base-200 pt-2">
        <label class="label cursor-pointer gap-2 justify-start" data-testid="org-invite-autogen-toggle">
          <input v-model="autoGen" type="checkbox" class="toggle toggle-sm" />
          <span class="label-text text-sm">{{ t('org.inviteAutoGenLabel') }}</span>
          <span class="label-text text-xs text-base-content/50">{{ t('org.inviteAutoGen') }}</span>
        </label>
      </fieldset>
      <fieldset v-if="!autoGen" class="fieldset">
        <legend class="fieldset-legend text-xs">{{ t('org.inviteManualAdvanced') }}</legend>
        <input
          v-model="inviteForm.password"
          type="password"
          class="input input-bordered w-full"
          :class="{ 'input-error': inviteErrors.password }"
          :aria-invalid="!!inviteErrors.password"
          data-testid="org-invite-manual-input"
        />
        <p v-if="inviteErrors.password" class="text-xs text-error mt-1" role="alert">{{ t('org.errPassword') }}</p>
      </fieldset>
      <fieldset class="fieldset">
        <legend class="fieldset-legend">{{ t('org.groups') }}</legend>
        <div class="flex gap-3 flex-wrap">
          <label v-for="g in groupNames" :key="g" class="label cursor-pointer gap-2">
            <input v-model="inviteForm.groups" type="checkbox" class="checkbox checkbox-sm" :value="g" />
            <span class="label-text text-sm">{{ g }}</span>
          </label>
        </div>
      </fieldset>
    </div>

    <!-- created state: the generated credentials show exactly once here -->
    <div v-else class="flex flex-col gap-3" data-testid="org-invite-created">
      <div role="status" class="alert alert-success text-sm">
        <span>{{ t('org.inviteCreatedHint') }}</span>
      </div>
      <table class="table table-sm">
        <tbody>
          <tr>
            <td class="w-24">{{ t('org.email') }}</td>
            <td>{{ createdCred.email }}</td>
          </tr>
          <tr>
            <td>{{ t('org.initialPassword') }}</td>
            <td class="font-mono text-xs" data-testid="org-invite-created-password">{{ createdCred.password }}</td>
          </tr>
        </tbody>
      </table>
      <button class="btn btn-outline btn-sm w-full" @click="copyCreated">{{ t('common.copy') }}</button>
    </div>

    <div class="modal-action">
      <button class="btn" @click="closeInvite">{{ createdCred ? t('common.ok') : t('common.cancel') }}</button>
      <button v-if="!createdCred" class="btn btn-primary" :disabled="saving" data-testid="org-invite-create" @click="saveInvite">
        <span v-if="saving" class="loading loading-spinner loading-sm"></span>{{ t('org.save') }}
      </button>
    </div>
  </AppModal>

  <!-- Provision by role (onboarding spec UI §4.4): the preset panel in a modal
       host — the re-entry point after the wizard was skipped. -->
  <AppModal :open="presetDlg" :title="t('org.presetBtn')" @close="presetDlg = false">
    <!-- v-if: AppModal renders its slot even when closed — mounting PresetProvision
         eagerly would fire its member-draft loads on every org-page visit -->
    <PresetProvision v-if="presetDlg" @finish="onPresetFinish" />
  </AppModal>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, provide, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '../../api/http'
import {
  attachMember,
  collectSubtreeIds,
  createOrgNode,
  deleteOrgNode,
  detachMember,
  fetchNodeMembers,
  fetchOrgTree,
  flattenOrgTree,
  countAttachments,
  setMemberLead,
  updateOrgNode,
  type OrgMember,
  type OrgNode,
  type OrgNodeType,
} from '../../api/org'
import { toast, confirmDialog, promptDialog } from '../../ui/feedback'
import { useAsyncPage } from '../../ui/useAsyncPage'
import { useMediaQuery } from '../../ui/useMediaQuery'
import { rbacDeniedText } from '../../ui/labels'
import { useForm } from '../../ui/useForm'
import { copyText } from '../../ui/clipboard'
import { useAuth } from '../../stores/auth'
import AppModal from '../../ui/AppModal.vue'
import ErrorState from '../../ui/ErrorState.vue'
import DeniedButton from '../../ui/DeniedButton.vue'
import PresetProvision from '../../ui/PresetProvision.vue'
import MembersPane, { type OrgUserRow } from './MembersPane.vue'
import OrgNodeTree from './OrgNodeTree.vue'
import { ORG_TREE_ACTIONS } from './treeContext'

const { t } = useI18n()
const auth = useAuth()
const canOrg = computed(() => auth.can('org:write'))
const orgDeniedText = rbacDeniedText(['org:write'])

// ---------- tree state (four-state contract: skeleton / error+retry / empty guide / data) ----------
const { data, loading, error, reload } = useAsyncPage<OrgNode[]>(async () => fetchOrgTree(true, true))
const tree = computed<OrgNode[]>(() => data.value || [])

// collapsed-id set (absence = expanded): new/reloaded nodes stay expanded, the user's
// collapses survive every reload. Vue 3 tracks Set mutations inside refs natively.
const collapsedSet = ref(new Set<number>())
const loadingMembersIds = ref(new Set<number>())

// ---------- member list + debounced server search (GET /users?search=; no params when empty) ----------
const keyword = ref('')
const users = ref<OrgUserRow[]>([])
const usersLoading = ref(true)
const usersError = ref<unknown>(null)
let userSeq = 0
let searchTimer: ReturnType<typeof setTimeout> | undefined

async function loadUsers(kw: string) {
  const my = ++userSeq
  usersLoading.value = true
  usersError.value = null
  try {
    const { data: rows } = await api.get('/users', { params: kw ? { search: kw } : {}, _silent: true })
    if (my !== userSeq) return
    users.value = (rows || []) as OrgUserRow[]
  } catch (e) {
    if (my !== userSeq) return
    usersError.value = e
  } finally {
    if (my === userSeq) usersLoading.value = false
  }
}

function onSearch(kw: string) {
  keyword.value = kw
  if (searchTimer) clearTimeout(searchTimer)
  // clearing the box refetches immediately (server mode reset); typing debounces 300ms
  searchTimer = setTimeout(() => loadUsers(kw.trim()), kw ? 300 : 0)
}
// Read-only viewers (project admin: material:write, no org:write, no feature:read)
// must not fire the members-pane requests at all — GET /users would 403 and spam the
// audit log. The pane is not rendered for them; the tree (whitelisted read) is the page.
// Watch (not onMounted): a fresh /org deep link races fetchMe — canOrg is still false
// at mount and flips once /auth/me lands, so the initial load must ride the flip.
let usersLoaded = false
watch(canOrg, (ok) => {
  if (ok && !usersLoaded) {
    usersLoaded = true
    loadUsers('')
  }
}, { immediate: true })
onUnmounted(() => { if (searchTimer) clearTimeout(searchTimer) })

const flatNodes = computed(() => flattenOrgTree(tree.value))
const attachCounts = computed(() => countAttachments(tree.value))

// ---------- responsive shell ----------
const isDesktop = useMediaQuery('(min-width: 1024px)', true)
const mobilePane = ref<'members' | 'structure'>('members')
const MOBILE_TABS = ['members', 'structure'] as const
function onMobileTabKeydown(e: KeyboardEvent) {
  const idx = MOBILE_TABS.indexOf(mobilePane.value)
  const delta = e.key === 'ArrowRight' ? 1 : e.key === 'ArrowLeft' ? -1 : 0
  if (!delta) return
  e.preventDefault()
  const list = e.currentTarget as HTMLElement
  mobilePane.value = MOBILE_TABS[(idx + delta + MOBILE_TABS.length) % MOBILE_TABS.length]
  requestAnimationFrame(() => list?.querySelector<HTMLElement>('[tabindex="0"]')?.focus())
}
// <lg attach landing zone (drawer-end); desktop rows use the inline dropdown instead
const pickUser = ref<OrgUserRow | null>(null)

// ---------- HTML5 DnD ----------
// Custom MIME marks Sentia member drags (dragover can only read types, not data —
// text/plain would also match plain text-selection drags).
const DRAG_MIME = 'application/x-sentia-user'
const dragUserId = ref<number | null>(null)
const drop = reactive<{ id: number | null; ok: boolean }>({ id: null, ok: false })

function onDragStart(user: OrgUserRow, e: DragEvent) {
  dragUserId.value = user.id
  e.dataTransfer?.setData(DRAG_MIME, String(user.id))
  e.dataTransfer?.setData('text/plain', String(user.id))
  if (e.dataTransfer) e.dataTransfer.effectAllowed = 'copy'
}
function onDragEnd() {
  dragUserId.value = null
  drop.id = null
}
const attachedTo = (node: OrgNode, uid: number | null) =>
  uid != null && (node.members || []).some((m) => m.user_id === uid)

function nodeDragOver(node: OrgNode, e: DragEvent) {
  if (!canOrg.value) return // error prevention over error toasts: no drop affordance for read-only viewers
  if (dragUserId.value == null && !Array.from(e.dataTransfer?.types || []).includes(DRAG_MIME)) return
  const uid = dragUserId.value
  drop.id = node.id
  drop.ok = !attachedTo(node, uid)
  if (drop.ok) {
    // only an allowed drop is droppable: an already-attached user shows the dashed
    // error ring and the drop never fires
    e.preventDefault()
    if (e.dataTransfer) e.dataTransfer.dropEffect = 'copy'
  }
}
function nodeDragLeave(node: OrgNode) {
  if (drop.id === node.id) drop.id = null
}
async function nodeDrop(node: OrgNode, e: DragEvent) {
  if (!canOrg.value) return
  e.preventDefault()
  const raw = e.dataTransfer?.getData(DRAG_MIME) || (dragUserId.value != null ? String(dragUserId.value) : '')
  const uid = Number(raw)
  drop.id = null
  dragUserId.value = null
  if (!uid || attachedTo(node, uid)) return
  const user = users.value.find((u) => u.id === uid)
  if (!user) return
  await doAttach(user, node, { undoable: true })
}

// ---------- attach / detach / lead ----------
interface UserLike { id: number; name: string }

async function doAttach(user: UserLike, node: OrgNode, opts: { undoable?: boolean } = {}) {
  if (!canOrg.value) return
  try {
    await attachMember(node.id, user.id)
    if (opts.undoable) {
      toast(t('org.attachedToast', { user: user.name, node: node.name }), 'success', {
        duration: 10000,
        // Undo = the mirror-image detach (10s window, P2-3 toast action slot)
        action: { label: t('org.undo'), onClick: () => { void doDetach(user, node) } },
      })
    } else {
      toast(t('org.attachedToast', { user: user.name, node: node.name }), 'success')
    }
  } catch { /* interceptor toasts (ORG_ATTACHMENT_REQUIRED / ORG_MEMBERSHIP_LIMIT …) */ }
  finally { void reload() }
}

async function doDetach(user: UserLike, node: OrgNode) {
  try {
    await detachMember(node.id, user.id)
    toast(t('org.detachedToast', { user: user.name, node: node.name }), 'success')
  } catch { /* interceptor toasts */ }
  finally { void reload() }
}

async function leadToggle(node: OrgNode, member: { user_id: number; name: string; is_lead: boolean }, isLead: boolean) {
  try {
    await setMemberLead(node.id, member.user_id, isLead)
    // no success toast: the badge flip + lead_count on the node row are the feedback
  } catch { /* interceptor toasts; reload rolls the checkbox back to server truth */ }
  finally { void reload() }
}

/** “view all” on members_truncated nodes: append next page from the paginated endpoint. */
async function loadAllMembers(node: OrgNode) {
  loadingMembersIds.value.add(node.id)
  try {
    const loaded = (node.members || []).length
    const page = await fetchNodeMembers(node.id, 50, loaded)
    node.members = [...(node.members || []), ...page.items]
    node.members_truncated = node.members.length < page.total
  } catch { /* interceptor toasts */ }
  finally { loadingMembersIds.value.delete(node.id) }
}

// ---------- node CRUD dialogs ----------
const saving = ref(false)
const createTouched = ref(false)
const renameTouched = ref(false)
const createDlg = reactive<{ open: boolean; parent: OrgNode | null; name: string; type: OrgNodeType }>({
  open: false, parent: null, name: '', type: 'department',
})
const renameDlg = reactive<{ open: boolean; node: OrgNode | null; name: string }>({ open: false, node: null, name: '' })
// target: undefined = nothing picked yet; ROOT_TARGET (0) = move to the root level —
// the backend PUT reads parent_id as a plain number where 0 addresses the roots
const ROOT_TARGET = 0
const moveDlg = reactive<{ open: boolean; node: OrgNode | null; target: number | undefined }>({
  open: false, node: null, target: undefined,
})
const moveCandidates = computed<Array<OrgNode & { depth: number }>>(() => {
  if (!moveDlg.node) return []
  const excluded = collectSubtreeIds(tree.value, moveDlg.node.id)
  return flattenOrgTree(tree.value).filter((n) => !excluded.has(n.id))
})

function openCreate(parent: OrgNode | null) {
  createDlg.open = true
  createDlg.parent = parent
  createDlg.name = ''
  createDlg.type = 'department'
  createTouched.value = false
}
async function saveCreate() {
  createTouched.value = true
  if (!createDlg.name.trim()) return
  saving.value = true
  try {
    await createOrgNode({ name: createDlg.name.trim(), parent_id: createDlg.parent?.id ?? 0, type: createDlg.type })
    toast(t('org.createdToast'), 'success')
    createDlg.open = false
    if (createDlg.parent) collapsedSet.value.delete(createDlg.parent.id)
  } catch { /* interceptor toasts (ORG_NODE_DUPLICATE_NAME / ORG_NODE_DEPTH_EXCEEDED …) */ }
  finally {
    saving.value = false
    void reload()
  }
}

function openRename(node: OrgNode) {
  renameDlg.open = true
  renameDlg.node = node
  renameDlg.name = node.name
  renameTouched.value = false
}
async function saveRename() {
  renameTouched.value = true
  if (!renameDlg.node || !renameDlg.name.trim()) return
  saving.value = true
  try {
    await updateOrgNode(renameDlg.node.id, { name: renameDlg.name.trim() })
    toast(t('org.renamedToast'), 'success')
    renameDlg.open = false
  } catch { /* interceptor toasts */ }
  finally {
    saving.value = false
    void reload()
  }
}

function openMove(node: OrgNode) {
  moveDlg.open = true
  moveDlg.node = node
  moveDlg.target = undefined
}
async function saveMove() {
  if (!moveDlg.node || moveDlg.target === undefined) return
  saving.value = true
  try {
    await updateOrgNode(moveDlg.node.id, { parent_id: moveDlg.target })
    toast(t('org.movedToast'), 'success')
    moveDlg.open = false
  } catch { /* interceptor toasts (ORG_NODE_CYCLE / ORG_NODE_DEPTH_EXCEEDED …) */ }
  finally {
    saving.value = false
    void reload()
  }
}

async function removeNode(node: OrgNode) {
  if (!(await confirmDialog(t('org.confirmDelete', { name: node.name }), undefined, { tone: 'danger' }))) return
  try {
    await deleteOrgNode(node.id)
    toast(t('org.deletedToast'), 'success')
  } catch { /* interceptor toasts (ORG_NODE_HAS_CHILDREN …) */ }
  finally { void reload() }
}

// ---------- member management (restored 2026-11-20 from the pre-redo users tab) ----------
// Role-group list for the invite modal + the edit-groups diff loop; org structure
// nodes are NOT here — permission groups (groups_) and the org tree stay separate.
const groupNames = ref<string[]>([])

const inviteDlg = ref(false)
const presetDlg = ref(false)
const autoGen = ref(true)
const createdCred = ref<{ email: string; password: string } | null>(null)
const { form: inviteForm, errors: inviteErrors, run: runInvite, reset: resetInvite } = useForm(
  {
    email: [{ type: 'required', msg: 'email' }],
    name: [{ type: 'required', msg: 'name' }],
    // autogen (default) skips the password input entirely — the rule must be
    // conditional or run() silently blocks the whole submit
    password: [{ type: 'custom', msg: 'password', check: () => autoGen.value || String(inviteForm.password).trim() !== '' }],
  },
  { email: '', name: '', password: '', groups: [] as string[] },
)

async function openInvite() {
  // Role-group list loads lazily on first open (read-only viewers never get here —
  // the invite button is denied — so no page-mount fetch for padmin to trip over).
  if (!groupNames.value.length) {
    try {
      const { data } = await api.get('/groups', { _silent: true })
      groupNames.value = (data || []).map((g: { name: string }) => g.name)
    } catch { /* the invite modal simply offers no group checkboxes */ }
  }
  resetInvite({ groups: groupNames.value.length ? [groupNames.value[0]] : [] })
  autoGen.value = true
  createdCred.value = null
  inviteDlg.value = true
}

// With autogen on, the server mints the password and the response echoes the
// plaintext exactly once (spec §6.2).
async function saveInvite() {
  await runInvite(async () => {
    saving.value = true
    try {
      const body: Record<string, unknown> = {
        email: inviteForm.email,
        name: inviteForm.name,
        groups: inviteForm.groups,
        generate_password: autoGen.value,
      }
      if (!autoGen.value) body.password = inviteForm.password
      const { data } = await api.post('/users', body)
      if (autoGen.value && data.initial_password) {
        createdCred.value = { email: inviteForm.email, password: data.initial_password }
      } else {
        inviteDlg.value = false
      }
      void loadUsers(keyword.value.trim())
    } catch { /* interceptor toasts (USER_PASSWORD_TOO_WEAK …) */ }
    finally { saving.value = false }
  })
}

function closeInvite() {
  inviteDlg.value = false
  createdCred.value = null
}

async function copyCreated() {
  if (!createdCred.value) return
  const ok = await copyText(`${createdCred.value.email} / ${createdCred.value.password}`)
  toast(ok ? t('common.copied') : t('common.copyFailed'), ok ? 'success' : 'error')
}

function onPresetFinish(rows: Array<{ email: string }>) {
  presetDlg.value = false
  void loadUsers(keyword.value.trim())
  if (rows.length) toast(t('preset.toastCreated', { n: rows.length }), 'success')
}

async function editGroups(user: OrgUserRow) {
  const value = await promptDialog(t('org.editGroupsLabel', { sep: '|' }), t('org.editGroupsTitle', { name: user.name }), (user.groups as string) || '')
  if (value === null) return
  const wanted = value.split('|').filter(Boolean)
  const current = ((user.groups as string) || '').split('|').filter(Boolean)
  try {
    for (const g of groupNames.value) {
      const should = wanted.includes(g)
      const has = current.includes(g)
      if (should !== has) await api.post(`/users/${user.id}/groups`, { group: g, member: should })
    }
  } catch { /* interceptor toasts */ }
  void loadUsers(keyword.value.trim())
}

// Reset = reissue an initial password (spec §6.2): fresh mnemonic, member back to
// init; the plaintext shows in the toast once and on the row's credential chip.
async function resetPwd(user: OrgUserRow) {
  if (!(await confirmDialog(t('org.resetPwdTitle', { name: user.name }), undefined, { tone: 'danger' }))) return
  try {
    const { data } = await api.post(`/users/${user.id}/password`, { generate_password: true })
    toast(`${t('org.resetDone')} ${data.initial_password}`, 'success')
  } catch { /* interceptor toasts */ }
  void loadUsers(keyword.value.trim())
}

async function delUser(user: OrgUserRow) {
  if (!(await confirmDialog(t('org.deleteConfirm', { name: user.name }), undefined, { tone: 'danger' }))) return
  try {
    await api.delete(`/users/${user.id}`)
  } catch { /* interceptor toasts (e.g. cannot delete yourself) */ }
  void loadUsers(keyword.value.trim())
  void reload() // attach counts lose the member's edges
}

// ---------- tree actions contract (recursive renderer consumes via inject) ----------
const treeActions = {
  toggle: (id: number) => {
    const s = collapsedSet.value
    if (s.has(id)) s.delete(id)
    else s.add(id)
  },
  addChild: (parent: OrgNode) => openCreate(parent),
  rename: (node: OrgNode) => openRename(node),
  move: (node: OrgNode) => openMove(node),
  remove: (node: OrgNode) => { void removeNode(node) },
  leadToggle: (node: OrgNode, member: OrgMember, isLead: boolean) => { void leadToggle(node, member, isLead) },
  detachMember: (node: OrgNode, member: OrgMember) => { void doDetach({ id: member.user_id, name: member.name }, node) },
  loadAllMembers: (node: OrgNode) => { void loadAllMembers(node) },
  nodeDragOver,
  nodeDragLeave,
  nodeDrop: (node: OrgNode, e: DragEvent) => { void nodeDrop(node, e) },
}
provide(ORG_TREE_ACTIONS, treeActions)

// keep the drawer's node list in sync with a shrinking tree (deleted target etc.)
watch(tree, () => {
  if (pickUser.value && !flatNodes.value.length) pickUser.value = null
})
</script>
