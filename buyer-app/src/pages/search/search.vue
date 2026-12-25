<template>
  <AppShell nav="home">
    <view class="wrap col" style="gap: 20px">
      <view class="head">
        <view class="iconbtn press" @tap="back"><Icon name="back" /></view>
        <view class="search grow">
          <Icon name="search" :size="18" color="#8B8D98" />
          <input
            v-model="input"
            class="input"
            placeholder="搜游戏、店铺或商品"
            placeholder-class="placeholder"
            confirm-type="search"
            :focus="autofocus"
            @confirm="submit()"
          />
          <text v-if="input" class="clear muted press" @tap="input = ''">×</text>
        </view>
        <view class="go t14 b press" @tap="submit()">搜索</view>
      </view>

      <!-- 还没搜：搜索历史和全部游戏 -->
      <template v-if="!query">
        <view v-if="history.length" class="col" style="gap: 12px">
          <view class="row between">
            <text class="t14 b">搜索历史</text>
            <text class="t12 muted press" @tap="clearHistory">清空</text>
          </view>
          <view class="chips">
            <view v-for="h in history" :key="h" class="chip t14 press" @tap="submit(h)">{{ h }}</view>
          </view>
        </view>
        <view v-if="allGames.length" class="col" style="gap: 12px">
          <text class="t14 b">全部游戏</text>
          <view class="chips">
            <view v-for="g in allGames" :key="g.code" class="chip t14 press" @tap="openGame(g.code)">{{ g.name }}</view>
          </view>
        </view>
      </template>

      <template v-else>
        <view v-if="loading && !result" class="empty">搜索中</view>
        <view v-else-if="result && nothing" class="empty col" style="gap: 8px">
          <text>没有找到和“{{ query }}”相关的游戏、店铺或商品</text>
          <text class="t12 faint">换个词试试，比如游戏名、店铺名或“陪玩”“租号”</text>
        </view>
        <template v-else-if="result">
          <view v-if="result.games.length" class="col" style="gap: 12px">
            <text class="tl b">游戏</text>
            <view class="chips">
              <view v-for="g in result.games" :key="g.code" class="chip game t14 press" @tap="openGame(g.code)">
                <text>{{ g.name }}</text>
                <Icon name="chevron" :size="14" color="#8B8D98" />
              </view>
            </view>
          </view>

          <view v-if="result.shops.length" class="col" style="gap: 12px">
            <view class="row between">
              <text class="tl b">店铺</text>
              <text class="t14 muted">{{ result.shops.length >= 10 ? '前 10 家' : result.shops.length + ' 家' }}</text>
            </view>
            <view class="shops">
              <view v-for="s in result.shops" :key="s.id" class="surface shop press" @tap="openShop(s.slug)">
                <ShopAvatar :shop="s" />
                <view class="col" style="gap: 4px; min-width: 0">
                  <text class="t14 b ellipsis">{{ s.name }}</text>
                  <text v-if="s.rating.count" class="t12 muted ellipsis num">★ {{ s.rating.avg.toFixed(1) }} · {{ s.rating.count }} 条评价</text>
                  <text v-else class="t12 muted ellipsis">{{ s.intro || '游戏服务店铺' }}</text>
                  <text v-if="s.games.length" class="t12 faint ellipsis">{{ s.games.join(' · ') }}</text>
                </view>
                <Icon name="chevron" :size="18" color="#8B8D98" />
              </view>
            </view>
          </view>

          <view class="col" style="gap: 12px">
            <view class="row between" style="gap: 12px; flex-wrap: wrap">
              <text class="tl b">商品</text>
              <view class="row" style="gap: 8px; flex-wrap: wrap">
                <view v-for="k in KINDS" :key="k.key" class="sort t12 press" :class="{ on: kind === k.key }" @tap="pickKind(k.key)">{{ k.label }}</view>
              </view>
            </view>
            <view v-if="loading && !result.items.length" class="empty">搜索中</view>
            <view v-else-if="!result.items.length" class="empty">{{ kind ? `没有相关的${kindLabel}商品` : '没有相关商品' }}</view>
            <view v-else class="market">
              <ItemCard
                v-for="it in result.items"
                :key="it.id"
                :item="it"
                :shop-name="`${it.shop.name} · ${it.game_name}`"
                :rating="it.shop.rating"
                @open="openItem(it, it.shop.slug)"
              />
            </view>
            <view v-if="result.has_more" class="more t14 press" @tap="load(true)">{{ loading ? '加载中' : '加载更多' }}</view>
          </view>
        </template>
      </template>
    </view>
  </AppShell>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { onLoad } from '@dcloudio/uni-app'
import AppShell from '@/components/AppShell.vue'
import Icon from '@/components/Icon.vue'
import ItemCard from '@/components/ItemCard.vue'
import ShopAvatar from '@/components/ShopAvatar.vue'
import { api, type Game, type ItemKind, type SearchResult } from '@/api'
import { openItem } from '@/utils/actions'
import { back, go } from '@/utils/nav'
import { toastError } from '@/utils/request'

