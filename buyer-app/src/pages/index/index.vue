<template>
  <AppShell tab="home">
    <view class="wrap">
      <!-- 手机和平板的顶栏：搜索和消息 -->
      <view class="home-head">
        <view class="search grow">
          <Icon name="search" :size="18" color="#8B8D98" />
          <input v-model="keyword" class="input" placeholder-class="placeholder" :placeholder="searchHint" confirm-type="search" />
        </view>
        <view class="iconbtn press" @tap="openMessages">
          <Icon name="bell" />
          <view v-if="unread > 0" class="bell-dot" />
        </view>
      </view>

      <view class="desk-title row between">
        <text class="tx b">代练 · 陪玩 · 租号 · 买号</text>
        <view class="search" style="width: 320px; height: 40px">
          <Icon name="search" :size="18" color="#8B8D98" />
          <input v-model="keyword" class="input" :placeholder="searchHint" placeholder-class="placeholder" />
        </view>
      </view>

      <swiper v-if="banners.length" class="banners" circular autoplay :interval="5000" :indicator-dots="banners.length > 1" indicator-active-color="#ffffff">
        <swiper-item v-for="b in banners" :key="b.id">
          <view class="banner press" @tap="openLink(b.link)">
            <image class="banner-img" :src="b.image_url" mode="aspectFill" />
            <text class="banner-title t14 b">{{ b.title }}</text>
          </view>
        </swiper-item>
      </swiper>

      <view v-if="notices.length" class="notice surface press" @tap="showNotice(notices[0])">
        <Icon name="bell" :size="16" color="#CC4E00" />
        <text class="t14 grow notice-text">{{ notices[0].title }}</text>
        <text v-if="notices.length > 1" class="t12 muted">共 {{ notices.length }} 条</text>
        <Icon name="chevron" :size="16" color="#8B8D98" />
      </view>

      <view v-if="games.length" class="games">
        <view v-for="g in games" :key="g.code" class="pill press" :class="{ on: g.code === gameCode }" @tap="pickGame(g.code)">
          {{ g.name }}
        </view>
      </view>

      <view v-if="game" class="biz">
        <view v-for="b in BIZ" :key="b.key" class="biz-tab press" :class="{ on: biz === b.key }" @tap="pickBiz(b.key)">{{ b.label }}</view>
      </view>

      <view v-if="game && biz !== 'boost'" class="col" style="gap: 12px">
        <view class="row between" style="padding: 0 4px; gap: 12px; flex-wrap: wrap">
          <text class="tl b">{{ game.name }}{{ bizLabel }}</text>
          <view class="row" style="gap: 8px">
            <view v-for="o in SORTS" :key="o.key" class="sort t12 press" :class="{ on: sort === o.key }" @tap="pickSort(o.key)">{{ o.label }}</view>
          </view>
        </view>
        <view v-if="itemsLoading && !items.length" class="empty">加载中</view>
        <view v-else-if="!items.length" class="empty">{{ keyword ? '没有找到相关商品' : `${game.name}还没有${bizLabel}商品` }}</view>
        <view v-else class="market">
          <ItemCard v-for="it in items" :key="it.id" :item="it" :shop-name="it.shop.name" :rating="it.shop.rating" @open="openItem(it, it.shop.slug)" />
        </view>
        <view v-if="hasMore" class="more t14 press" @tap="loadItems(true)">{{ itemsLoading ? '加载中' : '加载更多' }}</view>
      </view>

      <view v-if="game && biz === 'boost'" class="hero">
        <view class="dark quote press" @tap="scrollToShops">
          <view class="row between" style="gap: 12px">
            <text class="t14 b">{{ game.name }}排位代练</text>
            <text class="t12" style="color: #b0b4ba">按段计价</text>
          </view>
          <view class="row" style="gap: 12px">
            <text class="tx b">{{ ranks[0] || '当前段位' }}</text>
            <Icon name="arrow" color="#B0B4BA" />
            <text class="tx b">{{ ranks[ranks.length - 1] || '目标段位' }}</text>
          </view>
          <view class="row" style="gap: 4px">
            <view v-for="i in segCount" :key="i" class="seg" />
          </view>
          <view class="row between" style="gap: 12px">
            <text class="t12" style="color: #b0b4ba">{{ ranks.length }} 个段位任选，付款后由平台托管</text>
            <view class="hero-btn t14 b">选店铺报价</view>
          </view>
        </view>
        <Assurance />
      </view>

      <view v-if="biz === 'boost'" id="shops" class="col" style="gap: 12px">
        <view class="row between" style="padding: 0 4px">
          <text class="tl b">{{ game ? game.name + '店铺' : '店铺' }}</text>
          <text v-if="shops.length" class="t14 muted">{{ shops.length }} 家</text>
        </view>
        <view v-if="loading" class="empty">加载中</view>
        <view v-else-if="!filtered.length" class="empty">{{ keyword ? '没有找到相关店铺' : '这个游戏还没有店铺' }}</view>
        <view v-else class="shops">
          <view v-for="s in filtered" :key="s.id" class="surface shop press" @tap="openShop(s.slug)">
            <ShopAvatar :shop="s" class="shop-logo" />
            <view class="col" style="gap: 4px; min-width: 0">
              <text class="t14 b ellipsis">{{ s.name }}</text>
              <text v-if="ratings[s.id]" class="t12 muted ellipsis num">★ {{ ratings[s.id].avg.toFixed(1) }} · {{ ratings[s.id].count }} 条评价</text>
              <text v-else class="t12 muted ellipsis">{{ s.intro || '游戏服务店铺' }}</text>
            </view>
            <view class="shop-go row t14 muted">
              <text class="go-text">进店</text>
              <Icon name="chevron" :size="18" color="#8B8D98" />
            </view>
          </view>
        </view>
      </view>
    </view>
  </AppShell>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { onLoad, onShow } from '@dcloudio/uni-app'
