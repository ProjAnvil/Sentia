<template>
  <div ref="mdRef" class="comment-thread" data-testid="comment-thread">
    <!-- Collapsed mode: a single count row expands the thread (the list is loaded either way) -->
    <button
      v-if="collapsedNow"
      class="btn btn-xs btn-ghost text-base-content/60"
      :aria-expanded="false"
      @click="collapsedNow = false"
    >{{ t('comments.toggle', { n: comments.length }) }}</button>

    <template v-else>
      <!-- Thread list -->
      <ul v-if="comments.length">
        <li
          v-for="c in comments"
          :key="c.id"
          class="group flex gap-2 py-3 border-b border-base-200 last:border-0"
          :data-testid="`comment-item-${c.id}`"
        >
          <UserAvatar :name="c.author" size="sm" anonymous />
          <div class="flex-1 min-w-0">
            <div class="flex items-center gap-2 flex-wrap">
              <span class="text-xs font-medium">{{ c.author }}</span>
              <span class="text-xs text-base-content/40">{{ fmtTime(c.created_at) }}</span>
              <span v-if="c.edited" class="badge badge-ghost badge-xs">{{ t('comments.edited') }}</span>
              <button
                v-if="canEdit(c)"
                class="btn btn-xs btn-ghost opacity-0 group-hover:opacity-100 focus-visible:opacity-100 [@media(pointer:coarse)]:opacity-100 ml-auto"
                :data-testid="`comment-edit-${c.id}`"
                @click="editing = c; editBody = c.body"
              >{{ t('comments.edit') }}</button>
            </div>
            <!-- Inline edit (author or admin): plain textarea, save/cancel -->
            <template v-if="editing?.id === c.id">
              <textarea v-model="editBody" rows="3" class="textarea textarea-bordered w-full text-sm mt-1"></textarea>
              <div class="flex justify-end gap-2 mt-1">
                <button class="btn btn-xs" @click="editing = null">{{ t('comments.cancel') }}</button>
                <button
                  class="btn btn-primary btn-outline btn-sm min-h-10"
                  :disabled="!editBody.trim() || editBusy"
                  :data-testid="`comment-edit-save-${c.id}`"
                  @click="saveEdit"
                >
                  <span v-if="editBusy" class="loading loading-spinner loading-xs"></span>{{ t('comments.save') }}
                </button>
              </div>
            </template>
            <!-- Body renders as markdown (markdown.ts is escape-first XSS-safe) -->
            <div v-else class="md-body text-sm break-words mt-0.5" v-html="bodyHtml(c)"></div>
            <!-- Attachments: image thumbnails open the authed blob in a new tab; documents download -->
            <div v-if="parseCommentAttachments(c).length" class="flex gap-2 mt-1 flex-wrap">
              <template v-for="a in parseCommentAttachments(c)" :key="a.file">
                <a
                  v-if="isImage(a.name)"
                  :href="attUrl(a) || '#'"
                  target="_blank"
                  rel="noopener"
                  class="inline-block"
                  :title="a.name + ' · ' + t('common.opensInNewTab')"
                >
                  <img v-if="attUrl(a)" :src="attUrl(a)" class="h-24 w-24 object-cover rounded border border-base-200 cursor-zoom-in" :alt="a.name">
                  <span v-else class="badge badge-xs badge-ghost">{{ a.name }}</span>
                </a>
                <a
                  v-else
                  :href="attUrl(a) || undefined"
                  :download="a.name"
                  class="badge badge-ghost badge-sm gap-2 hover:badge-primary"
                  :title="t('comments.downloadAttachment', { name: a.name })"
                >
                  <Icon name="file-text" :size="12" />{{ a.name }}
                </a>
              </template>
            </div>
          </div>
        </li>
      </ul>
      <p v-else class="text-sm text-base-content/40 py-2">{{ t('comments.empty') }}</p>

      <!-- Composer: quick-reply textarea (paste images) + attach picker + send -->
      <div class="mt-2 border-t border-base-200 pt-3">
        <textarea
          v-model="body"
          rows="2"
          class="textarea textarea-bordered w-full text-sm"
          :placeholder="t('comments.placeholder')"
          :aria-label="t('comments.placeholder')"
          data-testid="comment-input"
          @paste="onPaste"
        ></textarea>
        <div class="flex items-center gap-2 mt-1 flex-wrap">
          <div v-if="files.length" class="flex gap-2 flex-wrap">
            <span v-for="(f, i) in files" :key="i" class="badge badge-ghost badge-sm">
              {{ f.name }}
              <button class="ml-1" :aria-label="t('comments.removeFile', { name: f.name })" @click="files.splice(i, 1)">✕</button>
            </span>
          </div>
          <!-- testid rides the visible label (the picker input itself is display:none) -->
          <label class="btn btn-xs btn-ghost cursor-pointer" data-testid="comment-attach">
            <Icon name="upload" :size="14" />{{ t('comments.attach') }}
            <input
              type="file"
              :accept="ACCEPT"
              multiple
              class="hidden"
              @change="onPickFiles"
            >
          </label>
          <button
            class="btn btn-primary btn-sm ms-auto"
            :disabled="!body.trim() || busy"
            data-testid="comment-send"
            @click="send"
          >
            <span v-if="busy" class="loading loading-spinner loading-xs"></span>{{ busy ? t('comments.sending') : t('comments.send') }}
          </button>
        </div>
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
// CommentThread (ruling #3, 2026-11-20): the ONE forum thread component shared by
// feature details (type=feature) and the docs pages' DetailPanel (type=spec|plan —
// distinct threads per doc kind on the same system requirement). Interaction
// patterns ported from the inline defect thread in DefectDetail.vue: attachments
// parse + authed blob object-URLs with revoke lifecycle, paste-image support, and
// author-or-admin inline edit. Any project member (feature:read) may reply — the
// composer stays unguarded and the backend enforces the gate.
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  listComments, postComment, editComment, fetchCommentFile, parseCommentAttachments,
  type CommentEntityType, type CommentAttachment, type DocComment,
} from '../api/comments'
import { renderMarkdown } from './markdown'
import { useMermaid } from './useMermaid'
import { toast } from './feedback'
import { useAuth } from '../stores/auth'
import UserAvatar from './UserAvatar.vue'
import Icon from './Icon.vue'

