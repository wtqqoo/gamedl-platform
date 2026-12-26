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

      <view v-if="auth.refresh" class="surface row between press consult-entry" @tap="go('/pages/consult/list')">
        <text class="t14 b">店铺咨询</text>
        <text class="t12 muted">问过的店铺都在这里 ›</text>
      </view>

      <view v-if="!auth.refresh" class="empty col" style="align-items: center; gap: 16px">
        <text>登录后查看订单通知</text>
        <view class="btn dark-btn press" @tap="goLogin()">登录</view>
      </view>
      <view v-else-if="loading" class="empty">加载中</view>
      <view v-else-if="!items.length" class="empty">还没有消息</view>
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
    </view>
  </AppShell>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { onShow } from '@dcloudio/uni-app'
import AppShell from '@/components/AppShell.vue'
import { api, type Notification } from '@/api'
import { auth } from '@/utils/auth'
import { dateTime, eventNote } from '@/utils/format'
import { go, goLogin } from '@/utils/nav'
import { toastError } from '@/utils/request'

const items = ref<Notification[]>([])
const loading = ref(true)
const hasUnread = computed(() => items.value.some((n) => !n.read_at))

async function load() {
  if (!auth.refresh) {
    loading.value = false
    return
  }
  try {
    items.value = (await api.notifications()).items || []
  } catch (e) {
    toastError(e)
  } finally {
    loading.value = false
  }
}
onShow(load)

async function readAll() {
  try {
    await api.markRead()
    const now = new Date().toISOString()
    items.value = items.value.map((n) => ({ ...n, read_at: n.read_at || now }))
  } catch (e) {
    toastError(e)
  }
}

function open(n: Notification) {
  if (!n.read_at) {
    n.read_at = new Date().toISOString()
    api.markRead([n.id]).catch(() => {})
  }
  if (n.ref_type === 'boost_order' && n.ref_id) go('/pages/orders/detail?id=' + n.ref_id)
  else if (n.ref_type === 'booster_settlement') go('/pages/booster/earnings')
  else if (n.ref_type === 'merchant_application') go('/pages/merchant/apply')
  else if (n.ref_type === 'consult_shop' && n.ref_id) go('/pages/consult/chat?shop_id=' + n.ref_id)
}
</script>

<style lang="scss" scoped>
.consult-entry {
  padding: 14px 16px;
  margin-bottom: 12px;
  align-items: center;
}
.page-title {
  display: none;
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
