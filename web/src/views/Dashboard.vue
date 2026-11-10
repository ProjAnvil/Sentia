<template>
  <div>
    <!-- 首次使用引导 -->
    <div v-if="onboarding && !onboarding.done" class="card bg-gradient-to-br from-primary/10 to-base-100 shadow-sm mb-4">
      <div class="card-body p-5">
        <div class="flex items-center justify-between flex-wrap gap-2">
          <h3 class="font-bold">欢迎使用 Sentia — 按这几步让团队跑起来</h3>
          <span class="text-xs text-base-content/50">完成后此卡片自动消失</span>
        </div>
        <ul class="mt-3 space-y-2">
          <li v-for="(s, i) in onboarding.steps" :key="s.key" class="flex items-center gap-3">
            <span
              class="w-6 h-6 rounded-full flex items-center justify-center text-xs shrink-0"
              :class="s.done ? 'bg-success text-success-content' : 'bg-base-300 text-base-content/60'"
            >{{ s.done ? '✓' : i + 1 }}</span>
            <span class="text-sm" :class="s.done ? 'line-through text-base-content/40' : ''">{{ s.label }}</span>
            <span v-if="s.optional" class="badge badge-xs badge-ghost">可选</span>
            <router-link v-if="!s.done" :to="s.route" class="btn btn-xs btn-outline ml-auto">去设置</router-link>
          </li>
        </ul>
      </div>
    </div>

    <div class="grid grid-cols-2 md:grid-cols-4 xl:grid-cols-8 gap-3">
      <div v-for="(v, k) in stats.features_by_state || {}" :key="k" class="card bg-base-100 shadow-sm">
        <div class="card-body p-4 text-center">
          <div class="text-2xl font-bold text-primary">{{ v }}</div>
          <div class="text-xs text-base-content/60">{{ stateName(k) }}</div>
        </div>
      </div>
      <div class="card bg-base-100 shadow-sm">
        <div class="card-body p-4 text-center">
          <div class="text-2xl font-bold">{{ stats.feature_total || 0 }}</div>
          <div class="text-xs text-base-content/60">功能总数</div>
        </div>
      </div>
    </div>

    <div class="grid md:grid-cols-2 gap-3 mt-4">
      <div class="card bg-base-100 shadow-sm">
        <div class="card-body p-4">
          <p>代码库：{{ stats.repo_count || 0 }}</p>
          <p>API 接口：{{ stats.api_count || 0 }}</p>
          <p>探测到的运行时：{{ stats.probe_count || 0 }}</p>
        </div>
      </div>
      <div class="card bg-base-100 shadow-sm">
        <div class="card-body p-4">
          <p>已发布 feature：{{ stats.cycle?.released || 0 }}</p>
          <p>平均交付周期（天）：{{ fmtDays(stats.cycle?.avg_cycle_days) }}</p>
          <p class="text-xs text-base-content/50">北极星：发布后 N 个 feature 平均周期 vs 前 N 个，缩短 ≥40%</p>
        </div>
      </div>
    </div>

    <h4 class="font-semibold mt-6 mb-2">过程指标</h4>
    <div class="grid md:grid-cols-3 gap-3">
      <div class="card bg-base-100 shadow-sm">
        <div class="card-body p-4 text-center">
          <div class="text-2xl font-bold text-primary">{{ (stats.process?.gate_pass_rate ?? 0).toFixed(0) }}%</div>
          <div class="text-xs text-base-content/60">gate 一次通过率（{{ stats.process?.gate_approves || 0 }}/{{ (stats.process?.gate_approves || 0) + (stats.process?.gate_rejects || 0) }}）</div>
        </div>
      </div>
      <div class="card bg-base-100 shadow-sm">
        <div class="card-body p-4 text-center">
          <div class="text-2xl font-bold">{{ latestMonthCount }}</div>
          <div class="text-xs text-base-content/60">月均完成 workflow（本月）</div>
        </div>
      </div>
      <div class="card bg-base-100 shadow-sm">
        <div class="card-body p-4 text-center">
          <div class="text-2xl font-bold">{{ stats.process?.chatbot_weekly_active || 0 }}</div>
          <div class="text-xs text-base-content/60">chatbot 周活跃会话</div>
        </div>
      </div>
    </div>
    <div v-if="(stats.process?.workflows_done_months || []).length" class="card bg-base-100 shadow-sm mt-3">
      <div class="card-body p-4">
        <p v-for="m in stats.process.workflows_done_months" :key="m.month" class="text-sm">
          {{ m.month }}：完成 {{ m.count }} 个 workflow
        </p>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { api } from '../api/http'

const stats = ref<any>({})
const onboarding = ref<any>(null)
const names: Record<string, string> = {
  draft: '草稿', specified: '已出 spec', planned: '已排期', in_test: '测试中',
  accepted: '已验收', released: '已发布', archived: '已归档',
}
const stateName = (k: string) => names[k] || k
const fmtDays = (v: any) => (v ? Number(v).toFixed(1) : '-')
const latestMonthCount = computed(() => stats.value.process?.workflows_done_months?.[0]?.count ?? 0)

onMounted(async () => {
  const [{ data }, { data: ob }] = await Promise.all([
    api.get('/stats/dashboard'),
    api.get('/onboarding'),
  ])
  stats.value = data
  onboarding.value = ob
})
</script>
