<template>
  <AppShell title="我的订单" tab="orders">
    <view class="wrap">
      <text class="page-title tx b">我的订单</text>
      <view v-if="auth.refresh" class="osearch">
        <Icon name="search" :size="18" color="#8B8D98" />
        <input v-model="keyword" class="input" placeholder-class="placeholder" placeholder="搜订单号、店铺或游戏" confirm-type="search" @confirm="onConfirm" />
        <text v-if="keyword" class="clear t14 muted press" @tap="clearSearch">×</text>
      </view>
      <view class="filters">
        <view v-for="f in FILTERS" :key="f.key" class="pill press" :class="{ on: f.key === filter }" @tap="pick(f.key)">
          {{ f.text }}<text v-if="count(f.key) && f.key !== 'all'" class="num" style="margin-left: 4px">{{ count(f.key) }}</text>
        </view>
      </view>

      <view v-if="!auth.refresh" class="empty col" style="align-items: center; gap: 16px">
        <text>登录后查看你的订单</text>
        <view class="btn dark-btn press" @tap="goLogin()">登录</view>
      </view>
      <view v-else-if="list.loading.value" class="empty">加载中</view>
      <view v-else-if="!list.items.value.length" class="empty">{{ searched ? `没有找到“${searched}”相关的订单` : '没有订单' }}</view>
      <template v-else>
        <view class="olist">
          <OrderCard v-for="o in list.items.value" :key="o.id" :order="o" @open="open">
            <view v-if="o.status === 'pending_payment'" class="btn primary small" @tap.stop="pay(o)">去付款</view>
            <view v-if="o.status === 'delivered' && o.kind !== 'rental'" class="btn primary small" @tap.stop="confirm(o)">{{ o.kind === 'sale' ? '确认收货' : '确认完成' }}</view>
            <view v-if="canReview(o)" class="btn small" @tap.stop="go('/pages/orders/detail?id=' + o.id + '&review=1')">去评价</view>
          </OrderCard>
        </view>
        <view v-if="list.hasMore.value" class="more t12 muted press" @tap="list.more()">{{ list.loadingMore.value ? '加载中' : '加载更多' }}</view>
      </template>
    </view>
  </AppShell>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { onPullDownRefresh, onReachBottom, onShow } from '@dcloudio/uni-app'
import AppShell from '@/components/AppShell.vue'
import OrderCard from '@/components/OrderCard.vue'
import Icon from '@/components/Icon.vue'
import { api, type BoostOrder, type BoostStatus } from '@/api'
import { auth } from '@/utils/auth'
import { go, goLogin } from '@/utils/nav'
import { payOrder } from '@/utils/pay'
import { toastError } from '@/utils/request'
import { confirmOrder } from '@/utils/actions'
import { canReview } from '@/utils/format'
import { usePaged } from '@/utils/paged'

const FILTERS: { key: string; text: string; status?: BoostStatus[] }[] = [
  { key: 'all', text: '全部' },
  { key: 'pay', text: '待付款', status: ['pending_payment'] },
  { key: 'doing', text: '进行中', status: ['waiting', 'in_progress'] },
  { key: 'check', text: '待验收', status: ['delivered'] },
  { key: 'done', text: '已完成', status: ['completed'] },
  { key: 'after', text: '退款和申诉', status: ['disputed', 'refunding', 'refunded'] },
]

const filter = ref('all')
// 筛选在服务器上做，滑到底加载更多；标签上的数量来自 counts
// searched 是已经提交的搜索词，keyword 是输入框里的
const keyword = ref('')
const searched = ref('')
const list = usePaged((before?: number) => api.myOrders(FILTERS.find((x) => x.key === filter.value)?.status, before, searched.value))
const count = (key: string) => (FILTERS.find((x) => x.key === key)?.status || []).reduce((n, st) => n + (list.counts.value[st] || 0), 0)

function pick(key: string) {
  if (filter.value === key) return
  filter.value = key
  list.loading.value = true
  list.reload()
}

// 回车时用事件里的值：v-model 可能还没来得及更新
function onConfirm(e: Event) {
  keyword.value = String((e as unknown as { detail: { value: string } }).detail?.value ?? keyword.value)
  search()
}

function search() {
  const k = keyword.value.trim().slice(0, 64)
  if (k === searched.value) return
  searched.value = k
  list.loading.value = true
  list.reload()
}

function clearSearch() {
  keyword.value = ''
  search()
}

async function load() {
  if (!auth.refresh) {
    list.loading.value = false
    return
  }
  await list.reload()
}

onShow(load)
onReachBottom(() => list.more())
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
  if (await confirmOrder(o.id, o.kind)) load()
}
</script>

<style lang="scss" scoped>
.osearch {
  display: flex;
  align-items: center;
  gap: 8px;
  height: 40px;
  padding: 0 12px;
  margin-bottom: 12px;
  border-radius: 12px;
  background: #ffffff;
  box-shadow: inset 0 0 0 var(--hair) var(--s6);
  box-sizing: border-box;
}
.osearch .input {
  flex: 1;
  min-width: 0;
  font-size: var(--fs-m);
}
.osearch .clear {
  padding: 0 4px;
  font-size: 18px;
}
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
.more {
  text-align: center;
  padding: 16px 0;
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
