<template>
  <AppShell title="最近浏览" back nav="me">
    <template #head-right>
      <text v-if="groups.length" class="t14 muted press" @tap="clear">清空</text>
    </template>
    <view class="wrap col" style="gap: 16px">
      <view class="page-title row between">
        <text class="tx b">最近浏览</text>
        <view v-if="groups.length" class="btn small press" @tap="clear">清空</view>
      </view>
      <view v-if="!groups.length" class="empty col" style="align-items: center; gap: 16px">
        <text>还没有浏览过商品</text>
        <view class="btn dark-btn press" @tap="switchTab('/pages/index/index')">去逛逛</view>
      </view>
      <view v-for="g in groups" :key="g.label" class="col" style="gap: 12px">
        <text class="t12 muted">{{ g.label }}</text>
        <ItemCard v-for="v in g.items" :key="v.item.id" :item="v.item" :shop-name="v.shop_name" @open="openItem(v.item, v.shop_slug)" />
      </view>
    </view>
  </AppShell>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { onShow } from '@dcloudio/uni-app'
import AppShell from '@/components/AppShell.vue'
import ItemCard from '@/components/ItemCard.vue'
import { clearHistory, viewHistory, type Viewed } from '@/utils/history'
import { openItem } from '@/utils/actions'
import { switchTab } from '@/utils/nav'

// 最近浏览：按“今天、昨天、更早”分组。价格和状态是浏览时的样子，点进去以店铺当前的为准。
const list = ref<Viewed[]>([])
onShow(() => {
  list.value = viewHistory()
})

const groups = computed(() => {
  const day = (t: number) => new Date(t).setHours(0, 0, 0, 0)
  const today = day(Date.now())
  const out: { label: string; items: Viewed[] }[] = []
  for (const v of list.value) {
    const d = day(v.at)
    const label = d === today ? '今天' : d === today - 86400000 ? '昨天' : '更早'
    const g = out.find((x) => x.label === label)
    if (g) g.items.push(v)
    else out.push({ label, items: [v] })
  }
  return out
})

function clear() {
  uni.showModal({
    title: '清空最近浏览',
    content: '只清空这台设备上的记录。',
    confirmColor: '#CC4E00',
    success: (r) => {
      if (!r.confirm) return
      clearHistory()
      list.value = []
    },
  })
}
</script>
