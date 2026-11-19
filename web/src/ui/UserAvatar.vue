<script setup lang="ts">
// UserAvatar: initials avatar with a deterministic color (Jira-like identity marker, no upload
// MVP). The color derives from a hash of the display name (same user → same color everywhere);
// the letter is the first character for CJK names and the first ASCII letter (uppercased)
// otherwise. daisyUI placeholder avatar shape with 8 semantic palette slots that adapt to the
// active theme. Props: name (display), size (xs=18 | sm=24 | md=32), ring (e.g. assigned-to-me
// highlight), title (tooltip override — defaults to the name).
import { computed } from 'vue'

const props = withDefaults(
  defineProps<{ name: string | undefined; size?: 'xs' | 'sm' | 'md'; ring?: boolean; title?: string; anonymous?: boolean }>(),
  { size: 'sm', ring: false, title: '' },
)

const SIZE_CLASS: Record<string, string> = {
  xs: 'w-[18px] h-[18px] text-[10px]',
  sm: 'w-6 h-6 text-xs',
  md: 'w-8 h-8 text-sm',
}
// 8 daisyUI semantic colors — warning pairs with its -content token for AA contrast.
const PALETTE = [
  'bg-primary text-primary-content', 'bg-secondary text-secondary-content',
  'bg-accent text-accent-content', 'bg-neutral text-neutral-content',
  'bg-info text-info-content', 'bg-success text-success-content',
  'bg-warning text-warning-content', 'bg-error text-error-content',
]

const initial = computed(() => {
  const n = (props.name || '').trim()
  if (!n) return '—'
  // Prefer the first ASCII letter (uppercased); CJK-only names take the first character.
  const ascii = n.match(/[a-z]/i)
  return ascii ? ascii[0].toUpperCase() : n[0]
})

const colorClass = computed(() => {
  const n = (props.name || '').trim()
  if (!n) return 'bg-base-300 text-base-content/40'
  let h = 0
  for (let i = 0; i < n.length; i++) h = (h * 31 + n.charCodeAt(i)) >>> 0
  return PALETTE[h % PALETTE.length]
})
</script>

<template>
  <div
    class="avatar avatar-placeholder shrink-0"
    :class="ring ? 'rounded-full ring ring-primary ring-offset-base-100 ring-offset-1' : ''"
    :title="anonymous ? undefined : title || name || ''"
    :aria-label="anonymous ? undefined : name || ''"
    :aria-hidden="anonymous ? 'true' : undefined"
    role="img"
  >
    <div class="rounded-full grid place-items-center select-none" :class="[SIZE_CLASS[size], colorClass]">
      <span class="leading-none">{{ initial }}</span>
    </div>
  </div>
</template>
