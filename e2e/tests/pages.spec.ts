import { test, expect, type Page } from '@playwright/test'
import { watchConsole, login, expectNoErrors, PM, ADMIN } from './helpers'

// for each page: URL loads, key elements visible, no console error.
// creds: product role by default; org and permissions / audit log / settings (LLM) are admin sections, so product role access is
// the settings page guard redirects to the general section, so these pages are covered as admin.
const PAGES: Array<{ path: string; name: string; creds?: { email: string; password: string }; check: (page: Page) => Promise<void> }> = [
  {
    path: '/',
    name: '仪表盘',
    check: async (p) => {
      await expect(p.getByText('业务需求总数')).toBeVisible()
      await expect(p.locator('.card').first()).toBeVisible()
    },
  },
  {
    path: '/features',
    name: '业务需求列表',
    check: async (p) => {
      await expect(p.getByRole('button', { name: '新建业务需求' })).toBeVisible()
      // Demo data has at least one business requirement
      await expect(p.locator('tbody tr', { hasText: '对公账户余额查询' }).first()).toBeVisible()
    },
  },
  {
    path: '/projects',
    name: '项目',
    check: async (p) => {
      await expect(p.getByRole('button', { name: '新建项目' })).toBeVisible()
      // The page has two tables (project table + member table); take the first thead
      await expect(p.locator('thead').first()).toContainText('归属组')
    },
  },
  {
    path: '/repos',
    name: '代码库',
    check: async (p) => {
      await expect(p.getByRole('button', { name: '接入代码库' })).toBeVisible()
      await expect(p.getByRole('table').first().locator('thead')).toContainText('地址 / 路径')
    },
  },
  {
    path: '/databases',
    name: '数据库',
    check: async (p) => {
      await expect(p.getByRole('button', { name: '注册数据库' })).toBeVisible()
      await expect(p.locator('thead')).toContainText('最新快照')
    },
  },
  {
    path: '/design/cache',
    name: '缓存设计',
    check: async (p) => {
      await expect(p.getByRole('button', { name: '录入 Key 设计' })).toBeVisible()
      await expect(p.locator('thead')).toContainText('Key 模式')
    },
  },
  {
    path: '/test-cases',
    name: '测试用例',
    check: async (p) => {
      // The empty-list guide also has a create-case button; take the first one in the toolbar
      await expect(p.getByRole('button', { name: '新建用例' }).first()).toBeVisible()
      await expect(p.locator('thead')).toContainText('关联需求')
      // 2026-11-22 ruling: clicking a row opens the right-side detail panel and syncs ?case= (shareable); the edit modal is no longer used to view content
      if (await p.locator('tbody tr').count()) {
        await p.locator('tbody tr').first().click()
        const panel = p.locator('[data-testid="case-detail-body"]')
        await expect(panel).toBeVisible()
        await expect(p).toHaveURL(/case=/)
        await p.locator('[data-testid="detail-panel-close"]').click()
        await expect(p).not.toHaveURL(/case=/)
      }
    },
  },
  {
    // Implementation runs list (2026-11-22 redesign): the single dispatch entry + card list
    path: '/implementation',
    name: '实现',
    check: async (p) => {
      await expect(p.getByRole('button', { name: '发起实现' })).toBeVisible()
      await expect(p.getByText('所有实现运行')).toBeVisible()
      // The demo world shows an empty-state guide when it has no run records; otherwise it renders card rows
      const empty = p.getByText('还没有实现记录')
      const cards = p.locator('.card.cursor-pointer')
      await expect(empty.or(cards.first())).toBeVisible()
    },
  },
  {
    path: '/templates',
    name: '生成模板',
    check: async (p) => {
      await expect(p.getByRole('button', { name: '新建模板' })).toBeVisible()
      // Seed default template (demo batch renamed it to English: Spec Default)
      await expect(p.locator('tbody tr', { hasText: 'Spec Default' }).first()).toBeVisible()
    },
  },
  {
    path: '/sprints',
    name: '周期',
    check: async (p) => {
      await expect(p.getByRole('button', { name: '新建版本规划' })).toBeVisible()
      await expect(p.locator('thead')).toContainText('业务需求数')
    },
  },
  {
    path: '/releases',
    name: '发布记录',
    check: async (p) => {
      await expect(p.locator('thead')).toContainText('CI Webhook')
    },
  },
  {
    path: '/probes',
    name: '机器环境',
    check: async (p) => {
      await expect(p.getByRole('button', { name: '重新探测' })).toBeVisible()
      await expect(p.locator('thead')).toContainText('版本')
    },
  },
  {
    // sidebar IA section 12: org and permissions are an admin settings section (org:write); product roles are redirected, so override with an admin
    path: '/org',
    name: '组织与权限',
    creds: ADMIN,
    check: async (p) => {
      await expect(p.getByRole('button', { name: '邀请人员' })).toBeVisible()
      await expect(p.getByText('组织架构').first()).toBeVisible()
    },
  },
  {
    // same as above: the audit log section needs audit:read, so override with an admin
    path: '/audit',
    name: '审计日志',
    creds: ADMIN,
    check: async (p) => {
      await expect(p.getByRole('table').first().locator('thead')).toContainText('操作人')
      // Demo data has login audit rows
      await expect(p.locator('tbody tr').first()).toBeVisible()
    },
  },
  {
    path: '/chat',
    name: 'Chatbot',
    check: async (p) => {
      await expect(p.getByRole('button', { name: '新会话' })).toBeVisible()
      await expect(p.getByPlaceholder(/问点什么/)).toBeVisible()
    },
  },
  {
    // after the settings split, LLM config is in the LLM settings section (llm:write, admin); the product role sees only general/templates/environment probes
    path: '/settings/integrations',
    name: '设置',
    creds: ADMIN,
    check: async (p) => {
      // After the settings IA change, /settings/integrations holds providers,
      // bindings and the webhook card. The "LLM settings" heading no longer exists.
      await expect(p.getByRole('heading', { name: 'CI 发布 Webhook' })).toBeVisible()
      // "Test connection" lives only in the add/edit provider form. The page-level
      // entry point is the "Add service" button.
      await expect(p.getByRole('button', { name: '新增服务' })).toBeVisible()
      // The environment probe switch is in the environment probe section
      await p.goto('/settings/probes')
      await expect(p.getByRole('heading', { name: '环境探测开关' })).toBeVisible()
    },
  },
  {
    // human-key cutover: feature detail nests under the project and addresses by key
    // (seed data: project 1 → P0001, feature 1 → F0001, backfilled in id order)
    path: '/projects/P0001/features/F0001',
    name: '业务需求详情',
    check: async (p) => {
      await expect(p.locator('h3', { hasText: '对公账户余额查询' })).toBeVisible()
      await expect(p.getByRole('button', { name: '影响面' })).toBeVisible()
      await expect(p.getByText('需求条目（B1 产出）')).toBeVisible()
    },
  },
]

