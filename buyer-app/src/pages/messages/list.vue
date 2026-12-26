<template>
  <AppShell title="消息" tab="messages">
    <template #head-right>
      <text v-if="hasUnread" class="t14 muted press" @tap="readAll">全部已读</text>
    </template>
    <view class="wrap msg-wrap">
      <view class="page-title row between">
        <text class="tx b">消息</text>
        <view v-if="hasUnread" class="btn small press" @tap="readAll">全部已读</view>
      </view>
      <view v-if="auth.refresh" class="filters">
        <view v-for="f in FILTERS" :key="f.key" class="pill press" :class="{ on: f.key === filter }" @tap="pick(f.key)">
          {{ f.text }}<text v-if="f.key === 'unread' && unread" class="num" style="margin-left: 4px">{{ unread }}</text>
        </view>
      </view>

      <view v-if="!auth.refresh" class="empty col" style="align-items: center; gap: 16px">
        <text>登录后查看订单通知</text>
        <view class="btn dark-btn press" @tap="goLogin()">登录</view>
      </view>
      <view v-else-if="list.loading.value" class="empty">加载中</view>
      <view v-else-if="!items.length" class="empty">{{ filter === 'unread' ? '没有未读消息' : '还没有消息' }}</view>
      <view v-else class="surface col">
        <view v-for="(n, i) in items" :key="n.id" class="msg press" :class="{ 'hairline-top': i > 0 }" @tap="open(n)">
          <view class="msg-dot" :class="{ on: !n.read_at }" />
          <view class="col grow" style="gap: 4px">
            <view class="row between" style="gap: 12px">
              <text class="t14" :class="{ b: !n.read_at }">{{ n.title }}</text>
              <text class="t12 faint num" style="flex: none">{{ dateTime(n.created_at) }}</text>
            </view>
            <text class="t12 muted">{{ eventNote(n.body) }}</text>
          </view>
        </view>
      </view>
      <view v-if="list.hasMore.value" class="more t12 muted press" @tap="list.more()">{{ list.loadingMore.value ? '加载中' : '加载更多' }}</view>
    </view>
  </AppShell>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { onPullDownRefresh, onReachBottom, onShow } from '@dcloudio/uni-app'
import AppShell from '@/components/AppShell.vue'
import { api, type Notification } from '@/api'
import { auth } from '@/utils/auth'
import { dateTime, eventNote } from '@/utils/format'
import { go, goLogin } from '@/utils/nav'
import { usePaged } from '@/utils/paged'
import { toastError } from '@/utils/request'

const FILTERS = [
  { key: 'all', text: '全部' },
  { key: 'unread', text: '未读' },
] as const
const filter = ref<'all' | 'unread'>('all')
const list = usePaged((before?: number) => api.notifications(before, filter.value === 'unread'))
const items = list.items
// 未读总数以后端为准（列表只取了一页）
const unread = ref(0)
const hasUnread = computed(() => unread.value > 0 || items.value.some((n) => !n.read_at))

function refreshUnread() {
  api
    .unreadCount()
    .then((r) => (unread.value = r.count))
    .catch(() => {})
}

async function load() {
  if (!auth.refresh) {
    list.loading.value = false
    return
  }
  refreshUnread()
  await list.reload()
}
onShow(load)
onReachBottom(() => list.more())
onPullDownRefresh(async () => {
  await load()
  uni.stopPullDownRefresh()
})

function pick(key: 'all' | 'unread') {
  if (filter.value === key) return
  filter.value = key
  list.loading.value = true
  list.reload()
}

async function readAll() {
  try {
    await api.markRead()
    const now = new Date().toISOString()
    items.value = items.value.map((n) => ({ ...n, read_at: n.read_at || now }))
    unread.value = 0
  } catch (e) {
    toastError(e)
  }
}

function open(n: Notification) {
  if (!n.read_at) {
    n.read_at = new Date().toISOString()
    unread.value = Math.max(0, unread.value - 1)
    api.markRead([n.id]).catch(() => {})
  }
  if (n.ref_type === 'boost_order' && n.ref_id) go('/pages/orders/detail?id=' + n.ref_id)
  else if (n.ref_type === 'booster_settlement') go('/pages/booster/earnings')
  else if (n.ref_type === 'merchant_application') go('/pages/merchant/apply')
}
</script>

<style lang="scss" scoped>
.page-title {
  display: none;
}
.filters {
  display: flex;
  gap: 8px;
}
.more {
  text-align: center;
  padding: 16px 0;
}
.msg {
  padding: 16px;
  display: flex;
  gap: 12px;
}
.msg-dot {
  flex: none;
  margin-top: 6px;
  width: 8px;
  height: 8px;
  border-radius: 4px;
}
.msg-dot.on {
  background: var(--a9);
}
@media (min-width: 1024px) {
  .msg-wrap {
    max-width: 880px;
  }
  .page-title {
    display: flex;
  }
}
</style>