import AppShell from '@/components/AppShell.vue'
import Assurance from '@/components/Assurance.vue'
import Icon from '@/components/Icon.vue'
import ItemCard from '@/components/ItemCard.vue'
import ShopAvatar from '@/components/ShopAvatar.vue'
import { api, type Announcement, type Game, type MarketItem, type ReviewSummary, type Shop } from '@/api'
import { openItem } from '@/utils/actions'
import { auth } from '@/utils/auth'
import { go, switchTab } from '@/utils/nav'
import { toastError } from '@/utils/request'

const games = ref<Game[]>([])
const gameCode = ref('')
const shops = ref<Shop[]>([])
const loading = ref(true)
const keyword = ref('')
const unread = ref(0)
const ratings = ref<Record<number, ReviewSummary>>({})

// 代练按店铺逛（各店分段定价不好直接比）；陪玩、租号、买号跨店铺直接列商品
type Biz = 'boost' | 'companion' | 'rental' | 'sale'
const BIZ: { key: Biz; label: string }[] = [
  { key: 'boost', label: '代练' },
  { key: 'companion', label: '陪玩' },
  { key: 'rental', label: '租号' },
  { key: 'sale', label: '买号' },
]
const SORTS = [
  { key: '', label: '最新' },
  { key: 'price_asc', label: '价格从低到高' },
  { key: 'price_desc', label: '价格从高到低' },
]
const biz = ref<Biz>('boost')
const sort = ref('')
const items = ref<MarketItem[]>([])
const hasMore = ref(false)
const itemsLoading = ref(false)
let itemsSeq = 0
const bizLabel = computed(() => BIZ.find((b) => b.key === biz.value)?.label || '')
const searchHint = computed(() => (biz.value === 'boost' ? '搜店铺' : `搜${bizLabel.value}`))

async function loadItems(more = false) {
  if (biz.value === 'boost' || !gameCode.value || (more && itemsLoading.value)) return
  const seq = ++itemsSeq
  itemsLoading.value = true
  try {
    const r = await api.browse(gameCode.value, {
      kind: biz.value,
      sort: sort.value,
      q: keyword.value.trim(),
      offset: more ? items.value.length : 0,
      limit: 20,
    })
    if (seq !== itemsSeq) return // 已经切换了条件，丢掉旧结果
    items.value = more ? [...items.value, ...r.items] : r.items
    hasMore.value = r.has_more
  } catch (e) {
    if (seq === itemsSeq) toastError(e)
  } finally {
    if (seq === itemsSeq) itemsLoading.value = false
  }
}

