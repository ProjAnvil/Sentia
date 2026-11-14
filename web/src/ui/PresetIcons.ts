// PresetIcons.ts: inline lucide-style stroke icons for the five role cards
// (UI spec §0.1) — no icon-library dependency. 24x24, stroke="currentColor".
import { defineComponent, h } from 'vue'

type IconProps = { class?: string }

function strokeIcon(paths: string[]) {
  return defineComponent({
    name: 'PresetIcon',
    setup: () => () =>
      h(
        'svg',
        {
          xmlns: 'http://www.w3.org/2000/svg',
          width: 24,
          height: 24,
          viewBox: '0 0 24 24',
          fill: 'none',
          stroke: 'currentColor',
          'stroke-width': 2,
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
        },
        paths.map((d, i) => h('path', { key: i, d })),
      ),
  })
}

// clipboard-list (requirements list)
const product = strokeIcon([
  'M8 6h13M8 12h13M8 18h13M3 6h.01M3 12h.01M3 18h.01',
])
// kanban (scheduling)
const projectAdmin = strokeIcon([
  'M4 4h5v16H4zM10.5 4h5v10h-5zM17 4h3v6h-3z',
])
// code
const development = strokeIcon([
  'm16 18 6-6-6-6M8 6l-6 6 6 6',
])
// flask-conical (QA)
const testing = strokeIcon([
  'M10 2v6L4.5 18a2 2 0 0 0 1.8 3h11.4a2 2 0 0 0 1.8-3L14 8V2M8.5 2h7M7 15h10',
])
// server rack (ops)
const operations = strokeIcon([
  'M4 4h16v6H4zM4 14h16v6H4zM7 7h.01M7 17h.01',
])

export default {
  product,
  project_admin: projectAdmin,
  development,
  testing,
  operations,
} satisfies Record<string, ReturnType<typeof strokeIcon>>

export type PresetIconProps = IconProps
