<template>
  <view class="surface col gallery">
    <view class="row between" style="align-items: baseline">
      <text class="t14 b">{{ title }}</text>
      <text class="t12 muted">共 {{ images.length }} 张，点开看大图</text>
    </view>
    <scroll-view scroll-x class="strip">
      <view class="row" style="gap: 8px">
        <image v-for="(u, i) in images" :key="u" :src="u" mode="aspectFill" class="pic press" @tap="preview(i)" />
      </view>
    </scroll-view>
  </view>
</template>

<script setup lang="ts">
// 商品图片：下单页顶部横向一排，点开全屏翻看。第一张是封面。
const props = withDefaults(defineProps<{ images: string[]; title?: string }>(), { title: '商品图片' })

function preview(i: number) {
  uni.previewImage({ urls: props.images, current: i })
}
</script>

<style lang="scss" scoped>
.gallery {
  padding: 16px;
  gap: 12px;
}
.strip {
  white-space: nowrap;
  width: 100%;
}
.pic {
  flex: none;
  width: 112px;
  height: 112px;
  border-radius: 10px;
  background: var(--s3);
}
</style>
