<template>
  <view id="chat" class="surface col" style="padding: 16px; gap: 12px">
    <view class="row between" style="gap: 12px; align-items: baseline">
      <text class="t14 b">消息</text>
      <text class="t12 faint">{{ as === 'buyer' ? '和店铺、' + boosterName + '沟通' : '和买家、店铺沟通' }}</text>
    </view>
    <view v-if="!items.length" class="t14 muted">{{ open ? emptyText : '没有消息' }}</view>
    <view v-for="m in items" :key="m.id" class="bubble-row" :class="{ mine: m.sender_role === as, platform: m.sender_role === 'platform' }">
      <text class="t12 faint">{{ m.sender_role === as ? '我' : whoText(m.sender_role) }} · {{ dateTime(m.created_at) }}</text>
      <view class="bubble col">
        <text v-if="m.content" class="t14" style="white-space: pre-wrap; word-break: break-all">{{ m.content }}</text>
        <view v-if="m.images.length" class="bubble-pics">
          <image v-for="src in m.images" :key="src" :src="src" mode="aspectFill" class="bubble-pic" @tap="preview(m.images, src)" />
        </view>
      </view>
    </view>
    <template v-if="open">
      <view v-if="picked.length" class="row" style="gap: 8px">
        <view v-for="(p, i) in picked" :key="p.path" class="pick">
          <image :src="p.path" mode="aspectFill" class="bubble-pic" />
          <text class="pick-del t12" @tap="picked.splice(i, 1)">×</text>
        </view>
      </view>
      <view class="row" style="gap: 8px">
        <view class="btn small press" :class="{ disabled: picked.length >= 3 }" @tap="pick">图片</view>
        <view class="field grow" style="height: 36px">
          <input v-model="text" class="input" maxlength="500" placeholder="输入消息" placeholder-class="placeholder" confirm-type="send" @confirm="send" />
        </view>
        <view class="btn small dark-btn press" :class="{ disabled: busy }" @tap="send">{{ busy ? '发送中' : '发送' }}</view>
      </view>
      <text class="t12 faint">请在平台内沟通，手机号、微信号、QQ 号会自动隐藏。处理申诉时平台会查看订单消息。</text>
    </template>
  </view>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { api, type ItemKind, type MsgRole, type OrderMessage } from '@/api'
import { CONTACT_HIDDEN, dateTime } from '@/utils/format'
import { toastError } from '@/utils/request'
import { chooseImages, uploadImage, type PickedImage } from '@/utils/upload'

// as：以买家还是打手身份看；kind 决定打手叫“打手”还是“陪玩师”。status 变了会重新拉一次（订单结束后 open 可能变）
const props = defineProps<{ orderId: number; as: MsgRole; kind: ItemKind; status: string }>()

const items = ref<OrderMessage[]>([])
const open = ref(false)
const text = ref('')
const picked = ref<PickedImage[]>([])
const busy = ref(false)
const boosterName = computed(() => (props.kind === 'companion' ? '陪玩师' : '打手'))
const emptyText = computed(() =>
  props.as === 'buyer' ? (props.kind === 'companion' ? '约时间、说游戏 ID 可以在这里留言' : '有问题可以在这里给店铺留言') : '可以在这里和买家约时间、要验证码',
)

function whoText(role: string) {
  if (role === 'platform') return '平台客服'
  return role === 'shop' ? '店铺' : role === 'buyer' ? '买家' : boosterName.value
}

async function refresh() {
  try {
    const last = items.value.length ? items.value[items.value.length - 1].id : 0
    const pg = await api.messages(props.as, props.orderId, last)
    open.value = pg.open
    if (pg.items.length) items.value = [...items.value, ...pg.items.filter((m) => m.id > last)]
  } catch {
    // 轮询失败不打扰，下次再试
  }
}

async function pick() {
  if (picked.value.length >= 3) return
  picked.value.push(...(await chooseImages(3 - picked.value.length)))
}

async function send() {
  if (busy.value) return
  const content = text.value.trim()
  if (!content && !picked.value.length) return
  busy.value = true
  try {
    const urls: string[] = []
    for (const p of picked.value) urls.push(await uploadImage(p))
    const m = await api.sendMessage(props.as, props.orderId, content, urls)
    if (m.content.includes(CONTACT_HIDDEN)) uni.showToast({ title: '联系方式已隐藏，请在平台内沟通', icon: 'none', duration: 2500 })
    text.value = ''
    picked.value = []
    await refresh()
  } catch (e) {
    toastError(e)
  } finally {
    busy.value = false
  }
}

function preview(urls: string[], current: string) {
  uni.previewImage({ urls, current })
}

// 页面打开时每 5 秒拉一次新消息
let timer: ReturnType<typeof setInterval> | undefined
onMounted(() => {
  refresh()
  timer = setInterval(() => {
    if (typeof document === 'undefined' || document.visibilityState !== 'hidden') refresh()
  }, 5000)
})
onUnmounted(() => clearInterval(timer))
watch(() => props.status, refresh)
</script>

<style>
.bubble-row {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 4px;
}
.bubble-row.mine {
  align-items: flex-end;
}
.bubble {
  max-width: 80%;
  gap: 8px;
  padding: 10px 12px;
  border-radius: 12px;
  background: var(--s3);
  color: var(--s12);
}
/* 平台客服介入时的消息，和店铺、打手的区分开 */
.bubble-row.platform .bubble {
  background: #ebf7ee;
  border: 1px solid #b8e0c2;
}
.bubble-row.mine .bubble {
  background: #ffefe3; /* 橙色 a9 的浅底 */
}
.bubble-pics {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}
.bubble-pic {
  width: 72px;
  height: 72px;
  border-radius: 8px;
  background: var(--s4);
}
.pick {
  position: relative;
}
.pick-del {
  position: absolute;
  top: -6px;
  right: -6px;
  width: 18px;
  height: 18px;
  line-height: 18px;
  text-align: center;
  border-radius: 9px;
  background: var(--s12);
  color: #fff;
}
</style>
