<template>
  <AppShell :title="shop ? shop.name : '店铺'" back nav="home">
    <view class="wrap">
      <view class="crumb t14 muted">
        <text class="press" @tap="switchTab('/pages/index/index')">首页</text>
        <text>/</text>
        <text style="color: var(--s12)">{{ shop ? shop.name : '' }}</text>
      </view>

      <view v-if="loading" class="empty">加载中</view>
      <view v-else-if="!shop" class="empty">店铺不存在或已打烊</view>
      <view v-else class="shop-cols">
        <view class="shop-side col" style="gap: 16px">
          <view class="surface shop-card">
            <ShopAvatar :shop="shop" :size="56" />
            <view class="col grow" style="gap: 4px">
              <text class="tl b">{{ shop.name }}</text>
              <text class="t12 muted">{{ shop.intro || '游戏服务店铺' }}</text>
            </view>
          </view>
          <Assurance />
        </view>

        <view class="col" style="gap: 16px; min-width: 0">
          <view v-if="games.length > 1" class="row" style="gap: 8px; flex-wrap: wrap">
            <view v-for="g in games" :key="g.game.code" class="pill press" :class="{ on: g.game.code === gameCode }" @tap="pickGame(g.game.code)">
              {{ g.display_name || g.game.name }}
            </view>
          </view>

          <view v-if="kinds.length > 1" class="row" style="gap: 8px">
            <view class="pill press" :class="{ on: kind === '' }" @tap="kind = ''">全部</view>
            <view v-for="k in kinds" :key="k" class="pill press" :class="{ on: kind === k }" @tap="kind = k">{{ kindName(k) }}</view>
          </view>

          <view v-if="itemsLoading" class="empty">加载中</view>
          <view v-else-if="!shown.length" class="empty">这个游戏暂时没有商品</view>
          <view v-else class="items">
            <view v-for="it in shown" :key="it.id" class="surface item press" @tap="order(it)">
              <view class="col" style="gap: 4px">
                <text class="t14 b">{{ it.title }}</text>
                <text v-if="it.description" class="t12 muted">{{ it.description }}</text>
              </view>
              <view v-if="it.kind === 'companion'" class="row" style="gap: 8px; flex-wrap: wrap">
                <text class="badge">陪玩</text>
                <text class="badge">一次 {{ it.min_hours }}–{{ it.max_hours }} 小时</text>
                <text class="badge">不需要游戏账号</text>
              </view>
              <view v-else-if="it.kind === 'rental'" class="row" style="gap: 8px; flex-wrap: wrap">
                <text class="badge">租号</text>
                <text class="badge">押金 ¥{{ yuan(it.deposit_cents) }}</text>
                <text class="badge">一次 {{ it.min_hours }}–{{ it.max_hours }} 小时</text>
                <text v-if="it.rented" class="badge accent">出租中</text>
              </view>
              <view v-else-if="it.kind === 'sale'" class="row" style="gap: 8px; flex-wrap: wrap">
                <text class="badge">买号</text>
                <text class="badge">付款秒发账号</text>
                <text class="badge">平台托管 72 小时</text>
              </view>
              <view v-else class="row" style="gap: 8px; flex-wrap: wrap">
                <text class="badge">代练</text>
                <text class="badge">每段约 {{ it.hours_per_step }} 小时</text>
                <text v-if="it.require_account" class="badge">需要提供游戏账号</text>
              </view>
              <view class="row between hairline-top" style="padding-top: 12px">
                <text v-if="it.kind === 'sale'" class="t14 b num accent">¥{{ yuan(it.price_cents) }}<text class="t12 muted" style="font-weight: 400; margin-left: 4px">一口价</text></text>
                <text v-else-if="it.kind !== 'boost'" class="t14 b num accent">¥{{ yuan(it.hour_price_cents) }}<text class="t12 muted" style="font-weight: 400; margin-left: 4px">每小时</text></text>
                <text v-else class="t14 b num accent">¥{{ yuan(minPrice(it)) }} 起<text class="t12 muted" style="font-weight: 400; margin-left: 4px">每段</text></text>
                <view class="btn dark-btn small">{{ btnText(it) }}</view>
              </view>
            </view>
          </view>
        </view>
      </view>
    </view>
  </AppShell>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { onLoad } from '@dcloudio/uni-app'