test.describe('页面加载', () => {
  for (const pg of PAGES) {
    test(`${pg.name} (${pg.path}) 加载无 console error`, async ({ page }) => {
      const errors = watchConsole(page)
      await login(page, pg.creds ?? PM)
      await page.goto(pg.path)
      await pg.check(page)
      await expectNoErrors(errors)
    })
  }

  test('实现页深链流：卡片进入工作台，文件 tab 默认开；发起实现向导加载', async ({ page }) => {
    const errors = watchConsole(page)
    await login(page, PM)
    await page.goto('/implementation')
    // the demo world has several pipeline records -> card list
    const cards = page.locator('.card.cursor-pointer')
    await expect(cards.first()).toBeVisible()
    await cards.first().click()
    // card is the entry -> the nested key workbench route
    await expect(page).toHaveURL(/\/projects\/P\d+\/pipelines\/PL\d+$/)
    // file tab active by default; the demo world has no real worktree, so it falls back to the diff_stat empty state
    await expect(page.getByRole('tab', { name: '文件' })).toHaveAttribute('aria-selected', 'true')
    await expect(page.getByText('暂无文件变更', { exact: false })).toBeVisible()
    await expect(page.getByRole('tab', { name: '日志' })).toBeVisible()
    // start implementation wizard
    await page.goto('/implementation/new')
    await expect(page.getByRole('heading', { name: '发起实现' })).toBeVisible()
    await expectNoErrors(errors)
  })

  test('API 接口页客户端内导航加载正常', async ({ page }) => {
    const errors = watchConsole(page)
    await login(page, PM)
    await page.goto('/')
    // the metadata group (design management items) has been flat since the docs-unification batch, clickable directly
    await page.locator('aside nav.menu a', { hasText: 'API 接口' }).click()
    await expect(page).toHaveURL(/\/apis$/)
    await expect(page.getByRole('button', { name: '新建接口' })).toBeVisible()
    await expect(page.getByRole('button', { name: '导入', exact: true })).toBeVisible()
    await expect(page.getByRole('table').first().locator('thead')).toContainText('方法 / 路径')
    await expectNoErrors(errors)
  })

  // regression: GET /apis was once intercepted by the /api auth middleware prefix match and returned 401 JSON.
  test('直接访问 /apis 返回应用页面而非 401 JSON', async ({ page }) => {
    await page.goto('/apis')
    const anyButton = page.getByRole('button', { name: '登录' }).or(page.getByRole('button', { name: '新建接口' })).first()
    await expect(anyButton).toBeVisible({ timeout: 5000 })
  })
})
