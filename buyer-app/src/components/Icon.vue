<template>
  <image class="icon" :src="src" :style="{ width: size + 'px', height: size + 'px' }" />
</template>

<script setup lang="ts">
import { computed } from 'vue'

// 图标用 SVG data URI 画在 image 里：H5 和 App 都能显示，不依赖字体文件。
const PATHS: Record<string, string> = {
  search: '<circle cx="11" cy="11" r="7"/><path d="m20 20-3.5-3.5"/>',
  bell: '<path d="M6 8a6 6 0 1 1 12 0c0 7 3 8 3 8H3s3-1 3-8"/><path d="M10 20a2 2 0 0 0 4 0"/>',
  shield: '<path d="M12 3 4 6v6c0 5 3.5 8 8 9 4.5-1 8-4 8-9V6Z"/>',
  lock: '<rect x="5" y="10" width="14" height="10" rx="2"/><path d="M8 10V7a4 4 0 0 1 8 0v3"/>',
  clock: '<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/>',
  back: '<path d="m15 5-7 7 7 7"/>',
  arrow: '<path d="M5 12h14M13 6l6 6-6 6"/>',
  chevron: '<path d="m9 5 7 7-7 7"/>',
  home: '<path d="M3 10.5 12 3l9 7.5V21h-6v-6H9v6H3Z"/>',
  orders: '<rect x="4" y="3" width="16" height="18" rx="3"/><path d="M8 8h8M8 12h8M8 16h5"/>',
  message: '<path d="M4 5h16v11H9l-5 4Z"/>',
  heart: '<path d="M12 20s-7-4.5-7-10a4 4 0 0 1 7-2.6A4 4 0 0 1 19 10c0 5.5-7 10-7 10Z"/>',
  user: '<circle cx="12" cy="8" r="4"/><path d="M4 21c1-4 4-6 8-6s7 2 8 6"/>',
  logo: '<path d="M4 17 10 11 14 15 20 7"/><path d="M15 7h5v5"/>',
  check: '<path d="m5 12 5 5 9-10"/>',
  shop: '<path d="M4 9 5.5 4h13L20 9"/><path d="M4 9c0 1.7 1.3 3 3 3s3-1.3 3-3c0 1.7 1.3 3 2 3s2-1.3 2-3c0 1.7 1.3 3 3 3s3-1.3 3-3"/><path d="M5 12v8h14v-8"/>',
}

const props = withDefaults(defineProps<{ name: string; size?: number; color?: string; width?: number }>(), {
  size: 20,
  color: '#1C2024',
  width: 1.75,
})

const src = computed(() => {
  const svg =
    `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="${props.color}" ` +
    `stroke-width="${props.width}" stroke-linecap="round" stroke-linejoin="round">${PATHS[props.name] || ''}</svg>`
  return 'data:image/svg+xml;charset=utf-8,' + encodeURIComponent(svg)
})
</script>

<style>
.icon {
  flex: none;
  display: block;
}
</style>
