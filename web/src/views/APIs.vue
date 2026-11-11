<template>
  <div>
    <!-- 四态契约：首载骨架 / 错误重试 / 内容（空分组引导 + 主布局） -->
    <PageSkeleton v-if="loading" variant="table" />
    <ErrorState v-else-if="error" :error="error" title="列表加载失败" @retry="reload" />

    <template v-else>
      <!-- 无分组：空态引导先建组 -->
      <div v-if="!groups.length" class="card bg-base-100 shadow-sm py-16 text-center">
        <h3 class="font-bold text-lg mb-2">还没有 API 分组</h3>
        <p class="text-sm text-base-content/60 mb-4">Knot 引擎按「分组 → 接口」两级管理 API。先创建一个分组（可对应原代码库 / 服务名），再往里添加接口。</p>
        <button class="btn btn-primary btn-sm" :class="{ 'btn-disabled': !canWrite }" :title="canWrite ? undefined : deniedText" @click="createGroup">新建分组</button>
      </div>

      <div v-else class="flex flex-col lg:flex-row gap-4 items-stretch">
      <!-- 左侧分组列表 -->
      <aside class="card bg-base-100 shadow-sm w-full lg:w-56 shrink-0 flex flex-col">
        <div class="flex items-center justify-between px-4 pt-4 pb-1">
          <span class="text-sm font-semibold">分组</span>
          <button class="btn btn-xs btn-ghost text-primary" :class="{ 'btn-disabled': !canWrite }" :title="canWrite ? undefined : deniedText" @click="createGroup">新建</button>
        </div>
        <ul ref="sidebarEl" class="p-2">
          <li
            v-for="g in groups"
            :key="g.id"
            class="group flex items-start gap-1 px-2 py-1.5 rounded cursor-pointer hover:bg-base-200"
            :class="g.id === currentId ? 'bg-primary/10' : ''"
            @click="selectGroup(g.id)"
          >
            <div class="flex-1 min-w-0">
              <div class="flex items-center gap-1">
                <span class="flex-1 min-w-0 truncate text-sm" :class="g.id === currentId ? 'font-medium text-primary' : ''">{{ g.name }}</span>
                <span class="badge badge-ghost badge-sm">{{ g.apis.length }}</span>
              </div>
              <!-- repo 徽标（ADR 0003）：最多 2 个 + +n；无挂靠显示孤儿警示（P1-2 唯一入口警示） -->
              <div v-if="repoNamesOf(g.id).length" class="flex flex-wrap gap-0.5 mt-0.5">
                <span v-for="(n, i) in repoNamesOf(g.id).slice(0, 2)" :key="i" class="badge badge-ghost badge-xs max-w-full truncate">{{ n }}</span>
                <span v-if="repoNamesOf(g.id).length > 2" class="badge badge-ghost badge-xs">+{{ repoNamesOf(g.id).length - 2 }}</span>
              </div>
              <div v-else class="mt-0.5">
                <span class="badge badge-xs" :class="flashOrphans ? 'badge-error' : 'badge-warning'">未挂靠</span>
              </div>
            </div>
            <!-- P1-2：挂靠编辑唯一入口（hover 操作组） -->
            <span class="flex opacity-0 group-hover:opacity-100 focus-within:opacity-100 transition-opacity">
              <button class="btn btn-xs btn-ghost px-1" title="挂靠代码库" :class="{ 'btn-disabled': !canWrite }" @click.stop="openAttach(g)">挂靠</button>
              <button class="btn btn-xs btn-ghost px-1" title="重命名" :class="{ 'btn-disabled': !canWrite }" @click.stop="renameGroup(g)">重命名</button>
              <button class="btn btn-xs btn-ghost px-1 text-error" title="删除分组" :class="{ 'btn-disabled': !canWrite }" @click.stop="delGroup(g)">删除</button>
            </span>
          </li>
        </ul>
        <!-- P1-2：孤儿警示唯一化——侧栏底部汇总条（点击滚动顶部逐项标红） -->
        <button
          v-if="orphanGroups.length"
          class="m-2 mt-auto rounded-lg border border-warning/40 bg-warning/10 p-2 text-left text-warning text-xs leading-relaxed"
          @click="flashOrphanBadges"
        >
          {{ orphanGroups.length }} 个分组未挂靠代码库，不进图谱与 B3 探索
        </button>
      </aside>

      <!-- 右侧接口表格 -->
      <div class="flex-1 min-w-0 w-full">
        <div class="flex gap-2 mb-3 flex-wrap items-center">
          <div class="join">
            <input v-model.trim="keyword" class="input input-bordered input-sm join-item w-64" placeholder="搜索名称 / 路径（全部分组）" />
            <span v-if="searching" class="btn btn-sm btn-ghost pointer-events-none join-item"><span class="loading loading-spinner loading-xs"></span></span>
          </div>
          <button class="btn btn-primary btn-sm" :disabled="!currentId" :class="{ 'btn-disabled': !canWrite }" :title="canWrite ? undefined : deniedText" @click="openCreate">新建接口</button>
          <button class="btn btn-sm" :class="{ 'btn-disabled': !canWrite }" :title="canWrite ? undefined : deniedText" @click="openImport">导入</button>
          <button class="btn btn-sm" :disabled="!apis.length" @click="openExport">导出</button>
        </div>

        <!-- 服务端跨分组搜索结果提示（keyword 为空时回到当前分组视图） -->
        <p v-if="searchMode" class="text-xs text-base-content/50 mb-1">
          搜索「{{ keyword }}」共 {{ searchTotal }} 条<template v-if="truncated">，仅显示前 {{ searchRows.length }} 条，可细化关键词</template>；点击分组名可跳转到该分组
        </p>

        <div class="card bg-base-100 shadow-sm">
          <table class="table table-zebra">
            <thead>
              <tr>
                <th class="w-8">
                  <input type="checkbox" class="checkbox checkbox-xs" :checked="allChecked" :disabled="!rows.length" @change="toggleAll" />
                </th>
                <th>名称</th><th>类型</th><th>方法 / 路径</th><th v-if="searchMode">分组</th><th>备注</th><th></th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="row in rows" :key="row.id">
                <td><input v-model="checkedIds" type="checkbox" class="checkbox checkbox-xs" :value="row.id" /></td>
                <td>{{ row.name }}</td>
                <td><span class="badge badge-xs badge-ghost">{{ row.type }}</span></td>
                <td><code class="text-xs">{{ row.method ? row.method + ' ' : '' }}{{ row.endpoint }}</code></td>
                <td v-if="searchMode">
                  <button v-if="row.group" class="btn btn-xs btn-ghost text-primary px-1" :title="`跳转到分组「${row.group.name}」`" @click="jumpToGroup(row.group.id)">{{ row.group.name }}</button>
                  <span v-else class="text-xs text-base-content/40">—</span>
                </td>
                <td class="max-w-[16rem]"><span v-if="row.note" class="text-xs text-base-content/60 line-clamp-1" :title="row.note">{{ row.note }}</span></td>
                <td class="text-right whitespace-nowrap">
                  <button class="btn btn-xs btn-ghost text-primary" :class="{ 'btn-disabled': !canWrite }" :title="canWrite ? undefined : deniedText" @click="openEdit(row)">编辑</button>
                  <button class="btn btn-xs btn-ghost" :class="{ 'btn-disabled': !canWrite }" :title="canWrite ? undefined : deniedText" @click="dup(row)">复制</button>
                  <button class="btn btn-xs btn-ghost text-error" :class="{ 'btn-disabled': !canWrite }" :title="canWrite ? undefined : deniedText" @click="del(row)">删除</button>
                </td>
              </tr>
              <tr v-if="!rows.length">
                <td :colspan="searchMode ? 7 : 6" class="text-center text-sm text-base-content/40 py-8">
                  {{ keyword ? '没有匹配的接口，可能已被删除' : '该分组还没有接口，点击右上角「新建接口」添加' }}
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </div>
    </template>

    <!-- 新建 / 编辑接口（AppModal + useForm，A3：分组/名称/路径必填、Schema JSON 字段级校验） -->
    <AppModal :open="dlg" :title="form.id ? '编辑接口' : '新建接口'" max-w="max-w-2xl" @close="dlg = false">
      <div class="space-y-3">
        <p class="text-xs text-base-content/40 -mt-2">* 为必填</p>
        <div class="grid grid-cols-2 gap-3">
          <fieldset class="fieldset">
            <legend class="fieldset-legend">分组<span class="text-error" aria-hidden="true">*</span></legend>
            <!-- Knot backend v0.1.1 起 PATCH /knot/apis/:id 接受 groupId，编辑时改分组即移动接口（顺序保留） -->
            <select
              v-model="form.groupId"
              class="select select-bordered w-full"
              :class="{ 'select-error': errors.groupId }"
              :aria-invalid="!!errors.groupId"
              :aria-describedby="errors.groupId ? 'err-groupId' : undefined"
            >
              <option v-for="g in groups" :key="g.id" :value="g.id">{{ g.name }}</option>
            </select>
            <p v-if="errors.groupId" id="err-groupId" class="text-xs text-error mt-1" role="alert">{{ errors.groupId }}</p>
            <p v-if="form.id" class="text-xs text-base-content/40 mt-0.5">更换分组将把接口移动到所选分组</p>
          </fieldset>
          <fieldset class="fieldset">
            <legend class="fieldset-legend">名称<span class="text-error" aria-hidden="true">*</span></legend>
            <input
              v-model="form.name"
              class="input input-bordered w-full"
              placeholder="创建订单"
              :class="{ 'input-error': errors.name }"
              :aria-invalid="!!errors.name"
              :aria-describedby="errors.name ? 'err-name' : undefined"
            />
            <p v-if="errors.name" id="err-name" class="text-xs text-error mt-1" role="alert">{{ errors.name }}</p>
          </fieldset>
        </div>
        <div class="grid grid-cols-3 gap-3">
          <fieldset class="fieldset">
            <legend class="fieldset-legend">类型</legend>
            <select v-model="form.type" class="select select-bordered w-full"><option value="HTTP">HTTP</option><option value="RPC">RPC</option></select>
          </fieldset>
          <fieldset class="fieldset">
            <legend class="fieldset-legend">方法</legend>
            <select v-model="form.method" class="select select-bordered w-full" :disabled="form.type === 'RPC'">
              <option v-for="m in ['GET', 'POST', 'PUT', 'DELETE', 'PATCH']" :key="m" :value="m">{{ m }}</option>
            </select>
          </fieldset>
          <fieldset class="fieldset">
            <legend class="fieldset-legend">路径<span class="text-error" aria-hidden="true">*</span></legend>
            <input
              v-model="form.endpoint"
              class="input input-bordered w-full"
              placeholder="/api/v1/orders"
              :class="{ 'input-error': errors.endpoint }"
              :aria-invalid="!!errors.endpoint"
              :aria-describedby="errors.endpoint ? 'err-endpoint' : undefined"
            />
            <p v-if="errors.endpoint" id="err-endpoint" class="text-xs text-error mt-1" role="alert">{{ errors.endpoint }}</p>
          </fieldset>
        </div>
        <fieldset class="fieldset"><legend class="fieldset-legend">备注（Markdown）</legend><textarea v-model="form.note" class="textarea textarea-bordered w-full" rows="2"></textarea></fieldset>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">请求参数（JSON Schema）</legend>
          <textarea
            v-model="form.reqSchema"
            class="textarea textarea-bordered w-full font-mono text-xs"
            :class="{ 'textarea-error': errors.reqSchema }"
            rows="4"
            :aria-invalid="!!errors.reqSchema"
            :aria-describedby="errors.reqSchema ? 'err-reqSchema' : undefined"
            placeholder='{"type":"object","properties":{"id":{"type":"integer","description":"订单 ID"}},"required":["id"]}'
          ></textarea>
          <p v-if="errors.reqSchema" id="err-reqSchema" class="text-xs text-error mt-1" role="alert">{{ errors.reqSchema }}</p>
        </fieldset>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">响应参数（JSON Schema）</legend>
          <textarea
            v-model="form.respSchema"
            class="textarea textarea-bordered w-full font-mono text-xs"
            :class="{ 'textarea-error': errors.respSchema }"
            rows="4"
            :aria-invalid="!!errors.respSchema"
            :aria-describedby="errors.respSchema ? 'err-respSchema' : undefined"
            placeholder='{"type":"object","properties":{"ok":{"type":"boolean"}}}'
          ></textarea>
          <p v-if="errors.respSchema" id="err-respSchema" class="text-xs text-error mt-1" role="alert">{{ errors.respSchema }}</p>
        </fieldset>
        <p class="text-xs text-base-content/40">留空表示不修改已存参数；填 {} 可清空对应参数。integer 会按 Knot 语义存为 number。</p>
      </div>
      <div class="modal-action">
        <button class="btn" @click="dlg = false">取消</button>
        <button class="btn btn-primary" :disabled="saving" @click="save">
          <span v-if="saving" class="loading loading-spinner loading-sm"></span>保存
        </button>
      </div>
    </AppModal>

    <!-- 导入（文件上传，支持 dryRun 预览） -->
    <AppModal :open="importDlg" title="导入 API 文档" @close="importDlg = false">
      <div class="space-y-3">
        <p class="text-sm text-base-content/60">支持 OpenAPI 3.x / Postman Collection v2.x / Knot JSON 备份，格式自动识别。</p>
        <input type="file" accept=".json,application/json" class="file-input file-input-bordered w-full" @change="onImportFile" />
        <div v-if="importPreview" class="bg-base-200 rounded p-3 text-sm space-y-2">
          <div class="flex items-center gap-2">
            <span class="badge badge-primary badge-sm">{{ importPreview.format }}</span>
            <span>预览（未落库）</span>
          </div>
          <div class="grid grid-cols-2 gap-1">
            <span>新建分组：{{ importPreview.groupsCreated }}</span>
            <span>并入分组：{{ importPreview.groupsMerged }}</span>
            <span>导入接口：{{ importPreview.apisImported }}</span>
            <span>导入参数：{{ importPreview.parametersImported }}</span>
          </div>
          <ul v-if="importPreview.warnings?.length" class="text-xs text-warning list-disc list-inside">
            <li v-for="(w, i) in importPreview.warnings" :key="i">{{ w }}</li>
          </ul>
        </div>
      </div>
      <div class="modal-action">
        <button class="btn" @click="importDlg = false">取消</button>
        <button class="btn" :disabled="!importFile || importing" @click="doImport(true)">预览</button>
        <button class="btn btn-primary" :disabled="!importFile || importing" @click="doImport(false)">
          <span v-if="importing" class="loading loading-spinner loading-sm"></span>导入
        </button>
      </div>
    </AppModal>

    <!-- 导出 -->
    <AppModal :open="exportDlg" title="导出 API" @close="exportDlg = false">
      <div class="space-y-3">
        <fieldset class="fieldset">
          <legend class="fieldset-legend">范围</legend>
          <div class="flex flex-col gap-1">
            <label class="label cursor-pointer justify-start gap-2">
              <input v-model="exportScope" type="radio" value="group" class="radio radio-sm" />
              <span class="label-text">当前分组全部（{{ apis.length }} 个）</span>
            </label>
            <label class="label cursor-pointer justify-start gap-2" :class="{ 'opacity-50': !checkedIds.length }">
              <input v-model="exportScope" type="radio" value="selected" class="radio radio-sm" :disabled="!checkedIds.length" />
              <span class="label-text">勾选的接口（{{ checkedIds.length }} 个）</span>
            </label>
          </div>
        </fieldset>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">格式</legend>
          <select v-model="exportFormat" class="select select-bordered w-full">
            <option value="openapi">OpenAPI 3.0</option>
            <option value="html">HTML 文档</option>
            <option value="postman">Postman Collection</option>
            <option value="json">Knot JSON 备份</option>
          </select>
        </fieldset>
      </div>
      <div class="modal-action">
        <button class="btn" @click="exportDlg = false">取消</button>
        <button class="btn btn-primary" :disabled="!exportIds.length" @click="doExport">下载</button>
      </div>
    </AppModal>

    <!-- 新建 / 重命名分组（ADR 0003 轻入口：名称 + repo 挂靠多选，useForm 字段级校验） -->
    <AppModal :open="groupDlg" :title="groupEdit ? '重命名分组' : '新建分组'" @close="groupDlg = false">
      <div class="space-y-3">
        <p class="text-xs text-base-content/40 -mt-2">* 为必填</p>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">分组名称<span class="text-error" aria-hidden="true">*</span></legend>
          <input
            v-model.trim="gForm.name"
            class="input input-bordered w-full"
            placeholder="如：订单服务"
            :class="{ 'input-error': groupErrors.name }"
            :aria-invalid="!!groupErrors.name"
            :aria-describedby="groupErrors.name ? 'err-gname' : undefined"
          />
          <p v-if="groupErrors.name" id="err-gname" class="text-xs text-error mt-1" role="alert">{{ groupErrors.name }}</p>
        </fieldset>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">挂靠代码库（repo）</legend>
          <p class="text-xs text-base-content/40 -mt-1 mb-1">不挂靠也可创建，之后可在分组侧栏「挂靠」补挂</p>
          <div v-if="repos.length" class="flex flex-col max-h-48 overflow-y-auto rounded border border-base-200 divide-y divide-base-200">
            <label v-for="r in repos" :key="r.id" class="label cursor-pointer justify-start gap-2 px-3 py-1">
              <input v-model="groupRepoIds" type="checkbox" class="checkbox checkbox-xs" :value="r.id" />
              <span class="label-text text-sm truncate">{{ r.name }}</span>
            </label>
          </div>
          <p v-else class="text-xs text-base-content/40">还没有代码库，可先在 设置→服务与代码库 添加</p>
        </fieldset>
      </div>
      <div class="modal-action">
        <button class="btn" :disabled="groupSaving" @click="groupDlg = false">取消</button>
        <button class="btn btn-primary" :disabled="groupSaving" @click="saveGroup">
          <span v-if="groupSaving" class="loading loading-spinner loading-sm"></span>{{ groupEdit ? '保存' : '创建' }}
        </button>
      </div>
    </AppModal>

    <!-- 挂靠编辑（P1-2 唯一主入口）：勾选 repos，对称差回写 -->
    <AppModal :open="attachDlg" :title="`挂靠代码库 · ${attachGroup?.name || ''}`" max-w="max-w-xl" @close="attachDlg = false">
      <div class="max-h-[45vh] overflow-y-auto flex flex-col gap-1">
        <label v-for="r in repos" :key="r.id" class="label cursor-pointer justify-start gap-2 py-1">
          <input v-model="attachIds" type="checkbox" class="checkbox checkbox-sm checkbox-primary" :value="r.id" />
          <span class="label-text">{{ r.name }}</span>
        </label>
        <div v-if="!repos.length" class="text-sm text-base-content/40 py-4 text-center">还没有代码库，可先在 设置→服务与代码库 添加</div>
      </div>
      <!-- 保存进度（对称差逐 repo PUT）：正在挂靠 n/total… -->
      <p v-if="attachProgress" class="mt-3 text-xs text-info">正在挂靠 {{ attachProgress.done }}/{{ attachProgress.total }}…</p>
      <p class="mt-3 text-xs text-base-content/50">保存后将重建图谱边，并影响 B3 探索的接口范围与接口计数</p>
      <div class="modal-action">
        <button class="btn" :disabled="attachSaving" @click="attachDlg = false">取消</button>
        <button class="btn btn-primary" :disabled="attachSaving" @click="saveAttach">
          <span v-if="attachSaving" class="loading loading-spinner loading-sm"></span>保存
        </button>
      </div>
    </AppModal>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api, errMsg } from '../api/http'
