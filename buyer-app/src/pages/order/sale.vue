<template>
  <AppShell :title="item ? item.title : '下单'" :sub="shop ? shop.name : ''" back nav="home">
    <view class="wrap order-wrap">
      <view class="crumb t14 muted">
        <text class="press" @tap="switchTab('/pages/index/index')">首页</text>
        <text>/</text>
        <text class="press" @tap="back()">{{ shop ? shop.name : '' }}</text>
        <text>/</text>
        <text style="color: var(--s12)">{{ item ? item.title : '' }}</text>
      </view>

      <view v-if="loading" class="empty">加载中</view>
      <view v-else-if="!item" class="empty col" style="align-items: center; gap: 16px">
        <text>这个账号已经卖出或下架了</text>
        <view class="btn dark-btn press" @tap="shop ? go('/pages/shop/shop?slug=' + shop.slug) : switchTab('/pages/index/index')">{{ shop ? '回店铺看看别的' : '去首页逛逛' }}</view>
      </view>
      <view v-else class="cols">
        <view class="col" style="gap: 16px; min-width: 0">
          <view class="dark journey">
            <view class="col" style="gap: 4px">
              <text class="t12" style="color: #b0b4ba">{{ game?.name }} 账号交易</text>
              <text class="tx b">{{ item.title }}</text>
            </view>
            <text class="tl b num" style="color: var(--a9)">¥{{ yuan(item.price_cents) }}</text>
          </view>

          <view class="surface col" style="padding: 16px; gap: 16px">
            <view v-if="item.description" class="pickrow">
              <text class="t12 muted">账号介绍</text>
              <text class="t14">{{ item.description }}</text>
            </view>
            <view class="pickrow">
              <text class="t12 muted">怎么交易</text>
              <view class="col t14" style="gap: 6px">
                <text>1. 付款后马上能在订单里看到账号密码和换绑说明</text>
                <text>2. 登录验号，改密码，换绑手机和实名</text>
                <text>3. 没问题点“确认收货”，钱才会打给卖家</text>
              </view>
            </view>
          </view>

          <view class="surface inline-price col" style="padding: 16px; gap: 8px">
            <view class="row between t14">
              <text class="muted">一口价</text>
              <text class="num">¥{{ yuan(item.price_cents) }}</text>
            </view>
          </view>

          <text class="t12 muted" style="padding: 0 4px">
            付款后货款由平台托管 72 小时。账号和描述不符、登不上或被卖家找回，请在确认收货前申诉，平台核实后原路退款；72 小时内不确认也不申诉，系统自动确认收货。
          </text>
        </view>

        <view class="aside surface">
          <view class="row" style="gap: 12px">
            <ShopAvatar v-if="shop" :shop="shop" />
            <view class="col" style="gap: 4px">
              <text class="t14 b">{{ shop?.name }}</text>
              <text class="t12 muted">平台托管 72 小时，确认收货后打款给卖家</text>
            </view>
          </view>
          <view class="row between hairline-top" style="padding-top: 16px; align-items: baseline">
            <text class="t14 b">一口价</text>
            <text class="tx b num accent">¥{{ yuan(item.price_cents) }}</text>
          </view>
          <view class="cta press" :class="{ disabled: submitting }" @tap="submit">{{ submitting ? '提交中' : '立即购买' }}</view>
        </view>
      </view>
    </view>

    <template v-if="item" #bar>
      <view class="col">
        <text class="t12 muted">一口价</text>
        <text class="tx b num accent">¥{{ yuan(item.price_cents) }}</text>
      </view>
      <view class="cta press grow" :class="{ disabled: submitting }" @tap="submit">{{ submitting ? '提交中' : '立即购买' }}</view>
    </template>
  </AppShell>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { onLoad } from '@dcloudio/uni-app'
import AppShell from '@/components/AppShell.vue'
import ShopAvatar from '@/components/ShopAvatar.vue'
import { api, type BoostItem, type Game, type Shop } from '@/api'
import { yuan } from '@/utils/format'
import { back, go, requireLogin, switchTab } from '@/utils/nav'
import { payOrder } from '@/utils/pay'
import { toastError } from '@/utils/request'

const loading = ref(true)
const shop = ref<Shop | null>(null)
const item = ref<BoostItem | null>(null)
const game = ref<Game | null>(null)
const submitting = ref(false)

onLoad(async (q) => {
  const slug = String(q?.slug || '')
  const itemId = Number(q?.item || 0)
  try {
    const [s, its] = await Promise.all([api.shop(slug), api.shopItems(slug)])
    shop.value = s.shop
    // 已卖出的账号店铺里不再列出
    item.value = (its.items || []).find((i) => i.id === itemId && i.kind === 'sale') || null
    game.value = s.games.find((g) => g.game.id === item.value?.game_id)?.game || null
  } catch (e) {
    toastError(e)
  } finally {
    loading.value = false
  }
})

async function submit() {
  if (submitting.value || !item.value) return
  if (!requireLogin()) return
  submitting.value = true
  let orderId = 0
  try {
    const o = await api.createOrder({ item_id: item.value.id })
    orderId = o.id
    const r = await payOrder(o.order_no, o.amount_cents, o.id)
    if (r === 'redirect') return // 已跳到支付页，付完回到订单详情
    if (r === 'paid') uni.showToast({ title: '付款成功', icon: 'success' })
  } catch (e) {
    toastError(e)
  } finally {
    submitting.value = false
  }
  if (orderId) uni.redirectTo({ url: '/pages/orders/detail?id=' + orderId })
}
</script>

<style lang="scss" scoped>
.order-wrap .crumb {
  display: none;
  gap: 8px;
  align-items: center;
}
.cols {
  display: flex;
  flex-direction: column;
  gap: 16px;
}
.aside {
  display: none;
  padding: 24px;
  flex-direction: column;
  gap: 16px;
}
.inline-price {
  display: flex;
}
.journey {
  padding: 16px 20px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
}
.pickrow {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
@media (min-width: 768px) {
  .order-wrap {
    max-width: 768px;
    margin: 0 auto;
  }
  .pickrow {
    display: grid;
    grid-template-columns: 80px minmax(0, 1fr);
    gap: 16px;
    align-items: center;
  }
}
@media (min-width: 1024px) {
  .order-wrap {
    max-width: none;
  }
  .order-wrap .crumb {
    display: flex;
  }
  .cols {
    display: grid;
    grid-template-columns: minmax(0, 1fr) clamp(360px, 28vw, 480px);
    gap: 24px;
    align-items: start;
  }
  .aside {
    display: flex;
    position: sticky;
    top: 88px;
  }
  .inline-price {
    display: none;
  }
}
</style>