function pickBiz(b: Biz) {
  if (biz.value === b) return
  biz.value = b
  sort.value = ''
  items.value = []
  loadItems()
}

function pickSort(key: string) {
  sort.value = key
  loadItems()
}

// 搜索词停顿一下再查
let keywordTimer: ReturnType<typeof setTimeout> | undefined
watch(keyword, () => {
  if (biz.value === 'boost') return
  clearTimeout(keywordTimer)
  keywordTimer = setTimeout(() => loadItems(), 300)
})

const game = computed(() => games.value.find((g) => g.code === gameCode.value))
const ranks = computed(() => game.value?.attrs?.ranks || [])
const segCount = computed(() => Math.max(1, Math.min(ranks.value.length - 1, 8)))
const filtered = computed(() => {
  const k = keyword.value.trim()
  if (!k) return shops.value
  return shops.value.filter((s) => s.name.includes(k) || (s.intro || '').includes(k))
})

async function pickGame(code: string) {
  gameCode.value = code
  items.value = []
  loadItems()
  loading.value = true
  try {
    shops.value = (await api.gameShops(code)).items || []
    if (shops.value.length) {
      api
        .shopRatings(shops.value.slice(0, 100).map((s) => s.id))
        .then((r) => (ratings.value = Object.fromEntries(Object.entries(r.ratings).map(([k, v]) => [Number(k), v]))))
        .catch(() => {})
    }
  } catch (e) {
    shops.value = []
    toastError(e)
  } finally {
    loading.value = false
  }
}

// 横幅和公告：拿不到不影响首页
const banners = ref<Announcement[]>([])
const notices = ref<Announcement[]>([])
const TABS = ['/pages/index/index', '/pages/orders/list', '/pages/messages/list', '/pages/me/me']
function openLink(link: string) {
  if (!link) return
  if (link.startsWith('/pages/')) {
    if (TABS.includes(link.split('?')[0])) switchTab(link)
    else go(link)
    return
  }
  // #ifdef H5
  window.open(link, '_blank')
  // #endif
  // #ifdef APP-PLUS
  plus.runtime.openURL(link)
  // #endif
}
let noticeIdx = 0
function showNotice(first: Announcement) {
  noticeIdx = notices.value.indexOf(first)
  const n = notices.value[noticeIdx]
  const next = notices.value[noticeIdx + 1]
  uni.showModal({
    title: n.title,
    content: n.body || n.title,
    confirmText: next ? '下一条' : n.link ? '去看看' : '知道了',
    cancelText: '关闭',
    showCancel: !!next || !!n.link,
    confirmColor: '#CC4E00',
    success: (r) => {
      if (!r.confirm) return
      if (next) showNotice(next)
      else openLink(n.link)
    },
  })
}

onLoad(async (q) => {
  api.announcements().then(
    (r) => {
      banners.value = r.banners
      notices.value = r.notices
    },
    () => {},
  )
  const want = String(q?.biz || '')
  if (BIZ.some((b) => b.key === want)) biz.value = want as Biz
  try {
    games.value = (await api.games()).items || []
    const first = games.value.find((g) => g.code === String(q?.game || '')) || games.value[0]
    if (first) await pickGame(first.code)
    else loading.value = false
  } catch (e) {
    loading.value = false
    toastError(e)
  }
})

onShow(() => {
  if (auth.refresh) api.unreadCount().then((r) => (unread.value = r.count)).catch(() => {})
})

function openShop(slug: string) {
  go('/pages/shop/shop?slug=' + encodeURIComponent(slug) + '&game=' + encodeURIComponent(gameCode.value))
}

function openMessages() {
  switchTab('/pages/messages/list')
}

function scrollToShops() {
  if (shops.value.length === 1) return openShop(shops.value[0].slug)
  uni.pageScrollTo({ selector: '#shops', duration: 200 })
}
</script>

