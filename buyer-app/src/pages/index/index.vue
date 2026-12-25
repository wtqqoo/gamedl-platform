<template>
  <AppShell tab="home">
    <view class="wrap">
      <!-- 手机和平板的顶栏：搜索和消息 -->
      <view class="home-head">
        <view class="search grow">
          <Icon name="search" :size="18" color="#8B8D98" />
          <input v-model="keyword" class="input" placeholder="搜店铺" placeholder-class="placeholder" confirm-type="search" />
        </view>
        <view class="iconbtn press" @tap="openMessages">
          <Icon name="bell" />
          <view v-if="unread > 0" class="bell-dot" />
        </view>
      </view>

      <view class="desk-title row between">
        <text class="tx b">代练 · 陪玩 · 租号</text>
        <view class="search" style="width: 320px; height: 40px">
          <Icon name="search" :size="18" color="#8B8D98" />
          <input v-model="keyword" class="input" placeholder="搜店铺" placeholder-class="placeholder" />
        </view>
      </view>

      <view v-if="games.length" class="games">
        <view v-for="g in games" :key="g.code" class="pill press" :class="{ on: g.code === gameCode }" @tap="pickGame(g.code)">
          {{ g.name }}
        </view>
      </view>

      <view v-if="game" class="hero">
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

      <view id="shops" class="col" style="gap: 12px">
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
              <text class="t12 muted ellipsis">{{ s.intro || '游戏服务店铺' }}</text>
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
import { computed, ref } from 'vue'
import { onLoad, onShow } from '@dcloudio/uni-app'
import AppShell from '@/components/AppShell.vue'
import Assurance from '@/components/Assurance.vue'
import Icon from '@/components/Icon.vue'
import ShopAvatar from '@/components/ShopAvatar.vue'
import { api, type Game, type Shop } from '@/api'
import { auth } from '@/utils/auth'
import { go, switchTab } from '@/utils/nav'
import { toastError } from '@/utils/request'

const games = ref<Game[]>([])
const gameCode = ref('')
const shops = ref<Shop[]>([])
const loading = ref(true)
const keyword = ref('')
const unread = ref(0)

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
  loading.value = true
  try {
    shops.value = (await api.gameShops(code)).items || []
  } catch (e) {
    shops.value = []
    toastError(e)
  } finally {
    loading.value = false
  }
}

onLoad(async () => {
  try {
    games.value = (await api.games()).items || []
    if (games.value.length) await pickGame(games.value[0].code)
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
  .go-text {
    display: inline;
  }
}
@media (min-width: 1680px) {
  .shops {
    grid-template-columns: repeat(6, minmax(0, 1fr));
  }
}
</style>