import { toast, confirmDialog } from '../ui/feedback'
import { useAsyncPage } from '../ui/useAsyncPage'
import { useDebouncedSearch } from '../ui/useDebouncedSearch'
import { useForm } from '../ui/useForm'
import { saveGroupAttach, attachNewGroup } from '../ui/useGroupAttach'
import PageSkeleton from '../ui/PageSkeleton.vue'
import ErrorState from '../ui/ErrorState.vue'
import AppModal from '../ui/AppModal.vue'
import { useAuth } from '../stores/auth'
import { rbacDeniedText } from '../ui/labels'

interface ApiItem { id: number; groupId: number; name: string; endpoint: string; method: string; type: 'HTTP' | 'RPC'; note: string | null; parameters?: ParamRow[]; group?: { id: number; name: string } }
interface ApiGroup { id: number; name: string; apis: ApiItem[] }
interface ParamRow { id: number; parentId: number | null; name: string; type: string; description: string | null; required: boolean; paramType: string }
interface ParamNode { name: string; type: string; required: boolean; description: string; children: ParamNode[] }
interface RepoItem { id: number; name: string }

const auth = useAuth()
const canWrite = computed(() => auth.can('entity:write'))
const deniedText = rbacDeniedText(['entity:write'])

const route = useRoute()
const router = useRouter()