const props = withDefaults(
  defineProps<{
    type: CommentEntityType
    entityId: number
    /** start collapsed: a count row expands the thread (list still loads for the count) */
    collapsed?: boolean
  }>(),
  { collapsed: false },
)

const { t } = useI18n()
const auth = useAuth()

// Attachment whitelist (server commentAttachmentMIME): image types render inline,
// documents download. The picker filters to it so picks never bounce off the API.
const IMAGE_EXTS = ['.png', '.jpg', '.jpeg', '.webp', '.gif']
const DOC_EXTS = ['.pdf', '.txt', '.md', '.csv', '.xlsx', '.docx', '.zip']
const ACCEPT = [...IMAGE_EXTS, ...DOC_EXTS].join(',')
const MAX_FILES = 5

const comments = ref<DocComment[]>([])
// Mermaid fences in comment bodies (2026-11-20): one coarse re-run over the thread
// root after the list changes — renderMermaidIn skips already-rendered diagrams.
const { mdRef } = useMermaid(() => comments.value)
const collapsedNow = ref(props.collapsed)
const body = ref('')
const files = ref<File[]>([])
const busy = ref(false)
const editing = ref<DocComment | null>(null)
const editBody = ref('')
const editBusy = ref(false)
const attachmentURLs = ref<Record<string, string>>({}) // stored name → object URL

const isImage = (name: string) => IMAGE_EXTS.some((e) => name.toLowerCase().endsWith(e))
const bodyHtml = (c: DocComment) => renderMarkdown(c.body)
// Author-or-admin edit affordance; keyed by author id (names are not unique), and
// legacy author_id=0 rows are admin-only — mirroring the server's check exactly.
const canEdit = (c: DocComment) => (c.author_id !== 0 && c.author_id === auth.user?.id) || !!auth.user?.is_admin

// Local datetime (YYYY-MM-DD HH:mm) for the meta rows
function fmtTime(v: string): string {
  if (!v) return '—'
  const d = new Date(v)
  if (Number.isNaN(d.getTime())) return v
  const p = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}`
}

async function load() {
  if (!props.entityId) return
  try {
    const { data } = await listComments(props.type, props.entityId)
    comments.value = data || []
  } catch { comments.value = [] }
}

// Attachment fetches ride a watch (not the render path): each rendered attachment
// loads once, and every object URL is revoked on unmount / thread reload (leak fix).
async function loadAttachment(file: string) {
  if (attachmentURLs.value[file]) return
  try {
    const { data } = await fetchCommentFile(file)
    attachmentURLs.value[file] = URL.createObjectURL(data as Blob)
  } catch { /* broken thumbnail stays a placeholder */ }
}
const attUrl = (a: CommentAttachment) => attachmentURLs.value[a.file] || ''

watch(comments, (list) => {
  const live = new Set<string>()
  for (const c of list) for (const a of parseCommentAttachments(c)) { live.add(a.file); void loadAttachment(a.file) }
  for (const [file, url] of Object.entries(attachmentURLs.value)) {
    if (!live.has(file)) {
      URL.revokeObjectURL(url)
      delete attachmentURLs.value[file]
    }
  }
})

onMounted(load)
// DocsView keeps one instance across row switches: a (type, entityId) change swaps
// the thread wholesale (stale comments must never survive onto another entity).
watch(() => [props.type, props.entityId] as const, () => {
  comments.value = []
  body.value = ''
  files.value = []
  editing.value = null
  void load()
})
onBeforeUnmount(() => {
  for (const url of Object.values(attachmentURLs.value)) URL.revokeObjectURL(url)
  attachmentURLs.value = {}
})

function pickAllowed(list: File[]): File[] {
  const ok = (f: File) => [...IMAGE_EXTS, ...DOC_EXTS].some((e) => f.name.toLowerCase().endsWith(e))
  return list.filter(ok)
}
function onPickFiles(ev: Event) {
  const input = ev.target as HTMLInputElement
  files.value = [...files.value, ...pickAllowed(Array.from(input.files || []))].slice(0, MAX_FILES)
  input.value = '' // re-picking the same file after removing it must fire change again
}
function onPaste(ev: ClipboardEvent) {
  for (const it of Array.from(ev.clipboardData?.items || [])) {
    if (it.type.startsWith('image/')) {
      const f = it.getAsFile()
      if (f) { files.value = [...files.value, f].slice(0, MAX_FILES); ev.preventDefault() }
    }
  }
}

async function send() {
  if (!body.value.trim() || busy.value) return
  busy.value = true
  try {
    await postComment(props.type, props.entityId, body.value, files.value)
    toast(t('comments.postedToast'), 'success')
    body.value = ''
    files.value = []
    await load()
  } catch { /* interceptor toasts */ }
  finally { busy.value = false }
}

async function saveEdit() {
  if (!editing.value || !editBody.value.trim() || editBusy.value) return
  editBusy.value = true
  try {
    await editComment(editing.value.id, editBody.value)
    toast(t('comments.editSavedToast'), 'success')
    editing.value = null
    await load()
  } catch { /* interceptor toasts */ }
  finally { editBusy.value = false }
}
</script>
