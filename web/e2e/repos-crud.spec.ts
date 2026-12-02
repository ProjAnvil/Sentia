// Repos 页 UI 本体（注册弹窗表单）：此前 repo-scan.spec 只经 page.request API 造数，
// 注册表单的字段级校验与创建落行从未在 UI 层被断言过（2026-11-15 覆盖盘点缺口 G1）。
//
// 造数沿 repo-scan.spec 的既定手法：非 git 本地目录（head 恒 ""，auto-perception
// 每轮都真跑 native 链但必到 terminal），注册后用 progress 端点等 terminal，末尾
// DELETE /repos 清理，不污染共享 server 的后续用例。
import { test, expect, type Page } from '@playwright/test'
import fs from 'node:fs'
import { login, ADMIN, DEV, PM, QA, QA2, authHeaders, unwrap } from './helpers'

const FIXTURE_ROOT = '/tmp/sentia-repos-crud-e2e'

// registerViaUi 在 Repos 页打开注册弹窗、填表并保存，返回创建的 repo JSON。
// 名称/地址输入无 label 绑定，按「legend 文本 → 所在 fieldset 的 input」结构定位
// （daisyUI 红线：不用样式 class）。
async function registerViaUi(page: Page, name: string, url: string) {
  await page.getByRole('button', { name: '接入代码库' }).click()
  const dlg = page.getByRole('dialog')
  await expect(dlg).toBeVisible()
  await dlg.locator('fieldset').filter({ hasText: '名称' }).locator('input').first().fill(name)
  await dlg.locator('input[placeholder="git 地址或本地目录路径"]').fill(url)
  const respP = page.waitForResponse(
    (r) => r.request().method() === 'POST' && new URL(r.url()).pathname === '/api/repos',
  )
  await dlg.getByRole('button', { name: '保存' }).click()
  const resp = await respP
  expect(resp.status(), '注册 POST /api/repos 应为 200').toBe(200)
  return unwrap(resp)
}

// waitAutoPerception 等注册触发的后台 auto-perception 到 terminal（done/skipped）。
async function waitAutoPerception(page: Page, headers: Record<string, string>, repoId: number) {
  await expect
    .poll(async () => {
      const p = await page.request.get(`/api/repos/${repoId}/scan/progress`, { headers }).then(unwrap)
      return p.state
    }, { timeout: 30_000, message: '注册后的 auto-perception 应到达 terminal' })
    .toMatch(/done|skipped/)
}

test.describe('代码库注册（Repos 页本体）', () => {
  test('project roles can create by kb:add while edit/delete stay material:write', async ({ page }) => {
    const roles = [
      { user: PM, label: 'owner' },
      { user: DEV, label: 'maintainer' },
      { user: QA, label: 'lead' },
      { user: QA2, label: 'viewer' },
    ]
    for (const { user, label } of roles) {
      await login(page, user)
      await page.goto('/repos')
      const add = page.locator('.ml-auto').getByRole('button', { name: '接入代码库' })
      if (label === 'viewer') await expect(add, `${label} cannot create`).toHaveAttribute('aria-disabled', 'true')
      else await expect(add, `${label} can create`).not.toHaveAttribute('aria-disabled', 'true')
      // The More dropdown hides its items from the accessibility tree until opened.
      await page.getByRole('button', { name: '更多操作' }).first().click()
      await expect(page.getByRole('button', { name: '编辑', exact: true }).first(), `${label} cannot edit`).toBeDisabled()
      await expect(page.getByRole('button', { name: '删除', exact: true }).first(), `${label} cannot delete`).toBeDisabled()
      await page.keyboard.press('Escape')

      if (label !== 'viewer') {
        await add.click()
        const dlg = page.getByRole('dialog')
        await dlg.getByRole('tab', { name: 'SCV' }).click()
        await expect(dlg.getByRole('button', { name: '接入' }).first(), `${label} can add an SCV repo`).not.toHaveAttribute('aria-disabled', 'true')
      }
    }
  })

  test('空提交：名称/地址字段级错误出现且不发请求', async ({ page }) => {
    await login(page, ADMIN)
    await page.goto('/repos')
    await page.getByRole('button', { name: '接入代码库' }).click()
    const dlg = page.getByRole('dialog')
    await expect(dlg).toBeVisible()

    let posted = false
    page.on('request', (r) => {
      if (r.method() === 'POST' && new URL(r.url()).pathname === '/api/repos') posted = true
    })
    await dlg.getByRole('button', { name: '保存' }).click()

    await expect(dlg.getByRole('alert').filter({ hasText: '请输入名称' })).toBeVisible()
    await expect(dlg.getByRole('alert').filter({ hasText: '请输入地址或本地路径' })).toBeVisible()
    expect(posted, '校验失败不得发出 POST /api/repos').toBe(false)
  })

  test('填写名称+本地路径保存：行出现并可见地址', async ({ page }) => {
    await login(page, ADMIN)
    await page.goto('/repos')
    const headers = await authHeaders(page)

    const dir = `${FIXTURE_ROOT}-${Date.now()}`
    fs.mkdirSync(dir, { recursive: true })
    fs.writeFileSync(`${dir}/main.go`, 'package main\n')
    const name = `repos-crud-e2e-${Date.now() % 100000}`

    let repoId = 0
    let passed = false
    try {
      const repo = await registerViaUi(page, name, dir)
      repoId = repo.id
      await expect(page.getByRole('cell', { name, exact: true })).toBeVisible()
      await expect(page.getByRole('cell', { name: dir })).toBeVisible()
      await waitAutoPerception(page, headers, repo.id)
      passed = true
    } finally {
      if (repoId) {
        const del = await page.request.delete(`/api/repos/${repoId}`, { headers })
        if (passed && !del.ok()) throw new Error(`清理 DELETE /repos/${repoId} -> ${del.status()}`)
      }
      fs.rmSync(dir, { recursive: true, force: true })
    }
  })

  // UIUX-H busy 态：More 菜单「文件 / KB」await 拉数据后才开弹窗——慢响应下此前点击无
  // 任何反馈。busyMenuId 单飞锁：点击后该菜单项 disabled + spinner，弹窗打开即释放。
  test('More 菜单 KB 项 busy 态：慢 GET 下 disabled + spinner，完成后 KB 弹窗打开', async ({ page }) => {
    await login(page, ADMIN)
    await page.goto('/repos')

    // 延迟 500ms 后 fulfill 转交真实响应（route.fetch 必须转交——裸 fetch 会让请求永久挂起）
    await page.route(/\/api\/repos\/\d+\/kb$/, async (route) => {
      if (route.request().method() !== 'GET') {
        await route.continue()
        return
      }
      const resp = await route.fetch()
      await page.waitForTimeout(500)
      await route.fulfill({ response: resp })
    })

    const row = page.getByRole('row', { name: /core-banking/ })
    await row.getByRole('button', { name: '更多操作' }).click()
    const kbItem = page.getByRole('button', { name: 'KB', exact: true })
    await kbItem.click()

    // busy 窗口内：菜单项真 disabled + spinner 可见（连点被锁死）
    await expect(kbItem).toBeDisabled()
    await expect(kbItem.locator('.loading')).toBeVisible()

    // GET 落地：KB 弹窗打开（感知 KB 标题）。弹窗夺焦后 dropdown 菜单收起，
    // 菜单项脱离可达树——busy 释放态由 apis.spec 的编辑按钮用例覆盖（表内按钮不收起）。
    const dlg = page.locator('dialog[open]')
    await expect(dlg).toContainText('感知 KB · core-banking')
  })
})
