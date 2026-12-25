<template>
  <view class="stars" :style="{ gap: size / 4 + 'px' }">
    <text
      v-for="i in 5"
      :key="i"
      class="star"
      :class="{ on: i <= Math.round(value), press: editable }"
      :style="{ fontSize: size + 'px' }"
      @tap="editable && emit('update:value', i)"
      >★</text
    >
  </view>
</template>

<script setup lang="ts">
// 星级：value 是 0 到 5（可以带小数，四舍五入显示）；editable 时点星星改值
withDefaults(defineProps<{ value: number; size?: number; editable?: boolean }>(), { size: 14, editable: false })
const emit = defineEmits<{ 'update:value': [v: number] }>()
</script>

<style scoped>
.stars {
  display: inline-flex;
  align-items: center;
}
.star {
  line-height: 1;
  color: var(--s6);
}
.star.on {
  color: var(--a9);
}
</style>
