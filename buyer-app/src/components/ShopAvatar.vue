<template>
  <view class="avatar" :style="{ width: size + 'px', height: size + 'px' }">
    <image v-if="shop.logo_url" :src="shop.logo_url" mode="aspectFill" :style="{ width: size + 'px', height: size + 'px' }" />
    <text v-else>{{ shop.name.slice(0, 1) }}</text>
  </view>
</template>

<script setup lang="ts">
withDefaults(defineProps<{ shop: { name: string; logo_url?: string }; size?: number }>(), { size: 48 })
</script>
