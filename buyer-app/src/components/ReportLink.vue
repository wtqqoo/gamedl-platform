<template>
  <text class="t12 faint press report-link" @tap.stop="open">{{ text }}</text>
  <view v-if="show" class="sheet-mask" @tap.stop="close">
    <view class="sheet" @tap.stop>
      <text class="tl b">举报</text>
      <text class="t12 muted ellipsis">{{ title }}</text>
      <view class="reasons">
        <view v-for="r in REASONS" :key="r.key" class="chip press" :class="{ on: reason === r.key }" @tap="reason = r.key">{{ r.text }}</view>
      </view>
      <textarea v-model="detail" class="note t14" maxlength="500" placeholder="具体情况（选填，选“其他”时必填）" placeholder-class="placeholder" />
      <view class="pics">
        <view v-for="(p, i) in picked" :key="p.path" class="pic">
          <image :src="p.path" mode="aspectFill" class="pic-img" />
          <view class="pic-del t12" @tap="picked.splice(i, 1)">删除</view>
        </view>
        <view v-if="picked.length < 3" class="pic add press" @tap="add">
          <text class="tl faint">+</text>
          <text class="t12 faint">截图（选填）</text>
        </view>
      </view>
      <text class="t12 faint">平台核实后会通知你处理结果，恶意举报可能被限制使用。</text>
      <view class="row" style="gap: 8px">
        <view class="btn grow press" @tap="close">取消</view>
        <view class="btn primary grow press" :class="{ disabled: busy || !reason }" @tap="submit">{{ busy ? '提交中' : '提交举报' }}</view>
      </view>
    </view>
  </view>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { api, type ReportReason, type ReportTarget } from '@/api'
import { requireLogin } from '@/utils/nav'
import { toastError } from '@/utils/request'
import { chooseImages, uploadImage, type PickedImage } from '@/utils/upload'

// 举报入口：一行小字，点开是举报面板。用在店铺页、评价和商品下单页。
const props = withDefaults(defineProps<{ type: ReportTarget; id: number; title: string; text?: string }>(), { text: '举报' })

const REASONS: { key: ReportReason; text: string }[] = [
  { key: 'off_platform', text: '引导私下交易' },
  { key: 'fake', text: '虚假宣传或货不对板' },
  { key: 'abuse', text: '辱骂、骚扰或歧视' },
  { key: 'illegal', text: '违法违规内容' },
  { key: 'other', text: '其他' },
]

const show = ref(false)
const reason = ref<ReportReason | ''>('')
const detail = ref('')
const picked = ref<PickedImage[]>([])
const busy = ref(false)

function open() {
  if (!requireLogin()) return
  reason.value = ''
  detail.value = ''
  picked.value = []
  show.value = true
}
function close() {
  if (!busy.value) show.value = false
}
async function add() {
  picked.value.push(...(await chooseImages(3 - picked.value.length)))
}
async function submit() {
  if (busy.value || !reason.value) return
  if (reason.value === 'other' && !detail.value.trim()) {
    uni.showToast({ title: '请写一下具体情况', icon: 'none' })
    return
  }
  busy.value = true
  try {
    const images: string[] = []
    for (const p of picked.value) images.push(await uploadImage(p))
    await api.report({ target_type: props.type, target_id: props.id, reason: reason.value, detail: detail.value.trim(), images })
    show.value = false
    uni.showToast({ title: '已提交，平台会尽快核实', icon: 'none' })
  } catch (e) {
    toastError(e)
  } finally {
    busy.value = false
  }
}
</script>

<style scoped>
.report-link {
  text-decoration: underline;
}
.reasons {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
.note {
  width: 100%;
  height: 80px;
  box-sizing: border-box;
  padding: 12px;
  border-radius: 10px;
  background: var(--s2);
  box-shadow: inset 0 0 0 var(--hair) var(--s6);
}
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
.ellipsis {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>
