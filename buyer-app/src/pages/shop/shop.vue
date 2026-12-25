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
              <view v-if="summary && summary.count" class="row rating" style="gap: 6px; align-items: center">
                <Stars :value="summary.avg" :size="12" />
                <text class="t12 b num">{{ summary.avg.toFixed(1) }}</text>
                <text class="t12 muted">{{ summary.count }} 条评价 · 好评 {{ summary.good_rate }}%</text>
              </view>
              <text v-else-if="summary" class="t12 faint">还没有评价</text>
            </view>
            <view class="fav press" :class="{ on: fav.favorited }" @tap="toggleFavorite">
              <Icon name="heart" :size="16" :color="fav.favorited ? '#CC4E00' : '#1C2024'" />
              <text class="t12 b">{{ fav.favorited ? '已收藏' : '收藏' }}</text>
              <text v-if="fav.favorite_count" class="t12 muted num">{{ fav.favorite_count }}</text>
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

          <view v-if="pickable.length" class="surface col" style="padding: 16px; gap: 12px">
            <view class="row between" style="align-items: baseline">
              <text class="t14 b">陪玩师</text>
              <text class="t12 muted">点名下单，只有 Ta 能接</text>
            </view>
            <view class="companions">
              <CompanionCard v-for="c in pickable" :key="c.id" :c="c" action="点 Ta ›" @pick="pickCompanion" />
            </view>
          </view>

          <view v-if="itemsLoading" class="empty">加载中</view>
          <view v-else-if="!shown.length" class="empty">这个游戏暂时没有商品</view>
          <view v-else class="items">
            <ItemCard v-for="it in shown" :key="it.id" :item="it" @open="order" />
          </view>

          <view id="reviews" class="surface col" style="padding: 16px; gap: 16px">
            <view class="row between">
              <text class="t14 b">买家评价</text>
              <text v-if="summary && summary.count" class="t12 muted">{{ summary.count }} 条</text>
            </view>
            <view v-if="!reviews.length" class="t14 faint">还没有评价，下单完成后可以来评价</view>
            <view v-for="(r, i) in reviews" :key="r.id" :class="{ 'hairline-top': i > 0 }" :style="i > 0 ? 'padding-top: 16px' : ''">
              <ReviewItem :review="r" />
            </view>
            <view v-if="reviewsMore" class="t14 muted press" style="text-align: center" @tap="loadReviews(true)">更多评价</view>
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
import ItemCard from '@/components/ItemCard.vue'
import CompanionCard from '@/components/CompanionCard.vue'
import ShopAvatar from '@/components/ShopAvatar.vue'
import Icon from '@/components/Icon.vue'
import ReviewItem from '@/components/ReviewItem.vue'
import Stars from '@/components/Stars.vue'
import { api, type BoostItem, type Companion, type FavoriteState, type ItemKind, type Review, type ReviewSummary, type Shop, type ShopGame } from '@/api'
import { kindName } from '@/utils/format'
import { requireLogin, switchTab } from '@/utils/nav'
import { isLoggedIn } from '@/utils/auth'
import { toastError } from '@/utils/request'
import { openItem } from '@/utils/actions'

const slug = ref('')
const shop = ref<Shop | null>(null)
const games = ref<ShopGame[]>([])
const gameCode = ref('')
const items = ref<BoostItem[]>([])
const loading = ref(true)
const itemsLoading = ref(false)
const kind = ref<ItemKind | ''>('')
const kinds = computed(() => (['boost', 'companion', 'rental', 'sale'] as const).filter((k) => items.value.some((it) => it.kind === k)))
const summary = ref<ReviewSummary | null>(null)
const reviews = ref<Review[]>([])
const reviewsMore = ref(false)

async function loadReviews(more = false) {
  try {
    const before = more && reviews.value.length ? reviews.value[reviews.value.length - 1].id : 0
    const r = await api.shopReviews(slug.value, before)
    if (r.summary) summary.value = r.summary
    reviews.value = more ? [...reviews.value, ...r.items] : r.items
    reviewsMore.value = r.has_more
  } catch (e) {
    toastError(e)
  }
}

const shown = computed(() => items.value.filter((it) => !kind.value || it.kind === kind.value))

// 收藏：没登录时只显示收藏人数，点了先去登录
const fav = ref<FavoriteState>({ favorited: false, favorite_count: 0 })
const faving = ref(false)
async function toggleFavorite() {
  if (faving.value || !requireLogin()) return
  faving.value = true
  try {
    fav.value = await api.setFavorite(slug.value, !fav.value.favorited)
    uni.showToast({ title: fav.value.favorited ? '已收藏，可以在“我的收藏”里找到' : '已取消收藏', icon: 'none' })
  } catch (e) {
    toastError(e)
  } finally {
    faving.value = false
  }
}

// 陪玩师：当前游戏有陪玩商品、没筛到别的业务时展示；点 Ta 进这个游戏的陪玩下单页并选好人
const companions = ref<Companion[]>([])
const companionItem = computed(() => items.value.find((it) => it.kind === 'companion'))
const pickable = computed(() => (companionItem.value && (!kind.value || kind.value === 'companion') ? companions.value : []))
function pickCompanion(c: Companion) {
  const it = companionItem.value
  if (it) uni.navigateTo({ url: `/pages/order/companion?slug=${encodeURIComponent(slug.value)}&item=${it.id}&booster=${c.id}` })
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
    fav.value = { favorited: false, favorite_count: r.favorite_count }
    if (isLoggedIn()) api.favoriteState(slug.value).then((st) => (fav.value = st), () => {})
    const want = String(q?.game || '')
    const first = games.value.find((g) => g.game.code === want) || games.value[0]
    loadReviews()
    api.shopCompanions(slug.value).then((r) => (companions.value = r.items), () => {})
    if (first) await pickGame(first.game.code)
  } catch (e) {
    toastError(e)
  } finally {
    loading.value = false
  }
})

function order(it: BoostItem) {
  openItem(it, slug.value)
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
.fav {
  flex: none;
  height: 32px;
  padding: 0 12px;
  border-radius: 16px;
  display: flex;
  align-items: center;
  gap: 4px;
  box-shadow: inset 0 0 0 var(--hair) var(--s6);
}
.fav.on {
  background: #fff1e6;
  box-shadow: none;
  color: var(--a11);
}
.companions {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 8px;
}
@media (min-width: 768px) {
  .companions {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
.items {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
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
