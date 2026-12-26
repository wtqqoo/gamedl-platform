<template>
  <view class="surface col" style="padding: 16px; gap: 16px">
    <text class="t14 b">进度</text>
    <view v-if="!list.length" class="t14 muted">暂无记录</view>
    <view v-for="(e, i) in list" :key="e.id" class="ev">
      <view class="ev-rail">
        <view class="ev-dot" :class="{ first: i === 0 }" />
        <view v-if="i < list.length - 1" class="ev-line" />
      </view>
      <view class="col grow" style="gap: 4px; padding-bottom: 16px">
        <view class="row between" style="gap: 12px">
          <text class="t14" :class="{ b: i === 0 }">{{ eventText(e.type, kind) }}</text>
          <text class="t12 faint num">{{ dateTime(e.created_at) }}</text>
        </view>
        <text v-if="actorText(e.actor_role, viewer, kind)" class="t12 muted">{{ actorText(e.actor_role, viewer, kind) }}</text>
        <text v-if="e.note" class="t14 muted">{{ eventNote(e.note) }}</text>
        <view v-if="e.images && e.images.length" class="shots">
          <image v-for="src in e.images" :key="src" :src="src" mode="aspectFill" class="shot" @tap="preview(e.images!, src)" />
        </view>
      </view>
    </view>
  </view>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import type { BoostEvent } from '@/api'
import { actorText, dateTime, eventNote, eventText } from '@/utils/format'

// viewer：谁在看，决定“你”指谁；kind：陪玩订单把“打手”说成“陪玩师”
const props = withDefaults(defineProps<{ events: BoostEvent[]; viewer?: 'buyer' | 'booster'; kind?: string }>(), { viewer: 'buyer', kind: '' })
const list = computed(() => [...(props.events || [])].reverse())

function preview(urls: string[], current: string) {
  uni.previewImage({ urls, current })
}
</script>

<style>
.ev {
  display: flex;
  gap: 12px;
}
.ev-rail {
  width: 12px;
  flex: none;
  display: flex;
  flex-direction: column;
  align-items: center;
}
.ev-dot {
  margin-top: 6px;
  width: 8px;
  height: 8px;
  border-radius: 4px;
  background: var(--s6);
}
.ev-dot.first {
  background: var(--a9);
}
.ev-line {
  flex: 1;
  width: 0;
  margin-top: 4px;
  border-left: var(--hair) solid var(--s6);
}
.shots {
  display: grid;
  grid-template-columns: repeat(3, 80px);
  gap: 8px;
  margin-top: 4px;
}
.shot {
  width: 80px;
  height: 80px;
  border-radius: 8px;
  background: var(--s3);
}
</style>
