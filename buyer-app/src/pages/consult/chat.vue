<template>
  <AppShell :title="shop ? '咨询 ' + shop.shop_name : '咨询商家'" back nav="messages">
    <view class="wrap consult-wrap">
      <view v-if="!auth.refresh" class="empty col" style="align-items: center; gap: 16px">
        <text>登录后可以咨询商家</text>
        <view class="btn dark-btn press" @tap="goLogin()">登录</view>
      </view>
      <view v-else-if="loading" class="empty">加载中</view>
      <view v-else-if="!shop" class="empty">店铺不存在</view>
      <view v-else class="surface col" style="padding: 16px; gap: 12px">
        <view class="row between" style="gap: 12px; align-items: center">
          <view class="row press" style="gap: 10px; align-items: center; min-width: 0" @tap="openShop">
            <ShopAvatar :shop="{ name: shop.shop_name, logo_url: shop.shop_logo_url }" :size="36" />
            <text class="t14 b">{{ shop.shop_name }}</text>
          </view>
          <text class="t12 accent press" style="flex: none" @tap="openShop">去店铺 ›</text>
        </view>
        <view v-if="!items.length" class="t14 muted">下单前有问题可以在这里问商家，例如能不能打某个英雄、什么时候能开始。</view>
        <view v-for="m in items" :key="m.id" class="bubble-row" :class="{ mine: m.sender_role === 'buyer' }">
          <text class="t12 faint">{{ m.sender_role === 'buyer' ? '我' : '店铺' }} · {{ dateTime(m.created_at) }}</text>
          <view class="bubble col">
            <text class="t14" style="white-space: pre-wrap; word-break: break-all">{{ m.content }}</text>
          </view>
        </view>
        <view class="row" style="gap: 8px">
          <view class="field grow" style="height: 36px">
            <input v-model="text" class="input" maxlength="500" placeholder="输入要咨询的问题" placeholder-class="placeholder" confirm-type="send" @confirm="send" />
          </view>
          <view class="btn small dark-btn press" :class="{ disabled: busy }" @tap="send">{{ busy ? '发送中' : '发送' }}</view>
        </view>
        <text class="t12 faint">请在平台内沟通和下单，手机号、微信号、QQ 号会自动隐藏。私下交易出了问题平台无法保障。</text>
      </view>
    </view>
  </AppShell>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { onHide, onLoad, onShow, onUnload } from '@dcloudio/uni-app'
import AppShell from '@/components/AppShell.vue'
import ShopAvatar from '@/components/ShopAvatar.vue'
import { api, type Consult, type OrderMessage } from '@/api'
import { auth } from '@/utils/auth'
import { CONTACT_HIDDEN, dateTime } from '@/utils/format'
import { goLogin } from '@/utils/nav'
import { toastError } from '@/utils/request'

// 售前咨询对话页：?shop_id= 店铺 ID。打开时每 5 秒拉一次新消息
const shopId = ref(0)
const shop = ref<Consult | null>(null)
const items = ref<OrderMessage[]>([])
const loading = ref(true)
const text = ref('')
const busy = ref(false)

async function refresh(first = false) {
  if (!auth.refresh || !shopId.value) return
  try {
    const last = items.value.length ? items.value[items.value.length - 1].id : 0
    const pg = await api.consult(shopId.value, last)
    shop.value = pg.consult
    if (pg.items.length) items.value = [...items.value, ...pg.items.filter((m) => m.id > last)]
  } catch (e) {
    if (first) toastError(e) // 轮询失败不打扰
  } finally {
    loading.value = false
  }
}

async function send() {
  const content = text.value.trim()
  if (busy.value || !content) return
  busy.value = true
  try {
    const m = await api.sendConsult(shopId.value, content)
    if (m.content.includes(CONTACT_HIDDEN)) uni.showToast({ title: '联系方式已隐藏，请在平台内沟通', icon: 'none', duration: 2500 })
    text.value = ''
    await refresh()
  } catch (e) {
    toastError(e)
  } finally {
    busy.value = false
  }
}

function openShop() {
  if (shop.value) uni.navigateTo({ url: '/pages/shop/shop?slug=' + encodeURIComponent(shop.value.shop_slug) })
}

let timer: ReturnType<typeof setInterval> | undefined
function stop() {
  clearInterval(timer)
  timer = undefined
}
onLoad((q) => {
  shopId.value = Number(q?.shop_id || 0)
})
onShow(() => {
  refresh(true)
  stop()
  timer = setInterval(() => {
    if (typeof document === 'undefined' || document.visibilityState !== 'hidden') refresh()
  }, 5000)
})
onHide(stop)
onUnload(stop)
</script>

<style>
.consult-wrap {
  max-width: 720px;
}
/* 和订单消息（components/OrderChat.vue）同样的气泡 */
.bubble-row {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 4px;
}
.bubble-row.mine {
  align-items: flex-end;
}
.bubble {
  max-width: 80%;
  gap: 8px;
  padding: 10px 12px;
  border-radius: 12px;
  background: var(--s3);
  color: var(--s12);
}
.bubble-row.mine .bubble {
  background: #ffefe3;
}
</style>
