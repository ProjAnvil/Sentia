// The knowledge base page uses one model: project kbcli bases. SCV analysis
// directories are addable bases. The standalone repo four-document browser is
// no longer a second view on this page.
import { expect, test } from '@playwright/test'
import { ADMIN, login } from './helpers'

test.describe('知识库页', () => {
  test('侧栏入口进入单一知识库模型，不再显示代码库文档视图', async ({ page }) => {
    await login(page, ADMIN)
    const nav = page.getByRole('navigation', { name: '主导航' })
    const kbLink = nav.getByRole('link', { name: '知识库', exact: true })
    await expect(kbLink).toBeVisible()
    await kbLink.click()
    await page.goto('/knowledge-base?project=P0001')

    await expect(page).toHaveURL(/\/knowledge-base\?project=P0001$/)
    await expect(page.locator('header span.font-semibold')).toHaveText('知识库')
    await expect(page.locator('section[aria-label="项目知识库"]')).toBeVisible()
    await expect(page.locator('section[aria-label="当前项目知识库"]')).toBeVisible()
    await expect(page.locator('section[aria-label="添加知识库"]')).toBeVisible()
    await expect(page.locator('section[aria-label="发现的知识库"]')).toBeVisible()
    await expect(page.locator('section[aria-label="索引状态"]')).toBeVisible()

    await expect(page.getByRole('button', { name: '代码库文档' })).toHaveCount(0)
    await expect(page.getByRole('navigation', { name: '代码库列表' })).toHaveCount(0)
    await expect(page.getByRole('searchbox')).toHaveCount(0)
  })
})