const groups = ref<ApiGroup[]>([])
const currentId = ref<number | null>(null)
const checkedIds = ref<number[]>([])

// 服务端跨分组搜索（GET /knot/apis?keyword=）——P0-5 抽出的 useDebouncedSearch(server)
const search = useDebouncedSearch({
  mode: 'server',
  server: {
    fetcher: async (kw) => {
      const { data } = await api.get('/knot/apis', { params: { keyword: kw, page: 1, pageSize: 100 }, _silent: true })
      return { items: data.data?.items || [], total: data.data?.total || 0 }
    },
  },
})
const keyword = search.keyword
const searchRows = search.results
const searchTotal = search.total
const searching = search.searching

// ---------- 接口表单（useForm：分组/名称/路径必填；Schema 非法 JSON 字段级报错） ----------
const dlg = ref(false)
const saving = ref(false)
const { form, errors, run: runSave, reset: resetForm } = useForm(
  {
    groupId: [{ type: 'required', msg: '请选择分组' }],
    name: [{ type: 'required', msg: '名称必填' }],
    endpoint: [{ type: 'required', msg: '路径必填' }],
    reqSchema: [{ type: 'custom', msg: '请求参数不是合法 JSON', check: (v: string) => isJsonOrEmpty(v) }],
    respSchema: [{ type: 'custom', msg: '响应参数不是合法 JSON', check: (v: string) => isJsonOrEmpty(v) }],
  },
  { id: null as number | null, groupId: null as number | null, name: '', type: 'HTTP', method: 'GET', endpoint: '', note: '', reqSchema: '', respSchema: '' },
)

