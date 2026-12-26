<template>
  <view class="surface item press" @tap="emit('open', item)">
    <view class="col" style="gap: 4px">
      <text class="t14 b">{{ item.title }}</text>
      <view v-if="shopName" class="row" style="gap: 6px; align-items: center">
        <text class="t12 accent">{{ shopName }}</text>
        <text v-if="rating && rating.count" class="t12 muted num">★ {{ rating.avg.toFixed(1) }} · {{ rating.count }} 条评价</text>
      </view>
      <text v-if="item.description" class="t12 muted">{{ item.description }}</text>
    </view>
    <view v-if="item.images?.length" class="row thumbs">
      <image v-for="u in item.images.slice(0, 3)" :key="u" :src="u" mode="aspectFill" class="thumb" />
      <text v-if="item.images.length > 3" class="t12 muted">共 {{ item.images.length }} 张</text>
    </view>
    <view v-if="item.kind === 'companion'" class="row" style="gap: 8px; flex-wrap: wrap">
      <text class="badge">陪玩</text>
      <text class="badge">一次 {{ item.min_hours }}–{{ item.max_hours }} 小时</text>
      <text class="badge">不需要游戏账号</text>
    </view>
    <view v-else-if="item.kind === 'rental'" class="row" style="gap: 8px; flex-wrap: wrap">
      <text class="badge">租号</text>
      <text class="badge">押金 ¥{{ yuan(item.deposit_cents) }}</text>
      <text class="badge">一次 {{ item.min_hours }}–{{ item.max_hours }} 小时</text>
      <text v-if="item.rented" class="badge accent">出租中</text>
    </view>
    <view v-else-if="item.kind === 'sale'" class="row" style="gap: 8px; flex-wrap: wrap">
      <text class="badge">买号</text>
      <text class="badge">付款秒发账号</text>
      <text class="badge">平台托管 72 小时</text>
    </view>
    <view v-else class="row" style="gap: 8px; flex-wrap: wrap">
      <text class="badge">代练</text>
      <text class="badge">每段约 {{ item.hours_per_step }} 小时</text>
      <text v-if="item.require_account" class="badge">需要提供游戏账号</text>
    </view>
    <view class="row between hairline-top" style="padding-top: 12px">
      <text v-if="item.kind === 'sale'" class="t14 b num accent">¥{{ yuan(item.price_cents) }}<text class="t12 muted" style="font-weight: 400; margin-left: 4px">一口价</text></text>
      <text v-else-if="item.kind !== 'boost'" class="t14 b num accent">¥{{ yuan(item.hour_price_cents) }}<text class="t12 muted" style="font-weight: 400; margin-left: 4px">每小时</text></text>
      <text v-else class="t14 b num accent">¥{{ yuan(minPrice(item)) }} 起<text class="t12 muted" style="font-weight: 400; margin-left: 4px">每段</text></text>
      <view class="btn dark-btn small">{{ btnText(item) }}</view>
    </view>
  </view>
</template>

<script setup lang="ts">
import type { BoostItem, ReviewSummary } from '@/api'
import { yuan } from '@/utils/format'

// 商品卡片：店铺页和首页跨店铺列表共用。shopName 有值时在标题下显示所属店铺。
defineProps<{ item: BoostItem; shopName?: string; rating?: ReviewSummary }>()
const emit = defineEmits<{ open: [item: BoostItem] }>()

function minPrice(it: BoostItem) {
  const v = Object.values(it.step_prices || {})
  return v.length ? Math.min(...v) : 0
}

function btnText(it: BoostItem) {
  if (it.kind === 'rental') return it.rented ? '出租中' : '选时长租号'
  if (it.kind === 'sale') return it.sold ? '交易中' : '立即购买'
  return it.kind === 'companion' ? '选时长下单' : '选段位下单'
}
</script>

<style lang="scss" scoped>
.item {
  padding: 16px;
  display: flex;
  flex-direction: column;
  gap: 12px;
}
</style>
