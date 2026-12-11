<template>
  <AppShell title="我的订单" tab="orders">
    <view class="wrap">
      <text class="page-title tx b">我的订单</text>
      <view class="filters">
        <view v-for="f in FILTERS" :key="f.key" class="pill press" :class="{ on: f.key === filter }" @tap="filter = f.key">
          {{ f.text }}<text v-if="count(f.key) && f.key !== 'all'" class="num" style="margin-left: 4px">{{ count(f.key) }}</text>
        </view>
      </view>

      <view v-if="!auth.refresh" class="empty col" style="align-items: center; gap: 16px">
        <text>登录后查看你的订单</text>
        <view class="btn dark-btn press" @tap="goLogin()">登录</view>
      </view>
      <view v-else-if="loading" class="empty">加载中</view>
      <view v-else-if="!shown.length" class="empty">没有订单</view>
      <view v-else class="olist">
        <OrderCard v-for="o in shown" :key="o.id" :order="o" @open="open">
          <view v-if="o.status === 'pending_payment'" class="btn primary small" @tap.stop="pay(o)">去付款</view>
          <view v-if="o.status === 'delivered'" class="btn primary small" @tap.stop="confirm(o)">确认完成</view>
        </OrderCard>
      </view>
    </view>
  </AppShell>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { onPullDownRefresh, onShow } from '@dcloudio/uni-app'
import AppShell from '@/components/AppShell.vue'
import OrderCard from '@/components/OrderCard.vue'
import { api, type BoostOrder, type BoostStatus } from '@/api'
import { auth } from '@/utils/auth'
import { go, goLogin } from '@/utils/nav'
import { payOrder } from '@/utils/pay'
import { toastError } from '@/utils/request'
import { confirmOrder } from '@/utils/actions'

const FILTERS: { key: string; text: string; status?: BoostStatus[] }[] = [
  { key: 'all', text: '全部' },
  { key: 'pay', text: '待付款', status: ['pending_payment'] },
  { key: 'doing', text: '进行中', status: ['waiting', 'in_progress'] },
  { key: 'check', text: '待验收', status: ['delivered'] },
  { key: 'done', text: '已完成', status: ['completed'] },
  { key: 'after', text: '退款和申诉', status: ['disputed', 'refunding', 'refunded'] },
]

const orders = ref<BoostOrder[]>([])
const loading = ref(true)
const filter = ref('all')

const pick = (key: string) => {
  const f = FILTERS.find((x) => x.key === key)
  return f?.status ? orders.value.filter((o) => f.status!.includes(o.status)) : orders.value
}
const shown = computed(() => pick(filter.value))
const count = (key: string) => pick(key).length

async function load() {
  if (!auth.refresh) {
    loading.value = false
    return
  }
  try {
    orders.value = (await api.myOrders()).items || []
  } catch (e) {
    toastError(e)
  } finally {
    loading.value = false
  }
}

onShow(load)
onPullDownRefresh(async () => {
  await load()
  uni.stopPullDownRefresh()
})

function open(id: number) {
  go('/pages/orders/detail?id=' + id)
}

async function pay(o: BoostOrder) {
  try {
    const r = await payOrder(o.order_no, o.amount_cents, o.id)
    if (r === 'redirect') return
    if (r === 'paid') uni.showToast({ title: '付款成功', icon: 'success' })
  } catch (e) {
    toastError(e)
  }
  load()
}

async function confirm(o: BoostOrder) {
  if (await confirmOrder(o.id)) load()
}
</script>

<style lang="scss" scoped>
.page-title {
  display: none;
}
.filters {
  display: flex;
  gap: 8px;
  overflow-x: auto;
  margin: 0 calc(-1 * var(--gut));
  padding: 0 var(--gut);
  scrollbar-width: none;
}
.filters::-webkit-scrollbar {
  display: none;
}
.olist {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 12px;
}
@media (min-width: 768px) {
  .olist {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 16px;
  }
}
@media (min-width: 1024px) {
  .page-title {
    display: block;
  }
  .filters {
    margin: 0;
    padding: 0;
    flex-wrap: wrap;
  }
}
@media (min-width: 1440px) {
  .olist {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }
}
</style>
