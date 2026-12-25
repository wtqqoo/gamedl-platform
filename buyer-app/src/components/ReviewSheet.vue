<template>
  <view v-if="show" class="sheet-mask" @tap="close">
    <view class="sheet" @tap.stop>
      <text class="tl b">评价这笔订单</text>
      <text class="t12 muted">评价会公开显示在店铺页，名字会打码。只能评一次，提交后不能修改。</text>
      <view class="row" style="gap: 12px; align-items: center">
        <Stars v-model:value="rating" :size="32" editable />
        <text class="t14" :class="rating ? '' : 'faint'">{{ LABELS[rating] }}</text>
      </view>
      <textarea v-model="content" class="note t14" maxlength="500" placeholder="说说这次的体验（选填）" placeholder-class="placeholder" />
      <view class="row" style="gap: 8px">
        <view class="btn grow press" @tap="close">取消</view>
        <view class="btn primary grow press" :class="{ disabled: busy || !rating }" @tap="submit">{{ busy ? '提交中' : '提交评价' }}</view>
      </view>
    </view>
  </view>
</template>

<script setup lang="ts">
import { ref, watch } from 'vue'
import Stars from './Stars.vue'

const LABELS = ['点星星打分', '很差', '较差', '一般', '满意', '非常满意']

const props = defineProps<{ show: boolean; busy?: boolean }>()
const emit = defineEmits<{ close: []; submit: [rating: number, content: string] }>()

const rating = ref(0)
const content = ref('')

watch(
  () => props.show,
  (v) => {
    if (v) {
      rating.value = 0
      content.value = ''
    }
  },
)

function close() {
  if (!props.busy) emit('close')
}

function submit() {
  if (props.busy) return
  if (!rating.value) {
    uni.showToast({ title: '请先打分', icon: 'none' })
    return
  }
  emit('submit', rating.value, content.value.trim())
}
</script>

<style scoped>
.note {
  width: 100%;
  height: 96px;
  box-sizing: border-box;
  padding: 12px;
  border-radius: 10px;
  background: var(--s2);
  box-shadow: inset 0 0 0 var(--hair) var(--s6);
}
</style>
