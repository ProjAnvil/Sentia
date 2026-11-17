import { test, expect, type Page } from '@playwright/test'
import { watchConsole, login, expectNoErrors, PM } from './helpers'

// 每个页面：URL 加载、关键元素可见、无 console error
const PAGES: Array<{ path: string; name: string; check: (page: Page) => Promise<void> }> = [
  {
    path: '/',
    name: '仪表盘',
    check: async (p) => {
      await expect(p.getByText('功能总数')).toBeVisible()
      await expect(p.locator('.card').first()).toBeVisible()
    },
  },
  {
    path: '/features',
    name: '功能列表',
    check: async (p) => {
      await expect(p.getByRole('button', { name: '新建功能' })).toBeVisible()
      // 演示数据至少有一条功能
      await expect(p.locator('tbody tr', { hasText: '对公账户余额查询' }).first()).toBeVisible()
    },
  },
  {
    path: '/projects',
    name: '项目',
    check: async (p) => {
      await expect(p.getByRole('button', { name: '新建项目' })).toBeVisible()
      await expect(p.locator('thead')).toContainText('归属组')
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
      await expect(p.getByRole('button', { name: '新建用例' })).toBeVisible()
      await expect(p.locator('thead')).toContainText('关联需求')
    },
  },
  {
    path: '/templates',
    name: '生成模板',
    check: async (p) => {
      await expect(p.getByRole('button', { name: '新建模板' })).toBeVisible()
      // 种子默认模板（同名多版本，取第一条）
      await expect(p.locator('tbody tr', { hasText: 'spec-默认' }).first()).toBeVisible()
    },
  },
  {
    path: '/sprints',
    name: '周期',
    check: async (p) => {
      await expect(p.getByRole('button', { name: '新建迭代' })).toBeVisible()
      await expect(p.locator('thead')).toContainText('功能数')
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
    path: '/org',
    name: '组织与权限',
    check: async (p) => {
      await expect(p.getByRole('button', { name: '邀请人员' })).toBeVisible()
      await expect(p.locator('thead')).toContainText('激活组')
    },
  },
  {
    path: '/audit',
    name: '审计日志',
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
    path: '/settings',
    name: '设置',
    check: async (p) => {
      await expect(p.getByRole('heading', { name: 'LLM 配置' })).toBeVisible()
      await expect(p.getByText('CI 发布 Webhook')).toBeVisible()
      await expect(p.getByText('环境探测开关')).toBeVisible()
      await expect(p.getByRole('button', { name: '测试连接' })).toBeDisabled()
    },
  },
  {
    // human-key cutover: feature detail nests under the project and addresses by key
    // (seed data: project 1 → P0001, feature 1 → F0001, backfilled in id order)
    path: '/projects/P0001/features/F0001',
    name: '功能详情',
    check: async (p) => {
      await expect(p.locator('h3', { hasText: '对公账户余额查询' })).toBeVisible()
      await expect(p.getByRole('button', { name: '启动 Workflow' })).toBeVisible()
      await expect(p.getByText('需求条目（B1 产出）')).toBeVisible()
    },
  },
]

test.describe('页面加载', () => {
  for (const pg of PAGES) {
    test(`${pg.name} (${pg.path}) 加载无 console error`, async ({ page }) => {
      const errors = watchConsole(page)
      await login(page, PM)
      await page.goto(pg.path)
      await pg.check(page)
      await expectNoErrors(errors)
    })
  }

  test('API 接口页客户端内导航加载正常', async ({ page }) => {
    const errors = watchConsole(page)
    await login(page, PM)
    await page.goto('/')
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