function isJsonOrEmpty(v: string): boolean {
  if (!v || !v.trim()) return true
  try { JSON.parse(v); return true } catch { return false }
}

const importDlg = ref(false)
const importFile = ref<File | null>(null)
const importPreview = ref<any>(null)
const importing = ref(false)
const exportDlg = ref(false)
const exportScope = ref<'group' | 'selected'>('group')
const exportFormat = ref('openapi')

// ---------- repo 挂靠（侧栏徽标 + 挂靠 modal，P1-2 唯一编辑入口） ----------
const repos = ref<RepoItem[]>([]) // GET /repos（含 {id,name}）
const repoLinks = ref<{ repo_id: number; group_id: number }[]>([]) // GET /repo-groups 全量映射
// groupId → repo 名数组（链接指向已删除 repo 的项跳过，避免徽标出现空名）
const groupRepos = computed(() => {
  const nameOf = new Map(repos.value.map((r) => [r.id, r.name]))
  const m = new Map<number, string[]>()
  for (const l of repoLinks.value) {
    const n = nameOf.get(l.repo_id)
    if (n === undefined) continue
    m.set(l.group_id, [...(m.get(l.group_id) || []), n])
  }
  return m
})
function repoNamesOf(gid: number): string[] {
  return groupRepos.value.get(gid) || []
}
// 孤儿分组（未挂靠任何 repo）：P1-2 侧栏底部汇总条数据源
const orphanGroups = computed(() => groups.value.filter((g) => !repoNamesOf(g.id).length))
const flashOrphans = ref(false)
const sidebarEl = ref<HTMLElement>()
let orphanTimer: ReturnType<typeof setTimeout> | null = null
function flashOrphanBadges() {
  sidebarEl.value?.scrollTo({ top: 0, behavior: 'smooth' })
  flashOrphans.value = true
  if (orphanTimer) clearTimeout(orphanTimer)
  orphanTimer = setTimeout(() => (flashOrphans.value = false), 3000)
}

