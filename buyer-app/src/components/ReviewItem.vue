<template>
  <view class="col" style="gap: 6px">
    <view class="row between" style="gap: 12px">
      <view class="row" style="gap: 8px; align-items: center">
        <text class="t14 b">{{ review.buyer_name }}</text>
        <Stars :value="review.rating" :size="12" />
      </view>
      <text class="t12 faint">{{ dateText(review.created_at) }}</text>
    </view>
    <text v-if="showTitle" class="t12 muted">{{ review.title }}</text>
    <text v-if="review.content" class="t14">{{ review.content }}</text>
    <text v-else class="t14 faint">买家没有写评价内容</text>
    <view v-if="review.images?.length" class="rv-pics">
      <image v-for="(u, i) in review.images" :key="u" :src="u" mode="aspectFill" class="rv-pic press" @tap="preview(i)" />
    </view>
    <view v-if="review.reply" class="reply t12">
      <text class="b">店铺回复：</text>
      <text>{{ review.reply }}</text>
    </view>
  </view>
</template>

<script setup lang="ts">
import type { Review } from '@/api'
import Stars from './Stars.vue'

const props = withDefaults(defineProps<{ review: Review; showTitle?: boolean }>(), { showTitle: true })

function preview(i: number) {
  const urls = props.review.images || []
  uni.previewImage({ urls, current: urls[i] })
}

function dateText(iso: string) {
  const d = new Date(iso)
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
}
</script>

<style scoped>
.rv-pics {
  display: flex;
  gap: 6px;
}
.rv-pic {
  width: 72px;
  height: 72px;
  border-radius: 8px;
  background: var(--s3);
}
.reply {
  padding: 8px 10px;
  border-radius: 8px;
  background: var(--s2);
  color: var(--s11);
}
</style>
