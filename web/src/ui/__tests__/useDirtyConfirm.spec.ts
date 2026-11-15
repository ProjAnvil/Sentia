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

  // UIUX-G closeout: KnowledgeBase migrates onto the composable with its own
  // kb.editDocTitle / kb.editingDirtyConfirm copy; the overrides are getters so
  // the locale at confirm time wins (not the locale at composable setup time).
  it('title/message overrides replace the common.discard* defaults (lazily, at confirm time)', async () => {
    mocked.mockResolvedValue(true)
    let msg = 'first-copy'
    const { confirmDiscard } = useDirtyConfirm({
      isDirty: () => true,
      title: () => 'Custom title',
      message: () => msg,
    })
    await confirmDiscard()
    expect(mocked).toHaveBeenLastCalledWith('first-copy', 'Custom title', { tone: 'danger' })

    // The getters are re-evaluated per call — a locale switch between confirms shows new copy.
    msg = 'second-copy'
    await confirmDiscard()
    expect(mocked).toHaveBeenLastCalledWith('second-copy', 'Custom title', { tone: 'danger' })
  })

  it('overrides never fire the getters while clean (no dialog, no locale work)', async () => {
    const title = vi.fn(() => 't')
    const message = vi.fn(() => 'm')
    const { confirmDiscard } = useDirtyConfirm({ isDirty: () => false, title, message })
    await expect(confirmDiscard()).resolves.toBe(true)
    expect(mocked).not.toHaveBeenCalled()
    expect(title).not.toHaveBeenCalled()
    expect(message).not.toHaveBeenCalled()
  })
})