// 建组 / 改名共用 modal：groupEdit 为 null 时是新建
// 名称走 useForm（字段级校验 + 出错重校验）；repoIds 与名称分离
const groupDlg = ref(false)
const groupEdit = ref<ApiGroup | null>(null)
const groupRepoIds = ref<number[]>([])
const groupSaving = ref(false)
const { form: gForm, errors: groupErrors, run: runGroupSave, reset: resetGroup } = useForm(
  { name: [{ type: 'required', msg: '名称必填' }] },
  { name: '' },
)

// 挂靠 modal（P1-2 主入口）
const attachDlg = ref(false)
const attachGroup = ref<ApiGroup | null>(null)
const attachIds = ref<number[]>([]) // modal 勾选，允许空数组 = 全部解绑
const attachSaving = ref(false)
const attachProgress = ref<{ done: number; total: number } | null>(null)

const currentGroup = computed(() => groups.value.find((g) => g.id === currentId.value) || null)
const apis = computed(() => currentGroup.value?.apis || [])
// keyword 非空 → 服务端跨分组搜索结果表（带分组列）；为空 → 当前分组平铺
const searchMode = computed(() => keyword.value !== '')
const truncated = computed(() => searchTotal.value > searchRows.value.length)
const rows = computed(() => (searchMode.value ? searchRows.value : apis.value))
const allChecked = computed(() => rows.value.length > 0 && rows.value.every((a) => checkedIds.value.includes(a.id)))
const exportIds = computed(() => (exportScope.value === 'selected' ? checkedIds.value : apis.value.map((a) => a.id)))

