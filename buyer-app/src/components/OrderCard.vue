<template>
  <view class="surface ocard press" @tap="emit('open', order.id)">
    <view class="row between" style="gap: 12px">
      <text class="t12 muted ellipsis">{{ order.shop_name }}</text>
      <text class="badge" :class="statusTone(order.status)">{{ statusText(order) }}</text>
    </view>
    <view class="row" style="gap: 12px">
      <view class="col grow" style="gap: 4px">
        <text class="t14 b ellipsis">{{ order.game_name }}{{ kindName(order.kind) }}</text>
        <view v-if="order.kind !== 'boost'" class="row t12 muted" style="gap: 6px">
          <text v-if="order.server">{{ order.server }}</text>
          <text v-if="order.kind === 'sale'" class="ellipsis">{{ saleTitle }}</text>
          <text v-else>{{ order.steps }} 小时</text>
        </view>
        <view v-else class="row t12 muted" style="gap: 6px">
          <text v-if="order.server">{{ order.server }}</text>
          <text>{{ order.from_rank }}</text>
          <Icon name="arrow" :size="14" color="#8B8D98" />
          <text>{{ order.to_rank }}</text>
          <text>{{ order.steps }} 段</text>
        </view>
      </view>
      <text class="tl b num">¥{{ yuan(order.amount_cents) }}</text>
    </view>
    <view v-if="hint || $slots.default" class="row between hairline-top" style="padding-top: 12px; gap: 12px">
      <text class="t12" :class="order.overdue ? 'accent' : 'muted'">{{ hint }}</text>
      <view class="row" style="gap: 8px"><slot /></view>
    </view>
  </view>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import Icon from './Icon.vue'
import type { BoostOrder } from '@/api'
import { kindName, remain, statusText, statusTone, yuan } from '@/utils/format'

const props = defineProps<{ order: BoostOrder }>()
const emit = defineEmits<{ open: [id: number] }>()

// 买号订单的标题是“王者荣耀 买号：账号标题”，卡片上只显示账号标题；买号没有时长
const saleTitle = computed(() => props.order.title.replace(/^.*?买号：/, ''))

const hint = computed(() => {
  const o = props.order
  switch (o.status) {
    case 'pending_payment':
      return '还没付款'
    case 'waiting':
      return o.kind === 'companion' ? '等陪玩师接单' : '等打手接单'
    case 'in_progress':
      if (o.kind === 'rental') return o.deadline_at ? `${remain(o.deadline_at)}后到期` : ''
      if (o.kind === 'companion' && !o.overdue) return o.started_at ? '陪玩中' : '陪玩师会按备注联系你约时间'
      return o.overdue ? '已超过承诺时间' : o.deadline_at ? `约 ${remain(o.deadline_at)} 内完成` : ''
    case 'delivered':
      if (o.kind === 'rental') return '商家验号中，之后退押金'
      if (o.kind === 'sale') return o.auto_accept_at ? `验号换绑后确认收货，${remain(o.auto_accept_at)}后自动确认` : '请验号后确认收货'
      return o.auto_accept_at ? `${remain(o.auto_accept_at)}后自动确认` : '请验收'
    case 'disputed':
      return '等平台处理'
    case 'refunded':
      return `已退 ¥${yuan(o.refunded_cents)}`
    case 'completed':
      return o.refunded_cents > 0 ? `部分退款 ¥${yuan(o.refunded_cents)}` : ''
    default:
      return ''
  }
})
</script>

<style>
.ocard {
  padding: 16px;
  display: flex;
  flex-direction: column;
  gap: 12px;
}
</style>
