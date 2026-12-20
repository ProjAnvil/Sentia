// Workflow follower e2e: a participant adds a follower through the real API,
// then the follower sees changes and comments on a node detail, but cannot
// manage followers or reach the workflow action endpoints.
import { test, expect } from '@playwright/test'
import { login, ADMIN, PADMIN, authHeaders, unwrap, collectPageErrors } from './helpers'

test('workflow follower sees changes and comments without workflow write rights', async ({ page }) => {
  const pageErrors = collectPageErrors(page)
  await login(page, ADMIN)
  const adminHeaders = await authHeaders(page)

  const runs = await page.request.get('/api/runs', { headers: adminHeaders }).then(unwrap)
  expect(runs.length, 'demo seed provides at least one workflow run').toBeGreaterThan(0)
  const runId = runs[0].id

  const users = await page.request.get('/api/users', { headers: adminHeaders }).then(unwrap)
  const target = users.find((u: any) => u.email === PADMIN.email)
  expect(target, 'follower candidate exists in the demo user directory').toBeTruthy()

  const added = await page.request.post(`/api/watch/runs/${runId}/watchers`, {
    headers: adminHeaders, data: { user_id: target.id },
  })
  expect(added.status(), 'admin can add a follower').toBe(200)
  // The watch list itself is relation-based: add the admin too so its UI lands on the run.
  const me = await page.request.get('/api/auth/me', { headers: adminHeaders }).then(unwrap)
  await page.request.post(`/api/watch/runs/${runId}/watchers`, {
    headers: adminHeaders, data: { user_id: me.user.id },
  })
  const watched = await page.request.get('/api/watch/runs', { headers: adminHeaders }).then(unwrap)
  expect(watched.some((r: any) => r.run_id === runId), 'admin follows the run').toBe(true)

  const detail = await page.request.get(`/api/watch/runs/${runId}`, { headers: adminHeaders }).then(unwrap)
  expect(detail.permissions.can_manage_watchers, 'admin is a participant').toBe(true)
  const openNode = detail.nodes.find((n: any) => n.can_comment)
  expect(openNode, 'run has a node detail with an open comment thread').toBeTruthy()

  // Participant surface: follower management is available.
  await page.goto(`/watched-workflows?run=${runId}`)
  await expect(page.getByTestId('watched-add')).toBeVisible()

  // Follower surface: read-only feed, node comments, no follower management.
  await login(page, PADMIN)
  await expect(page.getByRole('link', { name: '关注的工作流', exact: true })).toBeVisible()
  await page.goto(`/watched-workflows?run=${runId}`)
  await expect(page.getByTestId(`watched-run-${runId}`)).toBeVisible()
  await expect(page.getByTestId('watched-followers')).toContainText(target.name)
  await expect(page.getByTestId('watched-add')).toHaveCount(0)
  await expect(page.getByTestId('watched-comments')).toHaveCount(0)

  const followerHeaders = await authHeaders(page)
  const denied = await page.request.post(`/api/watch/runs/${runId}/watchers`, {
    headers: followerHeaders, data: { user_id: 1 },
  })
  expect(denied.status(), 'follower cannot add another follower').toBe(403)
  const rerun = await page.request.post(`/api/runs/${runId}/nodes/${openNode.node_id}/rerun`, {
    headers: followerHeaders,
  })
  expect(rerun.status(), 'follower cannot rerun a node').toBe(403)

  await page.getByTestId(`watched-node-${openNode.node_id}`).click()
  await expect(page.getByTestId('watched-comments')).toBeVisible()
  await page.locator('input[aria-label="评论"]').fill('Follower note')
  await page.getByTestId('watched-post').click()
  await expect(page.getByTestId('watched-comments')).toContainText('Follower note')
  expect(pageErrors, 'no uncaught page errors').toEqual([])
})