function selectGroup(id: number) {
  currentId.value = id
  checkedIds.value = []
}

// 搜索视图下勾选可能跨分组：关键词变化即清空勾选
watch(keyword, () => {
  checkedIds.value = []
})

// 搜索结果里点击分组名：清空关键词回到分组视图并选中该分组
function jumpToGroup(id: number) {
  keyword.value = ''
  selectGroup(id)
}

// 分组树 + 挂靠映射 + repo 列表并行拉取；页面级请求 _silent（P0-1）
const { data: pageData, loading, error, reload: load } = useAsyncPage(async () => {
  const [groupsRes, linksRes, reposRes] = await Promise.all([
    api.get('/knot/groups/with-apis', { _silent: true }),
    api.get('/repo-groups', { _silent: true }),
    api.get('/repos', { _silent: true, _skipProject: true }),
  ])
  return { groups: groupsRes.data.data || [], links: linksRes.data || [], repos: reposRes.data || [] }
})

watch(pageData, (d) => {
  if (!d) return
  groups.value = d.groups
  repoLinks.value = d.links
  repos.value = d.repos
  if (!groups.value.some((g) => g.id === currentId.value)) currentId.value = groups.value[0]?.id ?? null
  // 搜索视图下勾选可能跨分组，不做按当前分组的裁剪
  if (!searchMode.value) checkedIds.value = checkedIds.value.filter((id) => apis.value.some((a) => a.id === id))
})

// 变更后统一刷新：分组树 + 搜索结果 + 挂靠映射（挂靠保存后侧栏徽标随 refresh() 刷新，P1-2）
async function refresh() {
  await Promise.all([load(), searchMode.value ? search.refresh() : undefined])
}

function toggleAll() {
  checkedIds.value = allChecked.value ? [] : rows.value.map((a) => a.id)
}

// ---------- 分组 ----------
function createGroup() {
  if (!canWrite.value) return
  groupEdit.value = null
  groupRepoIds.value = []
  resetGroup({ name: '' })
  groupDlg.value = true
}
function renameGroup(g: ApiGroup) {
  if (!canWrite.value) return
  groupEdit.value = g
  const attached = new Set(repoLinks.value.filter((l) => l.group_id === g.id).map((l) => l.repo_id))
  groupRepoIds.value = repos.value.filter((r) => attached.has(r.id)).map((r) => r.id)
  resetGroup({ name: g.name })
  groupDlg.value = true
}

async function saveGroup() {
  if (groupSaving.value) return
  await runGroupSave(async () => {
    groupSaving.value = true
    try {
      if (groupEdit.value) {
        const gid = groupEdit.value.id
        await api.patch(`/knot/groups/${gid}`, { name: gForm.name })
        if (await saveGroupAttach(gid, groupRepoIds.value)) groupDlg.value = false
      } else {
        const { data } = await api.post('/knot/groups', { name: gForm.name })
        const gid = data.data.id
        const done = await attachNewGroup(gid, groupRepoIds.value)
        // POST 已成功即关 modal（避免重试建出重复分组）；挂靠中途失败不再报成功
        groupDlg.value = false
        currentId.value = gid
        if (done !== null) {
          toast(done ? `分组已创建并挂靠 ${done} 个代码库` : '未挂靠任何代码库，可在分组侧栏「挂靠」补挂', done ? 'success' : 'warning')
        }
      }
    } catch {
      // 失败 toast（含 PUT 中途失败）由 http.ts 拦截器统一弹出，modal 留开可直接重试
    } finally {
      groupSaving.value = false
      // 无论成败都刷新：侧栏徽标 / 孤儿汇总需反映已落库的部分挂靠；改名波及搜索行分组名
      await refresh()
    }
  })
}
async function delGroup(g: ApiGroup) {
  if (!canWrite.value) return
  if (!(await confirmDialog(`删除分组「${g.name}」？组内 ${g.apis.length} 个接口将一并删除。`, '删除分组'))) return
  try {
    await api.delete(`/knot/groups/${g.id}`)
    toast('分组已删除', 'success')
    refresh()
  } catch (e) { toast(errMsg(e), 'error') }
}

