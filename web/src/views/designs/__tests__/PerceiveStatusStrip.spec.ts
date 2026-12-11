// @vitest-environment jsdom
// PerceiveStatusStrip.spec.ts — the batch-perception status strip (design-auto-perception
// Task 15, spec 5.2/5.3): running view (per-repo badges with spinner/check/x, determinate
// i/n progress that is aria-hidden because the text carries the numbers, new-draft count,
// hide-only dismiss, pollSlowdown copy) and the terminal summary matrix (alert-success /
// alert-warning partial / alert-error all-failed, clickable drafts badge + drafts-only
// aria-pressed chip bound to the page's draft filter, confirm-all with its dynamic count,
// retry-failed / retry-all, skipped-reason tooltips using the locked/denied copy,
// done-with-0-drafts hiding the filter/confirm row). a11y contract: the container is
// role=status aria-live=polite announcing once; failures carry role=alert.
import { describe, it, expect } from 'vitest'
import { mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import zh from '../../../i18n/zh-CN'

import PerceiveStatusStrip from '../PerceiveStatusStrip.vue'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })

function repo(p: Record<string, any>) {
  return { repo_id: 0, name: '', status: 'queued', drafts: 0, draft_ids: [], error: '', ...p }
}

const mountStrip = (props: Record<string, any> = {}) =>
  mount(PerceiveStatusStrip, {
    props: { phase: 'running', perRepo: [], summary: null, repos: [], ...props },
    global: { plugins: [i18n] },
  })

const RUNNING = {
  phase: 'running',
  perRepo: [
    repo({ repo_id: 1, name: 'repo-a', status: 'done', drafts: 2, draft_ids: [11, 12] }),
    repo({ repo_id: 2, name: 'repo-b', status: 'running' }),
    repo({ repo_id: 3, name: 'repo-c', status: 'failed', error: 'LLM not configured' }),
  ],
}

describe('PerceiveStatusStrip — running view', () => {
  it('role=status aria-live=polite with the statusAria label; headline carries i/n and the new-draft count', () => {
    const w = mountStrip(RUNNING)
    const root = w.find('[role="status"]')
    expect(root.exists()).toBe(true)
    expect(root.attributes('aria-live')).toBe('polite')
    expect(root.attributes('aria-label')).toBe('AI 探查状态')
    expect(root.text()).toContain('正在探查')
    expect(root.text()).toContain('2/3 仓 · 新草稿 2')
  })

  it('per-repo badges: check for done, spinner for running, ✕ with the backend error tooltip + role=alert for failed', () => {
    const w = mountStrip(RUNNING)
    expect(badgeNames(w)).toEqual(['repo-a', 'repo-b', 'repo-c'])
    const badges = w.findAll('.badge')
    const failed = badges[2]
    expect(failed.text()).toContain('repo-c')
    expect(failed.attributes('class')).toContain('badge-error')
    expect(failed.attributes('title')).toBe('LLM not configured')
    expect(failed.attributes('role')).toBe('alert')
    expect(badges[1].find('.loading-spinner').exists()).toBe(true)
  })

  it('progress bar is aria-hidden with the determinate i/n value (text carries the data)', () => {
    const w = mountStrip(RUNNING)
    const bar = w.find('progress')
    expect(bar.attributes('aria-hidden')).toBe('true')
    expect(bar.attributes('value')).toBe('2')
    expect(bar.attributes('max')).toBe('3')
  })

  it('✕ dismiss emits dismiss (hide only — polling is the composable\'s business)', async () => {
    const w = mountStrip(RUNNING)
    await w.findAll('button').find((b) => b.attributes('aria-label') === '关闭')!.trigger('click')
    expect(w.emitted('dismiss')).toHaveLength(1)
  })

  it('pollSlowdown swaps in the "taking a while, background continues" copy', () => {
    const w = mountStrip({ ...RUNNING, pollSlowdown: true })
    expect(w.text()).toContain('耗时较长，后台继续，完成后自动刷新')
  })
})

// badge text = glyph + name (✓ repo-a / ✕ repo-c); strip the glyph for name assertions
function badgeNames(wrapper: ReturnType<typeof mountStrip>) {
  return wrapper.findAll('.badge').map((b) => b.text().replace(/^[✓✕·]\s*/, '').trim())
}

