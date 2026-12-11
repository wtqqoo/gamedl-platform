<template>
  <!-- 平板和电脑：卡片；手机：一行小字 -->
  <view class="surface assure-card">
    <text class="tl b">交易保障</text>
    <view v-for="a in ITEMS" :key="a.title" class="row" style="gap: 12px; align-items: flex-start">
      <Icon :name="a.icon" :size="18" />
      <view class="col" style="gap: 4px">
        <text class="t14 b">{{ a.title }}</text>
        <text class="t12 muted">{{ a.desc }}</text>
      </view>
    </view>
  </view>
  <view class="assure-line t12 muted">
    <view v-for="a in ITEMS" :key="a.title" class="row" style="gap: 4px">
      <Icon :name="a.icon" :size="16" color="#60646C" />
      <text>{{ a.title }}</text>
    </view>
  </view>
</template>

<script setup lang="ts">
import Icon from './Icon.vue'

const ITEMS = [
  { icon: 'shield', title: '验收后才结算', desc: '钱先付给平台，你确认上分后才给商家' },
  { icon: 'lock', title: '账号加密保存', desc: '只有接单打手能看到，完成后自动删除' },
  { icon: 'clock', title: '超时自动退款', desc: '24 小时无人接单，全额退回' },
]
</script>

<style>
.assure-card {
  display: none;
  padding: 24px;
  flex-direction: column;
  gap: 16px;
}
.assure-line {
  display: flex;
  justify-content: space-between;
  padding: 0 4px;
}
@media (min-width: 768px) {
  .assure-card {
    display: flex;
  }
  .assure-line {
    display: none;
  }
}
</style>
