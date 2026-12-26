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
      <view class="pics">
        <view v-for="(p, i) in picked" :key="p.path" class="pic">
          <image :src="p.path" mode="aspectFill" class="pic-img" />
          <view class="pic-del t12" @tap="picked.splice(i, 1)">删除</view>
        </view>
        <view v-if="picked.length < MAX_IMAGES" class="pic add press" @tap="add">
          <text class="tl faint">+</text>
          <text class="t12 faint">晒图（选填）</text>
        </view>
      </view>
      <view class="row" style="gap: 8px">
        <view class="btn grow press" @tap="close">取消</view>
        <view class="btn primary grow press" :class="{ disabled: busy || uploading || !rating }" @tap="submit">
          {{ busy || uploading ? '提交中' : '提交评价' }}
        </view>
      </view>
    </view>
  </view>
</template>

<script setup lang="ts">
import { ref, watch } from 'vue'
import Stars from './Stars.vue'
import { chooseImages, uploadImage, type PickedImage } from '@/utils/upload'
import { toastError } from '@/utils/request'

const LABELS = ['点星星打分', '很差', '较差', '一般', '满意', '非常满意']

const props = defineProps<{ show: boolean; busy?: boolean }>()
const emit = defineEmits<{ close: []; submit: [rating: number, content: string, images: string[]] }>()

const MAX_IMAGES = 4
const rating = ref(0)
const content = ref('')
const picked = ref<PickedImage[]>([])
const uploading = ref(false)

watch(
  () => props.show,
  (v) => {
    if (v) {
      rating.value = 0
      content.value = ''
      picked.value = []
      uploading.value = false
    }
  },
)

function close() {
  if (!props.busy && !uploading.value) emit('close')
}

async function add() {
  picked.value.push(...(await chooseImages(MAX_IMAGES - picked.value.length)))
}

async function submit() {
  if (props.busy || uploading.value) return
  if (!rating.value) {
    uni.showToast({ title: '请先打分', icon: 'none' })
    return
  }
  uploading.value = true
  try {
    const urls: string[] = []
    for (const p of picked.value) urls.push(await uploadImage(p))
    emit('submit', rating.value, content.value.trim(), urls)
  } catch (e) {
    toastError(e)
  } finally {
    uploading.value = false
  }
}
</script>

<style scoped>
.pics {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 8px;
}
.pic {
  position: relative;
  aspect-ratio: 1;
  border-radius: 10px;
  overflow: hidden;
  background: var(--s3);
}
.pic-img {
  width: 100%;
  height: 100%;
}
.pic-del {
  position: absolute;
  right: 0;
  bottom: 0;
  left: 0;
  height: 24px;
  background: rgba(0, 0, 0, 0.5);
  color: #ffffff;
  display: flex;
  align-items: center;
  justify-content: center;
}
.pic.add {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 2px;
  background: var(--s2);
  box-shadow: inset 0 0 0 var(--hair) var(--s6);
}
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