describe('PerceiveStatusStrip — terminal done', () => {
  const DONE = {
    phase: 'done',
    summary: { accepted: 2, skipped: [], drafts: 3, failed: 0 },
    perRepo: [
      repo({ repo_id: 1, name: 'repo-a', status: 'done', drafts: 2, draft_ids: [11, 12] }),
      repo({ repo_id: 2, name: 'repo-b', status: 'done', drafts: 1, draft_ids: [13] }),
    ],
  }

  it('alert-success summary: doneSummary headline + clickable drafts badge toggling the draft-filter model', async () => {
    const w = mountStrip(DONE)
    expect(w.find('.alert-success').exists()).toBe(true)
    expect(w.text()).toContain('探查完成')
    const draftsBadge = w.findAll('button').find((b) => b.text() === '新草稿 3')!
    expect(draftsBadge).toBeTruthy()
    expect(draftsBadge.attributes('title')).toBe('查看草稿')
    await draftsBadge.trigger('click')
    expect(w.emitted('update:draftFilterOn')).toEqual([[true]])
  })

  it('draft-only chip reflects aria-pressed; confirm-all carries the dynamic count and emits confirmAll', async () => {
    const w = mountStrip({ ...DONE, draftFilterOn: true })
    const chip = w.findAll('button').find((b) => b.text().includes('仅看草稿'))!
    expect(chip.attributes('aria-pressed')).toBe('true')
    const confirmBtn = w.findAll('button').find((b) => b.text() === '全部确认 (3)')!
    // e2e contract: the count is dynamic — the accessible name must stay regex-matchable
    expect(confirmBtn.attributes('aria-label')).toBe('全部确认 (3)')
    await confirmBtn.trigger('click')
    expect(w.emitted('confirmAll')).toHaveLength(1)
  })

  it('confirming=true disables confirm-all (the page owns the double-click guard while the POST is in flight)', () => {
    const w = mountStrip({ ...DONE, confirming: true })
    const confirmBtn = w.findAll('button').find((b) => b.text() === '全部确认 (3)')!
    expect(confirmBtn.attributes('disabled')).toBeDefined()
  })

  it('done with 0 new drafts: summary only — the filter/confirm row is hidden (spec §5.3)', () => {
    const w = mountStrip({
      phase: 'done',
      summary: { accepted: 1, skipped: [], drafts: 0, failed: 0 },
      perRepo: [repo({ repo_id: 1, name: 'repo-a', status: 'done' })],
    })
    expect(w.text()).toContain('探查完成')
    expect(w.text()).not.toContain('仅看草稿')
    expect(w.text()).not.toContain('全部确认')
  })
})

describe('PerceiveStatusStrip — terminal partial_failed / all-failed', () => {
  const PARTIAL = {
    phase: 'partial_failed',
    summary: {
      accepted: 2,
      skipped: [
        { repo_id: 9, reason: 'running' },
        { repo_id: 10, reason: 'forbidden' },
      ],
      drafts: 1,
      failed: 1,
    },
    perRepo: [
      repo({ repo_id: 1, name: 'repo-a', status: 'done', drafts: 1, draft_ids: [21] }),
      repo({ repo_id: 2, name: 'repo-b', status: 'failed', error: 'boom' }),
    ],
    repos: [
      { id: 9, name: 'repo-x' },
      { id: 10, name: 'repo-y' },
    ],
  }

  it('alert-warning with the failedPartial count; failed repo badge tooltip = backend error; retry-failed emits retryFailed', async () => {
    const w = mountStrip(PARTIAL)
    expect(w.find('.alert-warning').exists()).toBe(true)
    expect(w.text()).toContain('1 个仓库探查失败')
    // the failure-detail badge (not the summary counter) carries the backend error verbatim
    const failed = w.findAll('.badge-error').find((el) => el.text() === '✕ repo-b')!
    expect(failed.attributes('title')).toBe('boom')
    const retry = w.findAll('button').find((b) => b.text() === '重试失败仓库')!
    await retry.trigger('click')
    expect(w.emitted('retryFailed')).toHaveLength(1)
  })

  it('skipped badge tooltip resolves repo names and reasons through the lockedTip / deniedHint copy', () => {
    const w = mountStrip(PARTIAL)
    const skipped = w.findAll('.badge').find((b) => b.text() === '跳过 2')!
    expect(skipped.attributes('title')).toBe('repo-x: 该仓库已有探查任务在进行; repo-y: 无权限')
  })

  it('every repo failed: alert-error + allFailed copy + the retry-all label on the same retry action', async () => {
    const w = mountStrip({
      phase: 'partial_failed',
      summary: { accepted: 1, skipped: [], drafts: 0, failed: 1 },
      perRepo: [repo({ repo_id: 1, name: 'repo-a', status: 'failed', error: 'x' })],
    })
    expect(w.find('.alert-error').exists()).toBe(true)
    expect(w.text()).toContain('全部仓库探查失败')
    expect(w.text()).not.toContain('仅看草稿')
    await w.findAll('button').find((b) => b.text() === '重试全部')!.trigger('click')
    expect(w.emitted('retryFailed')).toHaveLength(1)
  })
})

describe('PerceiveStatusStrip — dispatch failure (phase=failed)', () => {
  it('role=alert inline error carrying the backend message + the dismiss control', async () => {
    const w = mountStrip({ phase: 'failed', error: '无可探查的代码库：全部被跳过或无权限' })
    const root = w.find('[role="alert"]')
    expect(root.text()).toContain('无可探查的代码库：全部被跳过或无权限')
    await w.findAll('button').find((b) => b.attributes('aria-label') === '关闭')!.trigger('click')
    expect(w.emitted('dismiss')).toHaveLength(1)
  })
})
