<template>
  <view v-if="show" class="sheet-mask" @tap="close">
    <view class="sheet" @tap.stop>
      <text class="tl b">{{ title }}</text>
      <text class="t12 muted">{{ desc }}</text>
      <view class="pics">
        <view v-for="(p, i) in picked" :key="p.path" class="pic">
          <image :src="p.path" mode="aspectFill" class="pic-img" />
          <view class="pic-del t12" @tap="picked.splice(i, 1)">删除</view>
        </view>
        <view v-if="picked.length < 9" class="pic add press" @tap="add">
          <text class="tl faint">+</text>
          <text class="t12 faint">{{ minImages ? '添加截图' : '截图（选填）' }}</text>
        </view>
      </view>
      <textarea v-model="note" class="note t14" maxlength="1000" :placeholder="placeholder" placeholder-class="placeholder" />
      <view class="row" style="gap: 8px">
        <view class="btn grow press" @tap="close">取消</view>
        <view class="btn primary grow press" :class="{ disabled: busy }" @tap="submit">{{ busy ? '提交中' : confirmText }}</view>
      </view>
    </view>
  </view>
</template>

<script setup lang="ts">
import { ref, watch } from 'vue'
import { chooseImages, uploadImage, type PickedImage } from '@/utils/upload'
import { toastError } from '@/utils/request'

// minImages：至少要几张截图（打手交付要 1 张，申诉可以不传）；requireNote：说明必填
const props = withDefaults(
  defineProps<{ show: boolean; title: string; desc: string; placeholder: string; confirmText: string; minImages?: number; requireNote?: boolean }>(),
  { minImages: 1, requireNote: false },
)
const emit = defineEmits<{ close: []; submit: [note: string, images: string[]] }>()

const picked = ref<PickedImage[]>([])
const note = ref('')
const busy = ref(false)

watch(
  () => props.show,
  (v) => {
    if (v) {
      picked.value = []
      note.value = ''
      busy.value = false
    }
  },
)

function close() {
  if (!busy.value) emit('close')
}

async function add() {
  picked.value.push(...(await chooseImages(9 - picked.value.length)))
}

async function submit() {
  if (busy.value) return
  if (props.requireNote && !note.value.trim()) {
    uni.showToast({ title: '请说明遇到的问题', icon: 'none' })
    return
  }
  if (picked.value.length < props.minImages) {
    uni.showToast({ title: '至少上传一张游戏截图', icon: 'none' })
    return
  }
  busy.value = true
  try {
    const urls: string[] = []
    for (const p of picked.value) urls.push(await uploadImage(p))
    emit('submit', note.value.trim(), urls)
  } catch (e) {
    toastError(e)
    busy.value = false
  }
}

defineExpose({ done: () => (busy.value = false) })
</script>

<style>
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
