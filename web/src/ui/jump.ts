// Unified entity → route-target mapping (P1-7 §A6). Absorbs FeatureDetail.jumpItem and
// Chat.jump/jumpItem, the two duplicate implementations. Target pages consume focus/keyword queries to locate
// (keyword prefills search + DataTable highlightId row highlight); group is consumed only by APIs.
import type { Router } from 'vue-router'

// extra carries extra locating queries for the target page (e.g. direct spec-shard jump: extra.sr = system-requirement id,
// FeatureDetail consumes ?tab=spec&sr= to switch to that group, materials-to-specs §9.4).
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
      router.push({ path: '/materials/repos', query: { focus: String(id), keyword: kw } })
      break
    case 'api':
      router.push({ path: '/apis', query: { keyword: kw } })
      break
    case 'database':
      router.push({ path: '/materials/databases', query: { focus: String(id), keyword: kw } })
      break
    case 'redis_key':
      // Cache-design page moved to /design/cache (platform hardening §3 rename)
      router.push({ path: '/design/cache', query: { focus: String(id), keyword: kw } })
      break
    case 'testcase':
      router.push({ path: '/test-cases', query: { focus: String(id), keyword: kw } })
      break
    case 'release':
      router.push({ path: '/releases', query: { focus: String(id), keyword: kw } })
      break
    // materials-to-specs §4.10/§9.6: sprint → /sprints expands and highlights the row; project → locates the project settings page
    case 'sprint':
      router.push({ path: '/sprints', query: { focus: String(id), keyword: kw } })
      break
    case 'project':
      router.push({ path: '/materials/projects', query: { focus: String(id), keyword: kw } })
      break
    default:
      break
  }
}
