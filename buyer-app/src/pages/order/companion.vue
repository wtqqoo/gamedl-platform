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
      <view v-else class="cols">
        <view class="col" style="gap: 16px; min-width: 0">
          <view class="dark journey">
            <view class="col" style="gap: 4px">
              <text class="t12" style="color: #b0b4ba">{{ game?.name }} 陪玩</text>
              <text class="tx b num">{{ hours }} 小时</text>
            </view>
            <text class="tl b num" style="color: var(--a9)">¥{{ yuan(total) }}</text>
          </view>

          <view class="surface col" style="padding: 16px; gap: 16px">
            <view v-if="servers.length" class="pickrow">
              <text class="t12 muted">区服</text>
              <view class="row" style="gap: 8px; flex-wrap: wrap">
                <view v-for="s in servers" :key="s" class="chip press" :class="{ on: s === server }" @tap="server = s">{{ s }}</view>
              </view>
            </view>
            <view class="pickrow">
              <text class="t12 muted">时长</text>
              <view class="hours">
                <view v-for="h in options" :key="h" class="chip press" :class="{ on: h === hours }" @tap="hours = h">{{ h }} 小时</view>
              </view>
            </view>
          </view>

          <view v-if="companions.length" class="surface col" style="padding: 16px; gap: 8px">
            <view class="row between" style="gap: 12px; margin-bottom: 4px; align-items: baseline">
              <text class="t14 b">陪玩师</text>
              <text class="t12 muted">{{ picked ? '只有 ' + picked.nickname + ' 能接这单' : '不指定，店里的陪玩师都能接' }}</text>
            </view>
            <view class="chip press anyone" :class="{ on: !boosterId }" @tap="boosterId = 0">不指定，接单最快</view>
            <CompanionCard v-for="c in companions" :key="c.id" :c="c" :selected="c.id === boosterId" @pick="boosterId = c.id" />
          </view>

          <view class="surface col" style="padding: 16px; gap: 8px">
            <view class="row between" style="gap: 12px; margin-bottom: 4px; align-items: baseline">
              <text class="t14 b">怎么联系你</text>
              <text class="t12 muted">陪玩师接单后按这里约时间</text>
            </view>
            <view class="field">
              <text class="field-label">备注</text>
              <input
                v-model="note"
                class="input"
                maxlength="200"
                placeholder="游戏昵称或 ID，方便的时间，如：小李，今晚 8 点后"
                placeholder-class="placeholder"
              />
            </view>
          </view>

          <text class="t12 muted" style="padding: 0 4px">
            不需要提供游戏账号。付款后资金由平台托管，陪完你确认后才结算给商家；24 小时无人接单自动全额退款，陪玩师接单后需在 24 小时内约好时间陪完。
          </text>
        </view>

        <view class="aside surface">
          <view class="row" style="gap: 12px">
            <ShopAvatar v-if="shop" :shop="shop" />
            <view class="col" style="gap: 4px">
              <text class="t14 b">{{ shop?.name }}</text>
              <text class="t12 muted">每小时 ¥{{ yuan(item.hour_price_cents) }}</text>
            </view>
          </view>
          <view class="col hairline-top" style="gap: 8px; padding-top: 16px">
            <view v-if="picked" class="row between t14">
              <text class="muted">陪玩师</text>
              <text>{{ picked.nickname }}</text>
            </view>
            <view class="row between t14">
              <text class="muted">¥{{ yuan(item.hour_price_cents) }} × {{ hours }} 小时</text>
              <text class="num">¥{{ yuan(total) }}</text>
            </view>
          </view>
          <view class="row between hairline-top" style="padding-top: 16px; align-items: baseline">
            <text class="t14 b">合计</text>
            <text class="tx b num accent">¥{{ yuan(total) }}</text>
          </view>
          <view class="cta press" :class="{ disabled: submitting }" @tap="submit">{{ submitting ? '提交中' : '提交订单并付款' }}</view>
        </view>
      </view>
    </view>

    <template v-if="item" #bar>
      <view class="col">
        <text class="t12 muted">合计</text>
        <text class="tx b num accent">¥{{ yuan(total) }}</text>
      </view>
      <view class="cta press grow" :class="{ disabled: submitting }" @tap="submit">{{ submitting ? '提交中' : '提交订单并付款' }}</view>
    </template>
  </AppShell>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { onLoad } from '@dcloudio/uni-app'
import AppShell from '@/components/AppShell.vue'
import ShopAvatar from '@/components/ShopAvatar.vue'
import CompanionCard from '@/components/CompanionCard.vue'
import { api, type BoostItem, type Companion, type Game, type Shop } from '@/api'
import { yuan } from '@/utils/format'
import { back, go, requireLogin, switchTab } from '@/utils/nav'
import { payOrder } from '@/utils/pay'
import { toastError } from '@/utils/request'

const loading = ref(true)
const shop = ref<Shop | null>(null)
const item = ref<BoostItem | null>(null)
const game = ref<Game | null>(null)
const server = ref('')
const hours = ref(1)
const note = ref('')
const submitting = ref(false)
const companions = ref<Companion[]>([])
const boosterId = ref(0)
const picked = computed(() => companions.value.find((c) => c.id === boosterId.value))

const servers = computed(() => game.value?.attrs?.servers || [])
const options = computed(() => {
  const it = item.value
  if (!it) return []
  const out: number[] = []
  for (let h = it.min_hours; h <= it.max_hours; h++) out.push(h)
  return out
})
// 和服务端同一算法：每小时价格 × 小时数。付款前以服务端订单金额为准。
const total = computed(() => (item.value?.hour_price_cents || 0) * hours.value)

onLoad(async (q) => {
  const slug = String(q?.slug || '')
  const itemId = Number(q?.item || 0)
  try {
    const [s, its, cs] = await Promise.all([api.shop(slug), api.shopItems(slug), api.shopCompanions(slug).catch(() => ({ items: [] as Companion[] }))])
    companions.value = cs.items
    const want = Number(q?.booster || 0)
    if (cs.items.some((c) => c.id === want)) boosterId.value = want
    shop.value = s.shop
    item.value = (its.items || []).find((i) => i.id === itemId && i.kind === 'companion') || null
    game.value = s.games.find((g) => g.game.id === item.value?.game_id)?.game || null
    if (servers.value.length) server.value = servers.value[0]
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
  if (!note.value.trim()) {
    uni.showToast({ title: '请留下游戏昵称或 ID 和方便的时间', icon: 'none' })
    return
  }
  submitting.value = true
  let orderId = 0
  try {
    const o = await api.createOrder({
      item_id: item.value.id,
      server: server.value || undefined,
      hours: hours.value,
      note: note.value.trim(),
      booster_id: boosterId.value || undefined,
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
.journey {
  padding: 16px 20px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
}
.anyone {
  justify-content: flex-start;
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
}
</style>
