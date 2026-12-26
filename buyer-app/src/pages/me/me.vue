<template>
  <AppShell title="我的" tab="me">
    <view class="wrap me-wrap">
      <view class="surface me-card">
        <view class="avatar" style="width: 56px; height: 56px">{{ auth.user ? name.slice(0, 1) : '' }}</view>
        <view v-if="auth.user" class="col grow" style="gap: 4px">
          <text class="tl b">{{ name }}</text>
          <text class="t12 muted">{{ auth.user.phone ? maskPhone(auth.user.phone) : '' }}</text>
        </view>
        <view v-else class="col grow" style="gap: 4px">
          <text class="tl b">还没登录</text>
          <text class="t12 muted">登录后下单和查看订单</text>
        </view>
        <view v-if="!auth.user" class="btn dark-btn press" @tap="goLogin()">登录</view>
      </view>

      <view v-if="isBooster" class="surface menu press" @tap="go('/pages/booster/index')">
        <Icon name="orders" />
        <view class="col grow">
          <text class="t14 b">打手工作台</text>
          <text class="t12 muted">接单、上报进度、提交验收</text>
        </view>
        <Icon name="chevron" :size="18" color="#8B8D98" />
      </view>

      <view v-if="auth.user && !isBooster" class="surface menu press" @tap="go('/pages/booster/join')">
        <Icon name="orders" />
        <view class="col grow">
          <text class="t14 b">加入店铺当打手</text>
          <text class="t12 muted">有商家给的邀请码，输入后就能接这家的单</text>
        </view>
        <Icon name="chevron" :size="18" color="#8B8D98" />
      </view>

      <view v-if="!isOwner" class="surface menu press" @tap="go('/pages/merchant/apply')">
        <Icon name="shop" />
        <view class="col grow">
          <text class="t14 b">商家入驻</text>
          <text class="t12 muted">开店接代练、陪玩、租号、卖号的单</text>
        </view>
        <Icon name="chevron" :size="18" color="#8B8D98" />
      </view>

      <view class="surface col">
        <view v-for="(m, i) in MENU" :key="m.text" class="menu press" :class="{ 'hairline-top': i > 0 }" @tap="switchTab(m.url)">
          <Icon :name="m.icon" />
          <text class="t14 grow">{{ m.text }}</text>
          <Icon name="chevron" :size="18" color="#8B8D98" />
        </view>
      </view>

      <view class="surface col">
        <view v-for="(m, i) in LEGAL" :key="m.text" class="menu press" :class="{ 'hairline-top': i > 0 }" @tap="go(m.url)">
          <text class="t14 grow">{{ m.text }}</text>
          <Icon name="chevron" :size="18" color="#8B8D98" />
        </view>
      </view>

      <view v-if="auth.user" class="surface col">
        <view class="menu press" @tap="go('/pages/account/delete')">
          <text class="t14 grow">注销账号</text>
          <Icon name="chevron" :size="18" color="#8B8D98" />
        </view>
      </view>

      <view v-if="auth.user" class="btn press" style="height: 48px" @tap="logout">退出登录</view>
      <text class="t12 faint" style="text-align: center">{{ APP_NAME }} 0.1.0</text>
    </view>
  </AppShell>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { onShow } from '@dcloudio/uni-app'
import AppShell from '@/components/AppShell.vue'
import Icon from '@/components/Icon.vue'
import { APP_NAME } from '@/config'
import { api } from '@/api'
import { auth, clearAuth, displayName, maskPhone } from '@/utils/auth'
import { go, goLogin, switchTab } from '@/utils/nav'

const MENU = [
  { icon: 'orders', text: '我的订单', url: '/pages/orders/list' },
  { icon: 'message', text: '消息通知', url: '/pages/messages/list' },
]
const LEGAL = [
  { text: '用户协议', url: '/pages/legal/legal?doc=terms' },
  { text: '隐私政策', url: '/pages/legal/legal?doc=privacy' },
]

const name = computed(() => displayName(auth.user))
const isBooster = ref(false)
const isOwner = ref(false) // 已经是店主就不显示“商家入驻”

onShow(() => {
  if (!auth.refresh) {
    isBooster.value = false
    isOwner.value = false
    return
  }
  api
    .myTenants()
    .then((r) => {
      isBooster.value = !!r.booster
      isOwner.value = r.memberships.some((m) => m.role === 'owner')
    })
    .catch(() => {})
})

function logout() {
  uni.showModal({
    title: '退出登录',
    content: '确定退出当前账号？',
    confirmColor: '#CC4E00',
    success: (r) => {
      if (!r.confirm) return
      const rt = auth.refresh
      clearAuth()
      if (rt) api.logout(rt).catch(() => {})
      switchTab('/pages/index/index')
    },
  })
}
</script>

<style lang="scss" scoped>
.me-card {
  padding: 20px 16px;
  display: flex;
  align-items: center;
  gap: 16px;
}
.menu {
  min-height: 56px;
  padding: 0 16px;
  display: flex;
  align-items: center;
  gap: 12px;
}
@media (min-width: 1024px) {
  .me-wrap {
    max-width: 560px;
  }
}
</style>
