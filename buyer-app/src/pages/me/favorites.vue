<template>
  <AppShell title="我的收藏" back nav="me">
    <view class="wrap col" style="gap: 12px">
      <view v-if="loading" class="empty">加载中</view>
      <view v-else-if="!shops.length" class="empty col" style="gap: 12px; align-items: center">
        <text>还没有收藏的店铺</text>
        <text class="t12 faint">在店铺页点“收藏”，下次从这里直接进店</text>
        <view class="btn press" @tap="switchTab('/pages/index/index')">去首页逛逛</view>
      </view>
      <view v-else class="grid">
        <view v-for="s in shops" :key="s.id" class="surface shop press" @tap="go(`/pages/shop/shop?slug=${encodeURIComponent(s.slug)}`)">
          <ShopAvatar :shop="s" />
          <view class="col grow" style="gap: 4px; min-width: 0">
            <text class="t14 b">{{ s.name }}</text>
            <text class="t12 muted intro">{{ s.intro || '游戏服务店铺' }}</text>
          </view>
          <view class="t12 muted press unfav" @tap.stop="unfavorite(s)">取消收藏</view>
        </view>
      </view>
    </view>
  </AppShell>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { onShow } from '@dcloudio/uni-app'
import AppShell from '@/components/AppShell.vue'
import ShopAvatar from '@/components/ShopAvatar.vue'
import { api, type Shop } from '@/api'
import { go, requireLogin, switchTab } from '@/utils/nav'
import { toastError } from '@/utils/request'

const loading = ref(true)
const shops = ref<Shop[]>([])

onShow(async () => {
  if (!requireLogin()) return
  try {
    shops.value = (await api.favorites()).items
  } catch (e) {
    toastError(e)
  } finally {
    loading.value = false
  }
})

async function unfavorite(s: Shop) {
  try {
    await api.setFavorite(s.slug, false)
    shops.value = shops.value.filter((x) => x.id !== s.id)
  } catch (e) {
    toastError(e)
  }
}
</script>

<style lang="scss" scoped>
.grid {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 12px;
}
@media (min-width: 768px) {
  .grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
.shop {
  padding: 16px;
  display: flex;
  align-items: center;
  gap: 12px;
}
.intro {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.unfav {
  flex: none;
  padding: 6px 0 6px 8px;
}
</style>
