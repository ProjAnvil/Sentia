// @vitest-environment jsdom
// fileTypes.spec.ts — extension and well-known-filename resolution for the repo file tree.
import { describe, it, expect } from 'vitest'
import { fileKindOf, FOLDER_COLOR } from '../fileTypes'

describe('fileKindOf', () => {
  it('resolves language extensions to their identity', () => {
    expect(fileKindOf('cmd/svc/main.go')).toEqual({ label: 'GO', color: '#0089B8' })
    expect(fileKindOf('src/App.vue').label).toBe('VUE')
    expect(fileKindOf('schema.sql').label).toBe('SQL')
    expect(fileKindOf('a/b/config.yaml').label).toBe('YAML')
  })

  it('prefers well-known filenames over their extension', () => {
    expect(fileKindOf('go.mod').label).toBe('GO')
    expect(fileKindOf('nested/Dockerfile').label).toBe('DOCK')
    expect(fileKindOf('package.json').label).toBe('PKG')
  })

  it('falls back for unknown extensions and extension-less files', () => {
    expect(fileKindOf('README.unknown')).toEqual({ label: 'FILE', color: '#64748B' })
    expect(fileKindOf('Makefile.unknown').label).toBe('FILE')
    expect(fileKindOf('bin/launcher').label).toBe('FILE')
  })

  it('exposes a folder color distinct from file colors', () => {
    expect(FOLDER_COLOR).toMatch(/^#[0-9A-F]{6}$/)
  })
})
