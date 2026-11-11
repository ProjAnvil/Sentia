// 实体 → 路由目标统一映射（P1-7 §A6）。吸收 FeatureDetail.jumpItem 与
// Chat.jump/jumpItem 两份重复实现。目标页消费 focus/keyword query 定位
// （keyword 预填搜索 + DataTable highlightId 行高亮），group 仅 APIs 消费。
import type { Router } from 'vue-router'

// extra 供目标页定位附加 query（如 spec 分片直达：extra.sr = 系统需求 id，
// FeatureDetail 消费 ?tab=spec&sr= 切到对应分组，物料关联规格 §9.4）。
export function jumpEntity(router: Router, type: string, id: number | string, name?: string, extra?: Record<string, string>) {
  const kw = name ?? String(id)
  switch (type) {
    case 'feature':
    case 'requirement':
    case 'exploration':
    case 'acceptance':
      router.push(`/features/${id}`)
      break
    case 'spec':
      router.push({ path: `/features/${id}`, query: { tab: 'spec', ...extra } })
      break
    case 'repo':
      router.push({ path: '/settings/repos', query: { focus: String(id), keyword: kw } })
      break
    case 'api':
      router.push({ path: '/apis', query: { keyword: kw } })
      break
    case 'database':
      router.push({ path: '/settings/databases', query: { focus: String(id), keyword: kw } })
      break
    case 'redis_key':
      router.push({ path: '/redis-keys', query: { focus: String(id), keyword: kw } })
      break
    case 'testcase':
      router.push({ path: '/test-cases', query: { focus: String(id), keyword: kw } })
      break
    case 'release':
      router.push({ path: '/releases', query: { focus: String(id), keyword: kw } })
      break
    // 物料关联规格 §4.10/§9.6：sprint → /sprints 展开高亮该行；project → 项目设置页定位
    case 'sprint':
      router.push({ path: '/sprints', query: { focus: String(id), keyword: kw } })
      break
    case 'project':
      router.push({ path: '/settings/projects', query: { focus: String(id), keyword: kw } })
      break
    default:
      break
  }
}
