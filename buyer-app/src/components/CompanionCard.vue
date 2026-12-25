<template>
  <view class="companion press" :class="{ on: selected }" @tap="emit('pick', c)">
    <image class="face" :src="c.avatar_url" mode="aspectFill" />
    <view class="col grow" style="gap: 4px; min-width: 0">
      <view class="row between" style="gap: 8px; align-items: baseline">
        <text class="t14 b">{{ c.nickname }}</text>
        <text class="t12 muted num">{{ stats }}</text>
      </view>
      <text class="t12 muted intro">{{ c.intro || '这位陪玩师还没写介绍' }}</text>
    </view>
    <text v-if="action" class="t12 b accent" style="flex: none">{{ action }}</text>
  </view>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import type { Companion } from '@/api'

// 陪玩师卡片：店铺页的陪玩师列表和下单页的选人都用
const props = defineProps<{ c: Companion; selected?: boolean; action?: string }>()
const emit = defineEmits<{ pick: [c: Companion] }>()
const stats = computed(() => {
  const parts = [`完成 ${props.c.completed} 单`]
  if (props.c.rating_count) parts.push(`★${props.c.rating_avg.toFixed(1)}`)
  return parts.join(' · ')
})
</script>

<style lang="scss" scoped>
.companion {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 12px;
  border-radius: 12px;
  background: #ffffff;
  box-shadow: inset 0 0 0 var(--hair) var(--s6);
}
.companion.on {
  box-shadow: inset 0 0 0 2px var(--s12);
}
.face {
  flex: none;
  width: 48px;
  height: 48px;
  border-radius: 24px;
  background: var(--s3);
}
.intro {
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
}
</style>
