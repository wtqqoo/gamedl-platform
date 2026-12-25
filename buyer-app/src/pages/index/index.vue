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

      <view v-if="games.length" class="games">
        <view v-for="g in games" :key="g.code" class="pill press" :class="{ on: g.code === gameCode }" @tap="pickGame(g.code)">
          {{ g.name }}
        </view>
      </view>

      <view v-if="game" class="biz">
        <view v-for="b in BIZ" :key="b.key" class="biz-tab press" :class="{ on: biz === b.key }" @tap="pickBiz(b.key)">{{ b.label }}</view>
      </view>

      <view v-if="game && biz !== 'boost'" class="col" style="gap: 12px">
        <!-- 陪玩：先列各店公开主页的陪玩师，点人直接进下单页并选好 Ta -->
        <view v-if="biz === 'companion' && !keyword.trim() && companions.length" class="col" style="gap: 12px; margin-bottom: 12px">
          <view class="row between" style="padding: 0 4px">
            <text class="tl b">{{ game.name }}陪玩师</text>
            <text v-if="companionsMore || companions.length > COMPANION_PREVIEW" class="t14 muted press" @tap="showAllCompanions = !showAllCompanions">
              {{ showAllCompanions ? '收起' : '查看全部' }}
            </text>
          </view>
          <view class="companions">
            <CompanionCard
              v-for="c in shownCompanions"
              :key="c.id"
              :c="c"
              :sub="`${c.item.shop.name} · ¥${yuan(c.item.hour_price_cents)}/小时`"
              action="点 Ta ›"
              @pick="pickCompanion(c)"
            />
          </view>
          <view v-if="showAllCompanions && companionsMore" class="more t14 press" @tap="loadCompanions(true)">加载更多陪玩师</view>
        </view>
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
import CompanionCard from '@/components/CompanionCard.vue'
import ShopAvatar from '@/components/ShopAvatar.vue'
import { api, type CompanionListing, type Game, type MarketItem, type ReviewSummary, type Shop } from '@/api'
import { yuan } from '@/utils/format'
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
  if (b === 'companion') loadCompanions()
}

function pickSort(key: string) {
  sort.value = key
  loadItems()
}

// 跨店铺的陪玩师：首页先露几位，“查看全部”展开并可以往下翻
const COMPANION_PREVIEW = 4
const companions = ref<CompanionListing[]>([])
const companionsMore = ref(false)
const showAllCompanions = ref(false)
let companionSeq = 0
const shownCompanions = computed(() => (showAllCompanions.value ? companions.value : companions.value.slice(0, COMPANION_PREVIEW)))

async function loadCompanions(more = false) {
  const code = gameCode.value
  if (!code) return
  const seq = ++companionSeq
  if (!more) {
    companions.value = []
    companionsMore.value = false
    showAllCompanions.value = false
  }
  try {
    const r = await api.gameCompanions(code, '', more ? companions.value.length : 0)
    if (seq !== companionSeq) return
    companions.value = more ? [...companions.value, ...r.items] : r.items
    companionsMore.value = r.has_more
  } catch {
    // 陪玩师只是个入口，取不到不影响下面的商品列表
  }
}

function pickCompanion(c: CompanionListing) {
  go(`/pages/order/companion?slug=${encodeURIComponent(c.item.shop.slug)}&item=${c.item.id}&booster=${c.id}`)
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
  if (biz.value === 'companion') loadCompanions()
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

onLoad(async (q) => {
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
@media (min-width: 1024px) {
  .companions {
    grid-template-columns: repeat(4, minmax(0, 1fr));
  }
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
