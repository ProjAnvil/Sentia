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
// QA 同时进不了服务与代码库页（物料域 material:write），UI 入口不可达。
// 既有坑：page.request 不共享 localStorage 的 Bearer token，须 authHeaders 手工附加。
import { test, expect } from '@playwright/test'
import { login, DEV, authHeaders, unwrap, wrapped } from './helpers'

// demo seed：测试工程师（testing 组，Jiade 项目 member）
const QA = { email: 'qa@jiade.demo', password: 'demo123' }

test.describe('AI 感知设计（Repos 行操作）', () => {
  test('DEV 派遣 → 轮询到 failed：行内 Result 文案 + toast + latest=failed', async ({ page }) => {
    await login(page, DEV)
    const headers = await authHeaders(page)
    const repos = await page.request.get('/api/repos', { headers }).then(unwrap)
    const repo = repos.find((r: any) => r.name === 'core-banking')
    expect(repo).toBeTruthy()

    await page.goto('/materials/repos')
    const row = page.locator('table tbody tr', { hasText: 'core-banking' }).first()
    await expect(row).toBeVisible()

    // 更多 ▾ → AI 感知设计（一次性派遣 enum/database/redis_key 全集）
    await row.getByRole('button', { name: '更多操作' }).click()
    await row.getByRole('button', { name: 'AI 感知设计' }).click()

    // 终态：e2e 无 LLM，消费者 ~1s 认领即 failed，首轮 2s 轮询必见失败
    // （行内 Result 文案 + error toast；toast 断言限定 .toast-item——行内
    // 失败文案同为 role=alert，否则 strict mode 双匹配）
    await expect(row.getByText('LLM not configured')).toBeVisible()
    await expect(page.locator('.toast-item').filter({ hasText: '感知失败' })).toBeVisible()

    // 后端真相：latest.status=failed、result 为明确错误信息
    const latest = await page.request
      .get(`/api/repos/${repo.id}/perception/latest`, { headers })
      .then(unwrap)
    expect(latest.status).toBe('failed')
    expect(latest.result).toContain('LLM not configured')
  })

  test('QA（无 entity:write）：POST /perceive 403（UI 入口被设置分区门禁挡住）', async ({ page }) => {
    // repo id 用 DEV 取（QA 对 /repos 列表未必有读权限，不依赖）
    await login(page, DEV)
    const devHeaders = await authHeaders(page)
    const repos = await page.request.get('/api/repos', { headers: devHeaders }).then(unwrap)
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

  // 卸载竞态回归（评审 Important）：轮询 GET 在途时 SPA 内离开 /materials/repos
  // （组件卸载、JS 上下文存活），响应返回后不得重挂定时器复活轮询链。
  // 确定性手法：page.route 扣住首轮 GET → 点击侧边栏跳转（SPA 路由，非 page.goto
  // ——整页导航会杀掉 JS 上下文，掩盖 bug）→ 放行响应（status=running）→
  // 未修复代码会在 2s（PERCEIVE_POLL_MS）后再发一次 GET；断言没有后续请求。
  test('卸载竞态：在途轮询 GET 响应返回后不复活轮询链', async ({ page }) => {
    await login(page, DEV)
    await page.goto('/materials/repos')
    const row = page.locator('table tbody tr', { hasText: 'core-banking' }).first()
    await expect(row).toBeVisible()

    let hold = false // 扣留模式开关（挂载期恢复路径的 GET 直接放行，不扣）
    let navDone = false
    let held = 0
    let afterNav = 0
    let release: (() => void) | undefined
    await page.route('**/api/repos/*/perception/latest', async (route) => {
      if (!hold) {
        await route.fulfill({ json: wrapped({ status: 'failed', result: 'stub' }) })
        return
      }
      held++
      if (navDone) afterNav++
      await new Promise<void>((resolve) => (release = resolve))
      release = undefined
      try {
        await route.fulfill({ json: wrapped({ status: 'running', kinds: 'enum' }) })
      } catch { /* 卸载竞态下请求可能已被中止，忽略 */ }
    })

    hold = true
    await row.getByRole('button', { name: '更多操作' }).click()
    await row.getByRole('button', { name: 'AI 感知设计' }).click()
    await expect
      .poll(() => held, { timeout: 10_000 })
      .toBe(1) // 首轮轮询 GET 已发出且被扣住在途

    // SPA 内卸载组件（侧边栏 → 版本规划；dashboard 菜单已下线，导航内无 a[href="/"]），再放行在途响应
    await page.locator('aside nav a[href="/sprints"]').click()
    await expect(page).toHaveURL(/\/sprints$/)
    navDone = true
    release!()

    // 未修复：running → schedulePerceivePoll → 2s 后新 GET（afterNav=1）
    await page.waitForTimeout(2500)
    expect(afterNav).toBe(0)
  })
})