// 全站搜索：首页搜索框回车进来。一次搜游戏、店铺和商品，商品可以按业务筛、往下翻页。

const KINDS: { key: '' | ItemKind; label: string }[] = [
  { key: '', label: '全部' },
  { key: 'boost', label: '代练' },
  { key: 'companion', label: '陪玩' },
  { key: 'rental', label: '租号' },
  { key: 'sale', label: '买号' },
]
const HISTORY_KEY = 'search.history'
const MAX_HISTORY = 10

const input = ref('')
const query = ref('')
const kind = ref<'' | ItemKind>('')
const result = ref<SearchResult | null>(null)
const loading = ref(false)
const autofocus = ref(false)
const allGames = ref<Game[]>([])
const history = ref<string[]>(readHistory())
let seq = 0

const kindLabel = computed(() => KINDS.find((k) => k.key === kind.value)?.label || '')
// 第一页什么都没有（没筛业务时）才显示整页的“没找到”
const nothing = computed(() => {
  const r = result.value
  return !!r && !kind.value && !r.games.length && !r.shops.length && !r.items.length
})

function readHistory(): string[] {
  try {
    const v = uni.getStorageSync(HISTORY_KEY)
    return Array.isArray(v) ? v.filter((x) => typeof x === 'string').slice(0, MAX_HISTORY) : []
  } catch {
    return []
  }
}

function remember(q: string) {
  history.value = [q, ...history.value.filter((h) => h !== q)].slice(0, MAX_HISTORY)
  uni.setStorageSync(HISTORY_KEY, history.value)
}

function clearHistory() {
  history.value = []
  uni.removeStorageSync(HISTORY_KEY)
}

async function load(more = false) {
  if (!query.value || (more && loading.value)) return
  const my = ++seq
  loading.value = true
  try {
    const r = await api.search(query.value, kind.value, more && result.value ? result.value.items.length : 0)
    if (my !== seq) return // 已经换了搜索词或筛选，丢掉旧结果
    if (more && result.value) {
      result.value = { ...result.value, items: [...result.value.items, ...r.items], has_more: r.has_more }
    } else {
      result.value = r
    }
  } catch (e) {
    if (my === seq) toastError(e)
  } finally {
    if (my === seq) loading.value = false
  }
}

function submit(q?: string) {
  const v = (q ?? input.value).trim().slice(0, 32)
  if (!v) return uni.showToast({ title: '输入游戏、店铺或商品名', icon: 'none' })
  input.value = v
  if (v !== query.value) {
    query.value = v
    kind.value = ''
    result.value = null
  }
  remember(v)
  load()
}

function pickKind(k: '' | ItemKind) {
  if (kind.value === k) return
  kind.value = k
  if (result.value) result.value = { ...result.value, items: [], has_more: false }
  load()
}

function openGame(code: string) {
  uni.reLaunch({ url: '/pages/index/index?game=' + encodeURIComponent(code) })
}

function openShop(slug: string) {
  go('/pages/shop/shop?slug=' + encodeURIComponent(slug))
}

onLoad((q) => {
  // 有的端会把参数解码好，有的不会；解码失败（本身含 %）就用原文
  let v = String(q?.q || '')
  try {
    v = decodeURIComponent(v)
  } catch {
    /* 用原文 */
  }
  v = v.trim()
  if (v) submit(v)
  else autofocus.value = true
  api
    .games()
    .then((r) => (allGames.value = r.items || []))
    .catch(() => {})
})
</script>

<style lang="scss" scoped>
.head {
  display: flex;
  align-items: center;
  gap: 8px;
  padding-top: var(--status-bar-height);
}
.iconbtn {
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
.clear {
  padding: 0 4px;
  font-size: 20px;
  line-height: 1;
}
.go {
  flex: none;
  height: 44px;
  padding: 0 16px;
  border-radius: 12px;
  background: var(--s12);
  color: #ffffff;
  display: flex;
  align-items: center;
}
.chips {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
.chip {
  max-width: 100%;
  padding: 6px 14px;
  border-radius: 999px;
  background: #ffffff;
  box-shadow: inset 0 0 0 var(--hair) var(--s6);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  box-sizing: border-box;
}
.chip.game {
  display: flex;
  align-items: center;
  gap: 4px;
  font-weight: 600;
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
.shops,
.market {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 8px;
}
.market {
  gap: 12px;
}
.shop {
  padding: 12px 16px;
  display: grid;
  grid-template-columns: 48px minmax(0, 1fr) auto;
  gap: 12px;
  align-items: center;
}
.more {
  align-self: center;
  padding: 8px 20px;
  color: var(--s11);
}
@media (min-width: 768px) {
  .shops,
  .market {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 16px;
  }
}
@media (min-width: 1024px) {
  .head {
    padding-top: 0;
  }
  .head .iconbtn {
    display: none;
  }
  .shops {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }
  .market {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }
}
@media (min-width: 1680px) {
  .market {
    grid-template-columns: repeat(4, minmax(0, 1fr));
  }
}
</style>
