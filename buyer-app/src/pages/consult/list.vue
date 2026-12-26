<template>
  <AppShell title="店铺咨询" back nav="messages">
    <view class="wrap" style="max-width: 720px">
      <view v-if="loading" class="empty">加载中</view>
      <view v-else-if="!items.length" class="empty">还没有咨询过店铺。在店铺页点“咨询商家”就能问问题</view>
      <view v-else class="surface col">
        <view v-for="(c, i) in items" :key="c.id" class="consult-row press" :class="{ 'hairline-top': i > 0 }" @tap="open(c)">
          <ShopAvatar :shop="{ name: c.shop_name, logo_url: c.shop_logo_url }" :size="40" />
          <view class="col grow" style="gap: 4px; min-width: 0">
            <view class="row between" style="gap: 12px">
              <text class="t14" :class="{ b: c.unread > 0 }">{{ c.shop_name }}</text>
              <text class="t12 faint num" style="flex: none">{{ dateTime(c.last_message_at) }}</text>
            </view>
            <view class="row between" style="gap: 12px">
              <text class="t12 muted ellipsis">{{ c.last_preview }}</text>
              <text v-if="c.unread" class="badge t12">{{ c.unread }}</text>
            </view>
          </view>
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
import { api, type Consult } from '@/api'
import { dateTime } from '@/utils/format'
import { requireLogin } from '@/utils/nav'
import { toastError } from '@/utils/request'

const items = ref<Consult[]>([])
const loading = ref(true)

function open(c: Consult) {
  uni.navigateTo({ url: '/pages/consult/chat?shop_id=' + c.shop_id })
}

onShow(async () => {
  if (!requireLogin()) return
  try {
    items.value = (await api.myConsults()).items
  } catch (e) {
    toastError(e)
  } finally {
    loading.value = false
  }
})
</script>

<style scoped>
.consult-row {
  display: flex;
  gap: 12px;
  align-items: center;
  padding: 14px 16px;
}
.ellipsis {
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
  min-width: 0;
}
.badge {
  flex: none;
  min-width: 18px;
  height: 18px;
  line-height: 18px;
  padding: 0 5px;
  border-radius: 9px;
  text-align: center;
  background: var(--a9);
  color: #fff;
}
</style>