// ---------- 挂靠（P1-2 唯一编辑入口；每次打开重新拉取，保证映射新鲜） ----------
async function openAttach(g: ApiGroup) {
  if (!canWrite.value) return
  attachGroup.value = g
  attachProgress.value = null
  // 每次打开重新 GET（他人在 Repos 侧新建分组/改动挂靠后数据已刷新）；失败回退缓存
  await refresh().catch(() => undefined)
  const attached = new Set(repoLinks.value.filter((l) => l.group_id === g.id).map((l) => l.repo_id))
  attachIds.value = repos.value.filter((r) => attached.has(r.id)).map((r) => r.id)
  attachDlg.value = true
}

async function saveAttach() {
  if (!attachGroup.value || attachSaving.value) return
  attachSaving.value = true
  attachProgress.value = { done: 0, total: 0 }
  try {
    const res = await saveGroupAttach(attachGroup.value.id, attachIds.value, {
      onProgress: (done, total) => (attachProgress.value = { done, total }),
    })
    if (res.ok) {
      attachDlg.value = false
      attachProgress.value = null
      toast('挂靠已保存，图谱将重建', 'success')
    } else {
      // 中途失败：modal 留开可续传；首个失败 toast 由拦截器弹出，这里补上下文文案
      toast(`第 ${res.done + 1} 个代码库挂靠失败，已停止。列表已刷新为最新状态，可直接重试剩余项`, 'warning')
    }
  } catch {
    // 初始映射拉取失败：toast 由拦截器弹出，modal 留开可重试
  } finally {
    attachSaving.value = false
  }
  await refresh()
}

// ---------- 接口 ----------
function openCreate() {
  if (!canWrite.value) return
  if (!groups.value.length) return toast('请先创建分组', 'error')
  resetForm({ id: null, groupId: currentId.value, name: '', type: 'HTTP', method: 'GET', endpoint: '', note: '', reqSchema: '', respSchema: '' })
  dlg.value = true
}
async function openEdit(row: ApiItem) {
  if (!canWrite.value) return
  try {
    // 参数树只挂在 GET /knot/apis/:id 的平铺 parameters 里，取回后重建 request/response 两棵树
    const { data } = await api.get(`/knot/apis/${row.id}`)
    const d = data.data
    resetForm({
      id: d.id, groupId: d.groupId, name: d.name, type: d.type, method: d.method || 'GET',
      endpoint: d.endpoint, note: d.note || '',
      reqSchema: paramsToSchemaText(d.parameters || [], 'request'),
      respSchema: paramsToSchemaText(d.parameters || [], 'response'),
    })
    dlg.value = true
  } catch (e) { toast(errMsg(e), 'error') }
}
async function save() {
  if (saving.value) return
  await runSave(async () => {
    const f = { ...form }
    // groupId 始终随 body 提交：新建必填；编辑时与原组相同则原组保留，不同即移动
    const base = { groupId: f.groupId, name: f.name.trim(), endpoint: f.endpoint.trim(), method: f.type === 'HTTP' ? f.method : '', type: f.type, note: f.note || '' }
    const req = f.reqSchema.trim() ? JSON.parse(f.reqSchema) : undefined
    const resp = f.respSchema.trim() ? JSON.parse(f.respSchema) : undefined
    saving.value = true
    try {
      let id = f.id as number
      if (id) await api.patch(`/knot/apis/${id}`, base)
      else id = (await api.post('/knot/apis', base)).data.data.id
      // request/response 各提交一次参数树；留空跳过（不覆盖已存参数）
      if (req !== undefined) await api.put(`/knot/apis/${id}/parameters`, { paramType: 'request', parameters: schemaToNodes(req) })
      if (resp !== undefined) await api.put(`/knot/apis/${id}/parameters`, { paramType: 'response', parameters: schemaToNodes(resp) })
      dlg.value = false
      refresh()
    } catch (e) { toast(errMsg(e), 'error') } finally { saving.value = false }
  })
}
async function del(row: ApiItem) {
  if (!canWrite.value) return
  if (!(await confirmDialog(`删除接口 ${row.name}？`))) return
  await api.delete(`/knot/apis/${row.id}`)
  refresh()
}
async function dup(row: ApiItem) {
  if (!canWrite.value) return
  try {
    await api.post(`/knot/apis/${row.id}/duplicate`)
    toast('已复制', 'success')
    refresh()
  } catch (e) { toast(errMsg(e), 'error') }
}

