<template>
  <view v-if="show" class="sheet-mask" @tap="close">
    <view class="sheet" @tap.stop>
      <text class="tl b">申请延长完成时间</text>
      <text class="t12 muted">买家同意后截止时间往后延，拒绝就维持原样。原因会写进订单记录，买家能看到。</text>
      <view class="row" style="gap: 8px; flex-wrap: wrap">
        <view v-for="h in HOURS" :key="h" class="pill press" :class="{ on: hours === h }" @tap="hours = h">{{ h }} 小时</view>
      </view>
      <textarea v-model="reason" class="note t14" maxlength="100" placeholder="延期原因，例如：最近对手太强，掉了两颗星，需要多打一天" placeholder-class="placeholder" />
      <view class="row" style="gap: 8px">
        <view class="btn grow press" @tap="close">取消</view>
        <view class="btn primary grow press" :class="{ disabled: busy }" @tap="submit">{{ busy ? '提交中' : '提交申请' }}</view>
      </view>
    </view>
  </view>
</template>

<script setup lang="ts">
import { ref, watch } from 'vue'
import { api } from '@/api'
import { toastError } from '@/utils/request'

const HOURS = [2, 6, 12, 24, 48, 72]
const props = defineProps<{ show: boolean; orderId: number }>()
const emit = defineEmits<{ close: []; done: [] }>()

const hours = ref(12)
const reason = ref('')
const busy = ref(false)

watch(
  () => props.show,
  (v) => {
    if (v) {
      hours.value = 12
      reason.value = ''
      busy.value = false
    }
  },
)

function close() {
  if (!busy.value) emit('close')
}

async function submit() {
  if (busy.value) return
  if (!reason.value.trim()) {
    uni.showToast({ title: '请写延期原因', icon: 'none' })
    return
  }
  busy.value = true
  try {
    await api.requestExtend(props.orderId, hours.value, reason.value.trim())
    uni.showToast({ title: '已提交，等买家同意', icon: 'none' })
    emit('done')
  } catch (e) {
    toastError(e)
  } finally {
    busy.value = false
  }
}
</script>

<style>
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
