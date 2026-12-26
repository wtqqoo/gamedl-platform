<template>
  <view v-if="show" class="sheet-mask" @tap="close">
    <view class="sheet" @tap.stop>
      <text class="tl b">修改游戏账号</text>
      <text class="t12 muted">密码填错了、改过密码，或打手登录不上时，在这里重新填写。新账号同样加密保存，只有接单打手能看到。</text>
      <view class="field">
        <text class="field-label">账号</text>
        <input v-model="account" class="input" maxlength="128" placeholder="微信号或 QQ 号" placeholder-class="placeholder" />
      </view>
      <view class="field">
        <text class="field-label">密码</text>
        <input v-model="password" class="input" maxlength="128" password placeholder="新的游戏登录密码" placeholder-class="placeholder" />
      </view>
      <view class="field">
        <text class="field-label">备注</text>
        <input v-model="note" class="input" maxlength="200" placeholder="选填，例如需要验证码时先在订单消息里说" placeholder-class="placeholder" />
      </view>
      <view class="row" style="gap: 8px">
        <view class="btn grow press" @tap="close">取消</view>
        <view class="btn primary grow press" :class="{ disabled: busy }" @tap="submit">{{ busy ? '保存中' : '保存' }}</view>
      </view>
    </view>
  </view>
</template>

<script setup lang="ts">
import { ref, watch } from 'vue'
import { api } from '@/api'
import { toastError } from '@/utils/request'

const props = defineProps<{ show: boolean; orderId: number }>()
const emit = defineEmits<{ close: []; saved: [] }>()

const account = ref('')
const password = ref('')
const note = ref('')
const busy = ref(false)

watch(
  () => props.show,
  (v) => {
    if (v) {
      account.value = ''
      password.value = ''
      note.value = ''
      busy.value = false
    }
  },
)

function close() {
  if (!busy.value) emit('close')
}

async function submit() {
  if (busy.value) return
  if (!account.value.trim() || !password.value) {
    uni.showToast({ title: '请填写账号和密码', icon: 'none' })
    return
  }
  busy.value = true
  try {
    await api.updateAccount(props.orderId, { account: account.value.trim(), password: password.value, note: note.value.trim() || undefined })
    uni.showToast({ title: '已更新', icon: 'success' })
    emit('saved')
  } catch (e) {
    toastError(e)
  } finally {
    busy.value = false
  }
}
</script>
