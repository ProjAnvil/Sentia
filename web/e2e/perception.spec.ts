// AI 感知派遣（Task 10）：Repos 行操作「AI 感知设计」→ POST /perceive 202 →
// 2s 轮询 /perception/latest → 终态呈现。
// 确定性选型：e2e webServer 链路（demo 预置 + serve）不设 SENTIA_LLM_BASE，
// demo seed 不写 llm.base（internal/demo 无 llm 相关 seed）→ 进程内消费者
// 确定性 fail-fast，Result 固定含「LLM 未配置」——因此断言失败路径（行内
// Result 文案 + error toast + latest.status=failed）。done→草稿跳转需真 LLM
// 或带 function calling 的 OpenAI 兼容 stub，非确定性，不纳入 e2e（Go 侧
// agent_test 以 scriptedModel 覆盖 done 语义）。
// RBAC：PM 是 Jiade 项目 owner（项目叠加放行 entity:write，202 非负例）——
// 用 QA（testing 组、项目 member、无全局也无叠加 entity:write）断言 403；
// QA 同时进不了 /settings/repos 分区，UI 入口不可达。
// 既有坑：page.request 不共享 localStorage 的 Bearer token，须 authHeaders 手工附加。
import { test, expect } from '@playwright/test'
import { login, DEV, authHeaders } from './helpers'

// demo seed：测试工程师（testing 组，Jiade 项目 member）
const QA = { email: 'qa@jiade.demo', password: 'demo123' }

test.describe('AI 感知设计（Repos 行操作）', () => {
  test('DEV 派遣 → 轮询到 failed：行内 Result 文案 + toast + latest=failed', async ({ page }) => {
    await login(page, DEV)
    const headers = await authHeaders(page)
    const repos = await page.request.get('/api/repos', { headers }).then((r) => r.json())
    const repo = repos.find((r: any) => r.name === 'core-banking')
    expect(repo).toBeTruthy()

    await page.goto('/settings/repos')
    const row = page.locator('table tbody tr', { hasText: 'core-banking' }).first()
    await expect(row).toBeVisible()

    // 更多 ▾ → AI 感知设计（一次性派遣 enum/database/redis_key 全集）
    await row.getByRole('button', { name: '更多操作' }).click()
    await row.getByRole('button', { name: 'AI 感知设计' }).click()

    // 终态：e2e 无 LLM，消费者 ~1s 认领即 failed，首轮 2s 轮询必见失败
    // （行内 Result 文案 + error toast；toast 断言限定 .toast-item——行内
    // 失败文案同为 role=alert，否则 strict mode 双匹配）
    await expect(row.getByText('LLM 未配置')).toBeVisible()
    await expect(page.locator('.toast-item').filter({ hasText: '感知失败' })).toBeVisible()

    // 后端真相：latest.status=failed、result 为明确错误信息
    const latest = await page.request
      .get(`/api/repos/${repo.id}/perception/latest`, { headers })
      .then((r) => r.json())
    expect(latest.status).toBe('failed')
    expect(latest.result).toContain('LLM 未配置')
  })

  test('QA（无 entity:write）：POST /perceive 403（UI 入口被设置分区门禁挡住）', async ({ page }) => {
    // repo id 用 DEV 取（QA 对 /repos 列表未必有读权限，不依赖）
    await login(page, DEV)
    const devHeaders = await authHeaders(page)
    const repos = await page.request.get('/api/repos', { headers: devHeaders }).then((r) => r.json())
    const repo = repos.find((r: any) => r.name === 'core-banking')
    expect(repo).toBeTruthy()

    await login(page, QA)
    const qaHeaders = await authHeaders(page)
    const resp = await page.request.post(`/api/repos/${repo.id}/perceive`, {
      headers: qaHeaders,
      data: { kinds: ['enum'] },
    })
    expect(resp.status()).toBe(403)
  })
})
