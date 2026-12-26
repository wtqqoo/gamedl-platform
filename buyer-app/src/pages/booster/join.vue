<template>
  <AppShell title="加入店铺当打手" back nav="me">
    <view class="wrap col" style="gap: 16px">
      <view class="surface col box">
        <text class="t14 b">邀请码</text>
        <text class="t12 muted">找商家要 8 位邀请码（在商家后台“打手 → 添加打手”里）。</text>
        <view class="field">
          <input v-model="code" class="input num" maxlength="8" placeholder="例如 7KQ3MX2P" placeholder-class="placeholder" @confirm="lookup" />
        </view>
        <view v-if="!shop" class="btn dark-btn press" :class="{ disabled: code.trim().length !== 8 }" style="height: 44px" @tap="lookup">查找商家</view>
      </view>

      <view v-if="shop" class="surface col box">
        <text class="t12 muted">要加入的商家</text>
        <text class="tl b">{{ shop.tenant_name }}</text>
        <text class="t14 b" style="margin-top: 8px">你的打手昵称</text>
        <view class="field">
          <input v-model="nickname" class="input" maxlength="20" placeholder="买家和商家看到的名字" placeholder-class="placeholder" />
        </view>
        <text class="t12 muted">加入后可以在“打手工作台”接这家的单。一个账号只能在一家店当打手。</text>
        <view class="btn primary press" style="height: 48px" @tap="join">加入</view>
      </view>
    </view>
  </AppShell>
</template>

<script setup lang="ts">
import { ref, watch } from 'vue'
import { onLoad } from '@dcloudio/uni-app'
import AppShell from '@/components/AppShell.vue'
import { api } from '@/api'
import { auth } from '@/utils/auth'
import { requireLogin } from '@/utils/nav'
import { toastError } from '@/utils/request'

// 打手用商家给的邀请码加入店铺。链接里带了 code 就自动查。
const code = ref('')
const nickname = ref('')
const shop = ref<{ tenant_name: string } | null>(null)
const busy = ref(false)

watch(code, (v) => {
  shop.value = null
  if (v !== v.toUpperCase()) code.value = v.toUpperCase()
})

onLoad((q) => {
  if (!requireLogin()) return
  nickname.value = auth.user?.display_name || ''
  code.value = String(q?.code || '').toUpperCase()
  if (code.value.length === 8) lookup()
})

async function lookup() {
  const c = code.value.trim().toUpperCase()
  if (c.length !== 8) return
  try {
    shop.value = await api.lookupInvite(c)
  } catch (e) {
    toastError(e)
  }
}

async function join() {
  if (busy.value || !shop.value) return
  busy.value = true
  try {
    await api.acceptInvite(code.value.trim().toUpperCase(), nickname.value.trim())
    uni.showToast({ title: '已加入', icon: 'success' })
    setTimeout(() => uni.redirectTo({ url: '/pages/booster/index' }), 600)
  } catch (e) {
    toastError(e)
  } finally {
    busy.value = false
  }
}
</script>

<style lang="scss" scoped>
.box {
  padding: 16px;
  gap: 10px;
}
.btn.disabled {
  opacity: 0.5;
}
</style>
