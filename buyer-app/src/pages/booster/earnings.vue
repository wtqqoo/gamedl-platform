<template>
  <AppShell title="我的收入" back nav="me">
    <view class="wrap col" style="gap: 16px">
      <view v-if="loading" class="empty">加载中</view>
      <template v-else-if="e">
        <view class="dark sum col">
          <text class="t14" style="color: #b0b4ba">待结算收入</text>
          <text class="big b num">¥{{ yuan(e.unsettled_cents) }}</text>
          <view class="row between t14" style="color: #b0b4ba; gap: 12px">
            <text>{{ e.unsettled_orders }} 单待结算</text>
            <text>已结算 ¥{{ yuan(e.settled_cents) }}</text>
          </view>
        </view>
        <text class="t12 muted">
          每单收入 = 店铺到手（订单实收扣掉平台抽佣）× 接单时的分成比例，你现在的分成是 {{ e.share_bps / 100 }}%。收入由店铺线下打给你，店铺打款后会在这里登记。
        </text>

        <view v-if="e.months?.length" class="surface col months" style="padding: 16px; gap: 12px">
          <view class="row between">
            <text class="t14 b">按月收入</text>
            <text class="t12 faint">按完成时间，含待结算</text>
          </view>
          <view v-for="m in e.months" :key="m.month" class="col" style="gap: 6px">
            <view class="row between t14">
              <text>{{ monthLabel(m.month) }}</text>
              <text :class="m.orders ? 'b num' : 'faint'">{{ m.orders ? m.orders + ' 单 · ¥' + yuan(m.earning_cents) : '没有完成的订单' }}</text>
            </view>
            <view class="bar"><view class="fill" :style="{ width: barWidth(m.earning_cents) }" /></view>
          </view>
        </view>
        <view class="surface col" style="padding: 16px; gap: 12px">
          <text class="t14 b">最近完成的订单</text>
          <view v-if="!e.orders.length" class="t14 muted">还没有完成的订单</view>
          <view v-for="(o, i) in e.orders" :key="o.id" class="row between" :class="{ 'hairline-top': i > 0 }" style="gap: 12px; padding-top: 12px">
            <view class="col grow" style="gap: 4px; min-width: 0">
              <text class="t14">{{ o.title }}</text>
              <text class="t12 faint">{{ dateTime(o.finished_at) }} 完成 · 实收 ¥{{ yuan(o.amount_cents) }} · 分成 {{ o.share_bps / 100 }}%</text>
            </view>
            <view class="col" style="gap: 4px; align-items: flex-end; flex: none">
              <text class="t14 b num">¥{{ yuan(o.earning_cents) }}</text>
              <text class="badge" :class="o.settlement_id ? 'normal' : 'accent'">{{ o.settlement_id ? '已结算' : '待结算' }}</text>
            </view>
          </view>
        </view>

        <view class="surface col" style="padding: 16px; gap: 12px">
          <text class="t14 b">结算记录</text>
          <view v-if="!e.settlements.length" class="t14 muted">店铺还没有登记过结算</view>
          <view v-for="(s, i) in e.settlements" :key="s.id" class="row between" :class="{ 'hairline-top': i > 0 }" style="gap: 12px; padding-top: 12px">
            <view class="col" style="gap: 4px">
              <text class="t14">{{ s.order_count }} 单</text>
              <text class="t12 faint">{{ dateTime(s.created_at) }}{{ s.note ? ' · ' + s.note : '' }}</text>
            </view>
            <text class="t14 b num">¥{{ yuan(s.amount_cents) }}</text>
          </view>
        </view>
      </template>
    </view>
  </AppShell>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { onShow } from '@dcloudio/uni-app'
import AppShell from '@/components/AppShell.vue'
import { api, type MyEarnings } from '@/api'
import { dateTime, yuan } from '@/utils/format'
import { toastError } from '@/utils/request'

const e = ref<MyEarnings | null>(null)
const loading = ref(true)

// 月份按北京时间：本月、上月，其余写“几月”，跨年的写上年份
function monthLabel(m: string) {
  const [y, mo] = m.split('-').map(Number)
  const now = new Date(Date.now() + 8 * 3600 * 1000)
  const cy = now.getUTCFullYear()
  const cm = now.getUTCMonth() + 1
  const diff = (cy - y) * 12 + (cm - mo)
  if (diff === 0) return '本月'
  if (diff === 1) return '上月'
  return y === cy ? `${mo} 月` : `${y} 年 ${mo} 月`
}
const maxMonth = computed(() => Math.max(0, ...(e.value?.months || []).map((m) => m.earning_cents)))
function barWidth(cents: number) {
  return maxMonth.value ? `${Math.max(cents > 0 ? 2 : 0, Math.round((cents / maxMonth.value) * 100))}%` : '0%'
}

onShow(async () => {
  try {
    e.value = await api.myEarnings()
  } catch (err) {
    toastError(err)
  } finally {
    loading.value = false
  }
})
</script>

<style scoped>
.sum {
  padding: 20px;
  gap: 8px;
}
.bar {
  height: 6px;
  border-radius: 3px;
  background: var(--s3);
  overflow: hidden;
}
.fill {
  height: 100%;
  border-radius: 3px;
  background: var(--a9);
}
.big {
  font-size: 34px;
  color: #ffffff;
}
</style>