// ---------- JSON Schema ↔ ParamNode ----------
const TYPE_MAP: Record<string, string> = { integer: 'number', number: 'number', string: 'string', boolean: 'boolean', array: 'array', object: 'object' }
function schemaType(s: any): string {
  const t = typeof s?.type === 'string' ? TYPE_MAP[s.type] : ''
  return t || (s?.properties ? 'object' : 'string')
}
function schemaToNodes(schema: any): ParamNode[] {
  const props = schema?.properties
  if (!props || typeof props !== 'object') return []
  const req = new Set(Array.isArray(schema.required) ? schema.required : [])
  return Object.keys(props).map((k) => propertyToNode(k, props[k], req.has(k)))
}
function propertyToNode(name: string, s: any, required: boolean): ParamNode {
  const type = schemaType(s)
  const node: ParamNode = { name, type, required, description: typeof s?.description === 'string' ? s.description : '', children: [] }
  if (type === 'object') node.children = schemaToNodes(s)
  else if (type === 'array') node.children = itemsToNodes(s?.items)
  return node
}
function itemsToNodes(items: any): ParamNode[] {
  if (!items || typeof items !== 'object') return []
  if (schemaType(items) === 'object') return schemaToNodes(items)
  return [propertyToNode('item', items, false)]
}
// 反向：参数树 → JSON Schema，用于编辑时回填文本框
function paramsToSchemaText(flat: ParamRow[], paramType: string): string {
  const rows = flat.filter((p) => p.paramType === paramType)
  if (!rows.length) return ''
  const byId = new Map(rows.map((r) => [r.id, r]))
  const kids = new Map<number, ParamRow[]>()
  const roots: ParamRow[] = []
  for (const r of rows) {
    if (r.parentId != null && byId.has(r.parentId)) kids.set(r.parentId, [...(kids.get(r.parentId) || []), r])
    else roots.push(r)
  }
  const conv = (r: ParamRow): ParamNode => ({
    name: r.name, type: r.type, required: !!r.required, description: r.description || '',
    children: (kids.get(r.id) || []).map(conv),
  })
  return JSON.stringify(nodesToSchema(roots.map(conv)), null, 2)
}
function nodesToSchema(nodes: ParamNode[]): any {
  const properties: any = {}
  const required: string[] = []
  for (const n of nodes) { properties[n.name] = nodeToSchema(n); if (n.required) required.push(n.name) }
  return { type: 'object', properties, ...(required.length ? { required } : {}) }
}
function nodeToSchema(n: ParamNode): any {
  const s: any = { type: n.type }
  if (n.description) s.description = n.description
  if (n.type === 'object') {
    const required: string[] = []
    const properties: any = {}
    for (const c of n.children || []) { properties[c.name] = nodeToSchema(c); if (c.required) required.push(c.name) }
    s.properties = properties
    if (required.length) s.required = required
  } else if (n.type === 'array') {
    const kids = n.children || []
    if (kids.length === 1 && kids[0].name === 'item') s.items = nodeToSchema(kids[0])
    else if (kids.length) {
      const properties: any = {}
      const required: string[] = []
      for (const c of kids) { properties[c.name] = nodeToSchema(c); if (c.required) required.push(c.name) }
      s.items = { type: 'object', properties, ...(required.length ? { required } : {}) }
    }
  }
  return s
}

// ---------- 导入 ----------
function openImport() {
  if (!canWrite.value) return
  importFile.value = null
  importPreview.value = null
  importDlg.value = true
}
function onImportFile(e: Event) {
  importFile.value = (e.target as HTMLInputElement).files?.[0] || null
  importPreview.value = null
}
async function doImport(dryRun: boolean) {
  if (!importFile.value) return
  const fd = new FormData()
  fd.append('file', importFile.value)
  if (dryRun) fd.append('dryRun', 'true')
  importing.value = true
  try {
    const { data } = await api.post('/knot/import', fd)
    if (dryRun) {
      importPreview.value = data.data
    } else {
      toast(`已导入 ${data.data.apisImported} 个接口`, 'success')
      importDlg.value = false
      refresh()
    }
  } catch (e) { toast(errMsg(e), 'error') } finally { importing.value = false }
}

// ---------- 导出 ----------
function openExport() {
  exportScope.value = checkedIds.value.length ? 'selected' : 'group'
  exportDlg.value = true
}
async function doExport() {
  try {
    const { data, headers } = await api.post('/knot/export', { apiIds: exportIds.value, format: exportFormat.value }, { responseType: 'blob' })
    const m = /filename="?([^";]+)"?/.exec(headers['content-disposition'] || '')
    const blob = data instanceof Blob ? data : new Blob([data])
    const a = document.createElement('a')
    a.href = URL.createObjectURL(blob)
    a.download = m?.[1] || `knot-export.${exportFormat.value === 'html' ? 'html' : 'json'}`
    a.click()
    URL.revokeObjectURL(a.href)
    exportDlg.value = false
  } catch (e) {
    let msg = errMsg(e)
    if (e?.response?.data instanceof Blob) {
      try { msg = JSON.parse(await e.response.data.text()).error || msg } catch { /* keep default */ }
    }
    toast(msg, 'error')
  }
}

// P1-7：?group={gid} 直达选中分组（Repos 页徽标 / 旧跳转兜底）
onMounted(() => {
  const g = Number(route.query.group)
  if (g > 0) {
    currentId.value = g
    router.replace({ query: {} })
  }
})
</script>
