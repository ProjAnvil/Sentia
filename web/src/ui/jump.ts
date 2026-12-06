// Unified entity → route-target mapping (P1-7 §A6, human-key cutover). Absorbs FeatureDetail.jumpItem and
// Chat.jump/jumpItem, the two duplicate implementations. List targets consume ?focus/keyword queries to
// locate (keyword seeds search + DataTable highlightId row highlight); group is consumed only by APIs.
//
// Repo references are the exception: they land on the dedicated detail page
// /materials/repos/:key. A keyword-based locate used to prefill the Repos search box on
// every entry, so repo jumps carry no keyword at all.
//
// Human-key cutover: every URL this module produces carries entity KEYS — feature-like targets go to the
// nested /projects/:pkey/features/:fkey routes and list targets put the KEY into ?focus=. Numeric ids in,
// keys out: the id→key bridges live in entityKeys.ts (cached list fetches; async, so jumpEntity is async —
// callers fire-and-forget as before). When a key cannot be resolved (network failure / deleted row) the
// list targets degrade to focus-only navigation (the page still lands, no search prefill).
import type { Router } from 'vue-router'
import { featureUrl, keyOf, projectKeyOf } from './entityKeys'

// extra carries extra locating queries for the target page. Direct spec-shard jump:
// extra.sr = system-requirement KEY (SR0003) — FeatureDetail consumes ?tab=spec&sr= against its loaded
// sysreq rows' keys (materials-to-specs §9.4).
export async function jumpEntity(
  router: Router,
  type: string,
  id: number | string,
  name?: string,
  extra?: Record<string, string>,
) {
  const numericId = Number(id)
  // keyword prefills the target page's search: the display name first, then the resolved key, then the raw id
  const kwOf = (key?: string) => name ?? key ?? String(id)

  function pushFocus(path: string, key: string | undefined, kw: string) {
    router.push(key ? { path, query: { focus: key, keyword: kw } } : { path, query: { keyword: kw } })
  }

  switch (type) {
    case 'feature':
    case 'requirement':
    case 'exploration':
    case 'acceptance': {
      const url = await featureUrl(numericId)
      if (url) router.push(url)
      break
    }
    case 'spec': {
      const url = await featureUrl(numericId, { tab: 'spec', ...extra })
      if (url) router.push(url)
      break
    }
    case 'repo': {
      // Repo references land on the dedicated detail page, not on a filtered list.
      // A keyword-based locate used to prefill the list search box on every entry;
      // the detail route removes both the prefill and the cross-page locate problem.
      const key = await keyOf('repo', numericId)
      if (key) {
        router.push(`/materials/repos/${encodeURIComponent(key)}`)
        break
      }
      // Degraded: the key could not be resolved (network failure / deleted row).
      // Land on the list with focus only — never seed a search keyword.
      router.push({ path: '/materials/repos', query: { focus: String(id) } })
      break
    }
    case 'api':
      router.push({ path: '/apis', query: { keyword: name ?? String(id) } })
      break
    case 'database': {
      const key = await keyOf('database', numericId)
      pushFocus('/materials/databases', key, kwOf(key))
      break
    }
    case 'redis_key':
      // EXCEPTION (documented): redis key designs carry no human key (outside the internal/keys
      // registry, like Knot groups) — ?focus= stays the numeric row id for this one entity.
      router.push({ path: '/design/cache', query: { focus: String(id), keyword: name ?? String(id) } })
      break
    case 'testcase': {
      const key = await keyOf('testcase', numericId)
      pushFocus('/test-cases', key, kwOf(key))
      break
    }
    case 'release': {
      const key = await keyOf('release', numericId)
      pushFocus('/releases', key, kwOf(key))
      break
    }
    // materials-to-specs §4.10/§9.6: sprint → /sprints expands and highlights the row; project → locates the project settings page
    case 'sprint': {
      const key = await keyOf('sprint', numericId)
      pushFocus('/sprints', key, kwOf(key))
      break
    }
    case 'project': {
      const key = await projectKeyOf(numericId)
      pushFocus('/materials/projects', key, kwOf(key))
      break
    }
    default:
      break
  }
}
