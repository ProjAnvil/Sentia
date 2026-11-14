// Phase-2 rembed settings copy lock (knowledge-archive spec §8): parity.spec.ts
// guards key sets only; this spec pins the phase-2 values verbatim — the nested
// setting['llm.embed_*'] labels, the settings.general.embedding* card copy and
// the G9 rejection toast err.EMBED_PROVIDER_INVALID in both locales.
import { describe, expect, it } from 'vitest'
import zh from '../zh-CN'
import en from '../en-US'

describe('embedding settings i18n keys (spec §8 phase 2)', () => {
  it('zh-CN carries the exact mandated copy', () => {
    expect(zh.setting.llm.embed_provider).toBe('Embedding 提供方')
    expect(zh.setting.llm.embed_model).toBe('Embedding 模型')
    expect(zh.settings.general).toMatchObject({
      embeddingLegend: 'Embedding',
      embeddingHint: '语义检索的向量模型配置',
      embeddingRestartHint: '更改需重启服务后生效',
      embeddingRembedNetHint: 'rembed 首次启动需联网下载模型（约 470MB），下载完成后缓存离线可用',
      embeddingSavedToast: '已保存，重启服务后生效',
      embeddingSave: '保存',
      providerLocal: '本地（local）',
      providerRembed: 'rembed',
      modelPlaceholder: 'intfloat/multilingual-e5-small',
    })
    expect(zh.err.EMBED_PROVIDER_INVALID).toBe('提供方无效，请从下拉列表中选择')
  })

  it('en-US mirrors the same keys with the mandated English copy', () => {
    expect(en.setting.llm.embed_provider).toBe('Embedding provider')
    expect(en.setting.llm.embed_model).toBe('Embedding model')
    expect(en.settings.general).toMatchObject({
      embeddingLegend: 'Embedding',
      embeddingHint: 'Vector model settings for semantic search',
      embeddingRestartHint: 'Changes take effect after a service restart',
      embeddingRembedNetHint: 'First start of rembed downloads model files (~470MB); cached offline afterwards',
      embeddingSavedToast: 'Saved. Restart the service to take effect',
      embeddingSave: 'Save',
      providerLocal: 'Local',
      providerRembed: 'rembed',
      modelPlaceholder: 'intfloat/multilingual-e5-small',
    })
    expect(en.err.EMBED_PROVIDER_INVALID).toBe('Invalid provider. Please choose from the list')
  })
})
