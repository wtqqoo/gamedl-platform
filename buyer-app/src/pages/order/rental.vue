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
        <text>商品不存在或已下架</text>
        <view class="btn dark-btn press" @tap="shop ? go('/pages/shop/shop?slug=' + shop.slug) : switchTab('/pages/index/index')">{{ shop ? '回店铺看看别的' : '去首页逛逛' }}</view>
      </view>
      <view v-else-if="item.rented" class="empty col" style="align-items: center; gap: 16px">
        <text>这个号正在出租中，晚点再来</text>
        <view class="btn dark-btn press" @tap="shop ? go('/pages/shop/shop?slug=' + shop.slug) : back()">回店铺看看别的</view>
      </view>
      <view v-else class="cols">
        <view class="col" style="gap: 16px; min-width: 0">
          <view class="dark journey">
            <view class="col" style="gap: 4px">
              <text class="t12" style="color: #b0b4ba">{{ game?.name }} 租号</text>
              <text class="tx b num">{{ hours }} 小时</text>
            </view>
            <text class="tl b num" style="color: var(--a9)">¥{{ yuan(total) }}</text>
          </view>

          <view class="surface col" style="padding: 16px; gap: 16px">
            <view v-if="item.description" class="pickrow">
              <text class="t12 muted">账号</text>
              <text class="t14">{{ item.description }}</text>
            </view>
            <view class="pickrow">
              <text class="t12 muted">租多久</text>
              <view class="hours">
                <view v-for="h in options" :key="h" class="chip press" :class="{ on: h === hours }" @tap="hours = h">{{ h }} 小时</view>
              </view>
            </view>
          </view>

          <view class="surface inline-price col" style="padding: 16px; gap: 8px">
            <view class="row between t14">
              <text class="muted">租金 ¥{{ yuan(item.hour_price_cents) }} × {{ hours }} 小时</text>
              <text class="num">¥{{ yuan(rent) }}</text>
            </view>
            <view class="row between t14">
              <text class="muted">押金（验号后原路退回）</text>
              <text class="num">¥{{ yuan(item.deposit_cents) }}</text>
            </view>
          </view>

          <text class="t12 muted" style="padding: 0 4px">
            付款后马上能在订单里看到账号密码，租期从付款开始算，到期自动收回，也可以提前归还（没用完的时间不退租金）。归还后商家 24 小时内验号，没问题押金原路退回，超时不验号也会自动退。请勿修改密码、绑定或删除角色、分解道具，否则商家可以申请扣押金，由平台裁定。
          </text>
        </view>

        <view class="aside surface">
          <view class="row" style="gap: 12px">
            <ShopAvatar v-if="shop" :shop="shop" />
            <view class="col" style="gap: 4px">
              <text class="t14 b">{{ shop?.name }}</text>
              <text class="t12 muted">每小时 ¥{{ yuan(item.hour_price_cents) }}，押金 ¥{{ yuan(item.deposit_cents) }}</text>
            </view>
          </view>
          <view class="col hairline-top" style="gap: 8px; padding-top: 16px">
            <view class="row between t14">
              <text class="muted">租金 ¥{{ yuan(item.hour_price_cents) }} × {{ hours }} 小时</text>
              <text class="num">¥{{ yuan(rent) }}</text>
            </view>
            <view class="row between t14">
              <text class="muted">押金（验号后退回）</text>
              <text class="num">¥{{ yuan(item.deposit_cents) }}</text>
            </view>
          </view>
          <view class="row between hairline-top" style="padding-top: 16px; align-items: baseline">
            <text class="t14 b">合计</text>
            <text class="tx b num accent">¥{{ yuan(total) }}</text>
          </view>
          <view class="cta press" :class="{ disabled: submitting }" @tap="submit">{{ submitting ? '提交中' : '付款租号' }}</view>
        </view>
      </view>
    </view>

    <template v-if="item && !item.rented" #bar>
      <view class="col">
        <text class="t12 muted">合计</text>
        <text class="tx b num accent">¥{{ yuan(total) }}</text>
      </view>
      <view class="cta press grow" :class="{ disabled: submitting }" @tap="submit">{{ submitting ? '提交中' : '付款租号' }}</view>
    </template>
  </AppShell>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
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
const hours = ref(1)
const submitting = ref(false)

// 常用时长，限在商品允许的范围内，再补上最少和最多
const PRESETS = [1, 2, 3, 4, 6, 8, 12, 24, 48, 72, 168]
const options = computed(() => {
  const it = item.value
  if (!it) return []
  const set = new Set([it.min_hours, ...PRESETS.filter((h) => h >= it.min_hours && h <= it.max_hours), it.max_hours])
  return [...set].sort((a, b) => a - b)
})
// 和服务端同一算法：租金 = 每小时价格 × 小时数，付款 = 租金 + 押金。付款前以服务端订单金额为准。
const rent = computed(() => (item.value?.hour_price_cents || 0) * hours.value)
const total = computed(() => rent.value + (item.value?.deposit_cents || 0))

onLoad(async (q) => {
  const slug = String(q?.slug || '')
  const itemId = Number(q?.item || 0)
  try {
    const [s, its] = await Promise.all([api.shop(slug), api.shopItems(slug)])
    shop.value = s.shop
    item.value = (its.items || []).find((i) => i.id === itemId && i.kind === 'rental') || null
    game.value = s.games.find((g) => g.game.id === item.value?.game_id)?.game || null
    if (item.value) hours.value = Math.min(Math.max(2, item.value.min_hours), item.value.max_hours)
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
    const o = await api.createOrder({
      item_id: item.value.id,
      hours: hours.value,
    })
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
.hours {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 8px;
}
@media (min-width: 768px) {
  .order-wrap {
    max-width: 768px;
    margin: 0 auto;
  }
  .hours {
    grid-template-columns: repeat(6, minmax(0, 1fr));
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