import AppShell from '@/components/AppShell.vue'
import Assurance from '@/components/Assurance.vue'
import ShopAvatar from '@/components/ShopAvatar.vue'
import { api, type BoostItem, type ItemKind, type Shop, type ShopGame } from '@/api'
import { kindName, yuan } from '@/utils/format'
import { go, switchTab } from '@/utils/nav'
import { toastError } from '@/utils/request'

const slug = ref('')
const shop = ref<Shop | null>(null)
const games = ref<ShopGame[]>([])
const gameCode = ref('')
const items = ref<BoostItem[]>([])
const loading = ref(true)
const itemsLoading = ref(false)
const kind = ref<ItemKind | ''>('')
const kinds = computed(() => (['boost', 'companion', 'rental', 'sale'] as const).filter((k) => items.value.some((it) => it.kind === k)))
const shown = computed(() => items.value.filter((it) => !kind.value || it.kind === kind.value))

function minPrice(it: BoostItem) {
  const v = Object.values(it.step_prices || {})
  return v.length ? Math.min(...v) : 0
}

async function pickGame(code: string) {
  gameCode.value = code
  itemsLoading.value = true
  try {
    items.value = (await api.shopItems(slug.value, code)).items || []
  } catch (e) {
    items.value = []
    toastError(e)
  } finally {
    itemsLoading.value = false
  }
}

onLoad(async (q) => {
  slug.value = String(q?.slug || '')
  try {
    const r = await api.shop(slug.value)
    shop.value = r.shop
    games.value = (r.games || []).filter((g) => g.boost_enabled || g.companion_enabled || g.rental_enabled || g.sale_enabled)
    uni.setNavigationBarTitle({ title: r.shop.name })
    const want = String(q?.game || '')
    const first = games.value.find((g) => g.game.code === want) || games.value[0]
    if (first) await pickGame(first.game.code)
  } catch (e) {
    toastError(e)
  } finally {
    loading.value = false
  }
})

function btnText(it: BoostItem) {
  if (it.kind === 'rental') return it.rented ? '出租中' : '选时长租号'
  if (it.kind === 'sale') return '立即购买'
  return it.kind === 'companion' ? '选时长下单' : '选段位下单'
}

function order(it: BoostItem) {
  if (it.kind === 'rental' && it.rented) {
    uni.showToast({ title: '这个号正在出租中，晚点再来', icon: 'none' })
    return
  }
  const page = { boost: 'create', companion: 'companion', rental: 'rental', sale: 'sale' }[it.kind]
  go(`/pages/order/${page}?slug=${encodeURIComponent(slug.value)}&item=${it.id}`)
}
</script>

<style lang="scss" scoped>
.crumb {
  display: none;
  gap: 8px;
  align-items: center;
}
.shop-cols {
  display: flex;
  flex-direction: column;
  gap: 16px;
}
.shop-card {
  padding: 16px;
  display: flex;
  align-items: center;
  gap: 12px;
}
.items {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 12px;
}
.item {
  padding: 16px;
  display: flex;
  flex-direction: column;
  gap: 12px;
}
@media (min-width: 768px) {
  .items {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 16px;
  }
}
@media (min-width: 1024px) {
  .crumb {
    display: flex;
  }
  .shop-cols {
    display: grid;
    grid-template-columns: clamp(300px, 24vw, 400px) minmax(0, 1fr);
    gap: 24px;
    align-items: start;
  }
  .shop-side {
    position: sticky;
    top: 88px;
  }
  .shop-card {
    padding: 24px;
    flex-direction: column;
    align-items: flex-start;
  }
}
@media (min-width: 1440px) {
  .items {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }
}
</style>