<style lang="scss" scoped>
.home-head {
  display: flex;
  align-items: center;
  gap: 8px;
  padding-top: var(--status-bar-height);
}
.desk-title {
  display: none;
}
.banners {
  height: 140px;
  border-radius: 16px;
  overflow: hidden;
  transform: translateZ(0);
}
.banner {
  position: relative;
  width: 100%;
  height: 100%;
}
.banner-img {
  width: 100%;
  height: 100%;
  display: block;
}
.banner-title {
  position: absolute;
  left: 16px;
  bottom: 14px;
  color: #ffffff;
  text-shadow: 0 1px 4px rgba(0, 0, 0, 0.45);
}
.notice {
  padding: 10px 14px;
  display: flex;
  align-items: center;
  gap: 8px;
}
.notice-text {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
@media (min-width: 1024px) {
  .banners {
    height: 200px;
  }
}
.search {
  display: flex;
  align-items: center;
  gap: 8px;
  height: 44px;
  padding: 0 12px;
  border-radius: 12px;
  background: #ffffff;
  box-shadow: inset 0 0 0 var(--hair) var(--s6);
  box-sizing: border-box;
}
.search .input {
  flex: 1;
  min-width: 0;
  font-size: var(--fs-m);
}
.iconbtn {
  position: relative;
  width: 44px;
  height: 44px;
  flex: none;
  border-radius: 12px;
  background: #ffffff;
  box-shadow: inset 0 0 0 var(--hair) var(--s6);
  display: flex;
  align-items: center;
  justify-content: center;
}
.bell-dot {
  position: absolute;
  top: 10px;
  right: 11px;
  width: 8px;
  height: 8px;
  border-radius: 4px;
  background: var(--a9);
}
.games {
  display: flex;
  gap: 8px;
  overflow-x: auto;
  margin: 0 calc(-1 * var(--gut));
  padding: 0 var(--gut);
  scrollbar-width: none;
}
.games::-webkit-scrollbar {
  display: none;
}
.hero {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 16px;
}
.quote {
  padding: 16px;
  display: flex;
  flex-direction: column;
  gap: 16px;
}
.seg {
  flex: 1;
  height: 4px;
  border-radius: 2px;
  background: var(--a9);
}
.hero-btn {
  flex: none;
  height: 44px;
  padding: 0 20px;
  border-radius: 10px;
  background: #ffffff;
  color: var(--s12);
  display: flex;
  align-items: center;
}
.shops {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 8px;
}
.biz {
  display: flex;
  gap: 24px;
  box-shadow: inset 0 calc(-1 * var(--hair)) 0 var(--s6);
}
.biz-tab {
  padding: 8px 0 10px;
  font-size: var(--fs-m);
  color: var(--s11);
}
.biz-tab.on {
  color: var(--s12);
  font-weight: 600;
  box-shadow: inset 0 -2px 0 var(--a9);
}
.sort {
  padding: 4px 10px;
  border-radius: 999px;
  color: var(--s11);
  background: #ffffff;
  box-shadow: inset 0 0 0 var(--hair) var(--s6);
}
.sort.on {
  color: #ffffff;
  background: var(--s12);
  box-shadow: none;
}
.market {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 12px;
}
.more {
  align-self: center;
  padding: 8px 20px;
  color: var(--s11);
}
.shop {
  padding: 12px 16px;
  display: grid;
  grid-template-columns: 48px minmax(0, 1fr) auto;
  gap: 12px;
  align-items: center;
}
.go-text {
  display: none;
}
@media (min-width: 768px) {
  .hero {
    grid-template-columns: minmax(0, 3fr) minmax(0, 2fr);
  }
  .quote {
    padding: 24px;
    gap: 20px;
  }
  .shops {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 16px;
  }
  .market {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 16px;
  }
  .shop {
    padding: 16px;
  }
}
@media (min-width: 1024px) {
  .home-head {
    display: none;
  }
  .desk-title {
    display: flex;
  }
  .games {
    flex-wrap: wrap;
    overflow: visible;
    margin: 0;
    padding: 0;
  }
  .shops {
    grid-template-columns: repeat(4, minmax(0, 1fr));
  }
  .market {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }
  .go-text {
    display: inline;
  }
}
@media (min-width: 1680px) {
  .shops {
    grid-template-columns: repeat(6, minmax(0, 1fr));
  }
  .market {
    grid-template-columns: repeat(4, minmax(0, 1fr));
  }
}
</style>
