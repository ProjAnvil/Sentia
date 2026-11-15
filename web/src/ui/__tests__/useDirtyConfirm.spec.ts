// @vitest-environment jsdom
// UIUX-G (2026-11-15 review wave): only KnowledgeBase had a dirty guard —
// FeatureDetail's spec/plan editing dropped drafts silently on cancel/tab
// switch. useDirtyConfirm packages KB's discard-confirm pattern as a
// composable; clean state resolves immediately without a dialog.
import { describe, it, expect, vi, beforeEach } from 'vitest'

vi.mock('../feedback', () => ({
  confirmDialog: vi.fn(),
}))

import { confirmDialog } from '../feedback'
import { useDirtyConfirm } from '../useDirtyConfirm'

const mocked = confirmDialog as unknown as ReturnType<typeof vi.fn>

describe('useDirtyConfirm (UIUX-G)', () => {
  beforeEach(() => {
    mocked.mockReset()
  })

  it('clean state resolves true without a dialog', async () => {
    const { confirmDiscard } = useDirtyConfirm({ isDirty: () => false })
    await expect(confirmDiscard()).resolves.toBe(true)
    expect(mocked).not.toHaveBeenCalled()
  })

  it('dirty state asks via confirmDialog (danger) and follows the user choice', async () => {
    mocked.mockResolvedValueOnce(false).mockResolvedValueOnce(true)
    const { confirmDiscard } = useDirtyConfirm({ isDirty: () => true })
    await expect(confirmDiscard()).resolves.toBe(false)
    await expect(confirmDiscard()).resolves.toBe(true)
    expect(mocked).toHaveBeenCalledTimes(2)
    // Destructive semantics: the discard confirm is always danger-toned.
    expect(mocked).toHaveBeenNthCalledWith(1, expect.any(String), expect.any(String), { tone: 'danger' })
  })
})
