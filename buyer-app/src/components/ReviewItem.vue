<template>
  <view class="col" style="gap: 6px">
    <view class="row between" style="gap: 12px">
      <view class="row" style="gap: 8px; align-items: center">
        <text class="t14 b">{{ review.buyer_name }}</text>
        <Stars :value="review.rating" :size="12" />
      </view>
      <view class="row" style="gap: 8px; align-items: center">
        <text class="t12 faint">{{ dateText(review.created_at) }}</text>
        <ReportLink v-if="reportable" type="review" :id="review.id" :title="`${review.rating} 星评价：${review.content || '没有文字'}`" />
      </view>
    </view>
    <text v-if="showTitle" class="t12 muted">{{ review.title }}</text>
    <text v-if="review.content" class="t14">{{ review.content }}</text>
    <text v-else class="t14 faint">买家没有写评价内容</text>
    <view v-if="review.reply" class="reply t12">
      <text class="b">店铺回复：</text>
      <text>{{ review.reply }}</text>
    </view>
  </view>
</template>

<script setup lang="ts">
import type { Review } from '@/api'
import Stars from './Stars.vue'
import ReportLink from './ReportLink.vue'

// reportable：店铺页上的评价可以举报
withDefaults(defineProps<{ review: Review; showTitle?: boolean; reportable?: boolean }>(), { showTitle: true, reportable: false })

function dateText(iso: string) {
  const d = new Date(iso)
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
}
</script>

<style scoped>
.reply {
  padding: 8px 10px;
  border-radius: 8px;
  background: var(--s2);
  color: var(--s11);
}
</style>
