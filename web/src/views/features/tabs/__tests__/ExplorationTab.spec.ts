// @vitest-environment jsdom
// ExplorationTab.spec.ts (batch3 task E step 4): the read-only B3 artifact view as
// an inject-based tab — renders ctx.artifacts.exploration, falls back to fd.none
// when empty, and reacts to ctx artifacts replacement (the ref is shared, not copied).
import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick, ref } from 'vue'
import { createI18n } from 'vue-i18n'
import zh from '../../../../i18n/zh-CN'
import { FeatureDetailKey, type FeatureDetailCtx } from '../../useFeatureDetail'
import ExplorationTab from '../ExplorationTab.vue'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })

function mountTab(artifacts: any) {
  const ctx = { artifacts: ref(artifacts) } as unknown as FeatureDetailCtx
  const w = mount(ExplorationTab, { global: { plugins: [i18n], provide: { [FeatureDetailKey as symbol]: ctx } } })
  return { w, artifacts: ctx.artifacts }
}

describe('ExplorationTab', () => {
  it('renders the exploration artifact body inside the pre block (verbatim classes)', () => {
    const { w } = mountTab({ exploration: '# 探索报告\n\n技术方案权衡……' })
    const pre = w.find('pre')
    expect(pre.exists()).toBe(true)
    expect(pre.classes()).toContain('whitespace-pre-wrap')
    expect(pre.classes()).toContain('bg-base-200')
    expect(pre.text()).toContain('# 探索报告')
    expect(pre.text()).toContain('技术方案权衡')
  })

  it('empty artifact falls back to fd.none (zh dictionary value, never the raw key)', () => {
    const { w } = mountTab({})
    expect(w.text()).toBe('（暂无）')
    expect(w.text()).not.toContain('fd.none')
  })

  it('reacts to ctx.artifacts replacement (shared ref, not a mount-time copy)', async () => {
    const { w, artifacts } = mountTab({ exploration: 'first body' })
    expect(w.text()).toContain('first body')
    artifacts.value = { exploration: 'second body' }
    await nextTick()
    expect(w.text()).toContain('second body')
    expect(w.text()).not.toContain('first body')
  })
})
