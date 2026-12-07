import { test, expect, type Page } from '@playwright/test'
import { watchConsole, login, expectNoErrors, PM, ADMIN } from './helpers'

// 每个页面：URL 加载、关键元素可见、无 console error。
// creds：默认产品角色；组织与权限/审计日志/设置(LLM) 为管理员分区，产品角色访问会被
// 设置页守卫重定向到通用分区，故这些页以管理员身份覆盖。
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
      // 演示数据至少有一条业务需求
      await expect(p.locator('tbody tr', { hasText: '对公账户余额查询' }).first()).toBeVisible()
    },
  },
  {
    path: '/projects',
    name: '项目',
    check: async (p) => {
      await expect(p.getByRole('button', { name: '新建项目' })).toBeVisible()
      // 页面含两表（项目表 + 项目成员表），取首个 thead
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
      // 空列表引导中也有一个「新建用例」，取工具栏首个
      await expect(p.getByRole('button', { name: '新建用例' }).first()).toBeVisible()
      await expect(p.locator('thead')).toContainText('关联需求')
      // 2026-11-22 裁决：点击行 → 右侧详情面板 + ?case= 同步（可分享），不再靠编辑弹窗看内容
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
      // 演示世界若无运行记录则为空态引导；有记录则渲染卡片行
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
      // 种子默认模板（demo 批次改英文名：Spec Default）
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
    // sidebar IA §12：组织与权限为管理员设置分区（org:write），产品角色会被重定向，用管理员覆盖
    path: '/org',
    name: '组织与权限',
    creds: ADMIN,
    check: async (p) => {
      await expect(p.getByRole('button', { name: '邀请人员' })).toBeVisible()
      await expect(p.getByText('组织架构').first()).toBeVisible()
    },
  },
  {
    // 同上：审计日志分区需 audit:read，用管理员覆盖
    path: '/audit',
    name: '审计日志',
    creds: ADMIN,
    check: async (p) => {
      await expect(p.getByRole('table').first().locator('thead')).toContainText('操作人')
      // 演示数据有登录审计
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
    // 设置拆分区后 LLM 配置在「大模型设置」分区（llm:write，管理员），产品角色只见 通用/模板/环境探测
    path: '/settings/integrations',
    name: '设置',
    creds: ADMIN,
    check: async (p) => {
      // After the settings IA change, /settings/integrations holds providers,
      // bindings and the webhook card. The "大模型设置" heading no longer exists.
      await expect(p.getByRole('heading', { name: 'CI 发布 Webhook' })).toBeVisible()
      // "测试连接" lives only in the add/edit provider form. The page-level
      // entry point is the "新增服务" button.
      await expect(p.getByRole('button', { name: '新增服务' })).toBeVisible()
      // 环境探测开关在「环境探测」分区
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
    // 演示世界带多条 pipeline 记录 → 卡片列表
    const cards = page.locator('.card.cursor-pointer')
    await expect(cards.first()).toBeVisible()
    await cards.first().click()
    // 卡片即入口 → 嵌套 key 的工作台路由
    await expect(page).toHaveURL(/\/projects\/P\d+\/pipelines\/PL\d+$/)
    // 文件 tab 默认激活；演示世界无真实 worktree → 回退 diff_stat 的空态
    await expect(page.getByRole('tab', { name: '文件' })).toHaveAttribute('aria-selected', 'true')
    await expect(page.getByText('暂无文件变更', { exact: false })).toBeVisible()
    await expect(page.getByRole('tab', { name: '日志' })).toBeVisible()
    // 发起实现向导
    await page.goto('/implementation/new')
    await expect(page.getByRole('heading', { name: '发起实现' })).toBeVisible()
    await expectNoErrors(errors)
  })

  test('API 接口页客户端内导航加载正常', async ({ page }) => {
    const errors = watchConsole(page)
    await login(page, PM)
    await page.goto('/')
    // 元数据组（设计管理子项）自 docs-unification 批次起平铺，直接点击
    await page.locator('aside nav.menu a', { hasText: 'API 接口' }).click()
    await expect(page).toHaveURL(/\/apis$/)
    await expect(page.getByRole('button', { name: '新建接口' })).toBeVisible()
    await expect(page.getByRole('button', { name: '导入', exact: true })).toBeVisible()
    await expect(page.getByRole('table').first().locator('thead')).toContainText('方法 / 路径')
    await expectNoErrors(errors)
  })

  // 回归：GET /apis 曾被 /api 认证中间件按前缀匹配拦截返回 401 JSON。
  test('直接访问 /apis 返回应用页面而非 401 JSON', async ({ page }) => {
    await page.goto('/apis')
    const anyButton = page.getByRole('button', { name: '登录' }).or(page.getByRole('button', { name: '新建接口' })).first()
    await expect(anyButton).toBeVisible({ timeout: 5000 })
  })
})
