// icons.ts — registry completeness + fallback (task 6).
import { describe, it, expect } from 'vitest'
import { icons, getIconBody } from '../icons'

// Sidebar-IA spec §2/D5: the hand-picked lucide subset the rail/flyout relies on,
// plus folder-plus/upload for the APIs-page toolbar entries (apis-entry redesign)
// and the dev-module shard pages' file-text/list-checks/hammer (2026-11-19: the
// menu registry had configured these names before they existed — Icon.vue's circle
// placeholder showed instead).
const EXPECTED_NAMES = [
  'book-open', 'bot', 'boxes', 'bug', 'chevron-right',
    'chevrons-up-down', 'circle-user-round',
  'clipboard-list', 'database', 'database-zap', 'drafting-compass', 'file-text', 'flask-conical',
  'folder-kanban', 'folder-plus', 'git-branch', 'hammer', 'hexagon', 'kanban', 'languages', 'layers',
  'list-checks', 'list-tree', 'log-out', 'message-square', 'milestone', 'panel-left-close',
  'panel-left-open', 'plus', 'refresh-cw', 'rocket', 'server', 'settings', 'upload', 'workflow',
  'braces',
  // Org chart standalone page (2026-11-21): menu entry, node types, drag grip, overflow menu
  'share-2', 'users', 'folder', 'grip-vertical', 'ellipsis',
  // Chat surface controls (2026-12 rewrite): icon-only buttons / tool status glyphs
  'shield', 'x', 'paperclip', 'arrow-down', 'check', 'circle-alert',
]

describe('icons registry', () => {
  it('contains exactly the expected icon names', () => {
    expect(Object.keys(icons).sort()).toEqual([...EXPECTED_NAMES].sort())
    expect(Object.keys(icons)).toHaveLength(EXPECTED_NAMES.length)
  })

  it('every entry is non-empty inner SVG markup', () => {
    for (const [name, body] of Object.entries(icons)) {
      expect(body.length, name).toBeGreaterThan(0)
      expect(body.startsWith('<'), name).toBe(true)
      expect(body, name).toMatch(/\/>|><\//)
    }
  })

  it('entries carry no stroke-width overrides (attrs live on the <svg> root)', () => {
    for (const [name, body] of Object.entries(icons)) {
      expect(body, name).not.toMatch(/stroke-width/)
    }
  })
})

describe('getIconBody', () => {
  it('returns the registry body for known names', () => {
    expect(getIconBody('hexagon')).toBe(icons.hexagon)
    expect(getIconBody('panel-left-close')).toBe(icons['panel-left-close'])
  })

  it('returns undefined for unknown names (caller renders fallback)', () => {
    expect(getIconBody('no-such-icon')).toBeUndefined()
    expect(getIconBody('')).toBeUndefined()
  })
})
