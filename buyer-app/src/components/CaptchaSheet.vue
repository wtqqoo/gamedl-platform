<template>
  <!-- 发短信前的图形验证码：答对后由后端发短信，emit('sent') -->
  <view v-if="show" class="sheet-mask" @tap="close">
    <view class="sheet" @tap.stop>
      <text class="tl b">输入图中的数字</text>
      <text class="t12 muted">防止有人冒用你的手机号刷短信。看不清可以点图片换一张。</text>
      <view class="row" style="gap: 12px">
        <image v-if="image" :src="image" class="cap-img press" mode="aspectFit" @tap="load" />
        <view v-else class="cap-img" />
        <view class="field grow" style="height: 52px">
          <input v-model="answer" class="input" type="number" maxlength="4" placeholder="4 位数字" placeholder-class="placeholder" :focus="show" @confirm="confirm" />
        </view>
      </view>
      <view class="row" style="gap: 8px">
        <view class="btn grow press" @tap="close">取消</view>
        <view class="btn primary grow press" :class="{ disabled: answer.length !== 4 || busy }" @tap="confirm">
          {{ busy ? '发送中' : '发送验证码' }}
        </view>
      </view>
    </view>
  </view>
</template>

<script setup lang="ts">
import { ref, watch } from 'vue'
import { api, type CodePurpose } from '@/api'
import { toastError } from '@/utils/request'

const props = defineProps<{ show: boolean; phone: string; purpose: CodePurpose }>()
const emit = defineEmits<{ 'update:show': [boolean]; sent: [] }>()

const id = ref('')
const image = ref('')
const answer = ref('')
const busy = ref(false)

async function load() {
  answer.value = ''
  try {
    const c = await api.captcha()
    id.value = c.id
    image.value = c.image
  } catch (e) {
    toastError(e)
  }
}

watch(
  () => props.show,
  (v) => {
    if (!v) return
    image.value = ''
    load()
  },
)

function close() {
  emit('update:show', false)
}

async function confirm() {
  if (answer.value.length !== 4 || busy.value) return
  busy.value = true
  try {
    await api.sendCode(props.phone, `${id.value}:${answer.value}`, props.purpose)
    close()
    uni.showToast({ title: '验证码已发送', icon: 'none' })
    emit('sent')
  } catch (e) {
    // 图形验证码答错就作废了，换一张
    toastError(e)
    load()
  } finally {
    busy.value = false
  }
}
</script>

<style lang="scss" scoped>
.cap-img {
  width: 120px;
  height: 44px;
  flex: none;
  border-radius: 8px;
  overflow: hidden;
  background: var(--s3);
}
</style>
