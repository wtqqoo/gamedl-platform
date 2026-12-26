<template>
  <AppShell title="注销账号" back>
    <view class="wrap del-wrap">
      <view class="surface col del-card">
        <text class="tl b">注销后</text>
        <view v-for="t in EFFECTS" :key="t" class="row effect">
          <view class="dot" />
          <text class="t14 para">{{ t }}</text>
        </view>
      </view>

      <view v-if="loading" class="surface del-card"><text class="t14 muted">正在检查账号状态</text></view>

      <view v-else-if="blocked" class="surface col del-card">
        <text class="t14 b">暂时不能注销</text>
        <view class="blocked t14">{{ blocked }}</view>
        <!-- 直接去处理挡住注销的订单：作为打手被拦时去接单工作台，否则去我的订单 -->
        <view class="btn press go-orders" @tap="goOrders">{{ asBooster ? '去打手工作台' : '去看我的订单' }}</view>
      </view>

      <view v-else-if="!phone" class="surface col del-card">
        <text class="t14 para">这个账号没有绑定手机号，请联系平台客服注销。</text>
      </view>

      <view v-else class="surface col del-card">
        <text class="t14 muted">验证码会发到 {{ maskPhone(phone) }}</text>
        <view class="field" style="height: 52px">
          <input v-model="code" class="input" type="number" maxlength="6" placeholder="验证码" placeholder-class="placeholder" />
          <text class="t14 press" :class="countdown ? 'faint' : 'accent b'" @tap="send">{{ countdown ? countdown + ' 秒后重发' : '获取验证码' }}</text>
        </view>
        <view class="row agree t12" @tap="understood = !understood">
          <view class="tick" :class="{ on: understood }"><Icon v-if="understood" name="check" :size="12" color="#FFFFFF" :width="2.5" /></view>
          <text class="muted">我已了解注销后账号无法恢复</text>
        </view>
        <view class="cta danger press" :class="{ disabled: !canSubmit || busy }" @tap="submit">{{ busy ? '注销中' : '注销账号' }}</view>
      </view>
    </view>
    <CaptchaSheet v-model:show="capShow" :phone="phone" purpose="delete_account" @sent="startCountdown" />
  </AppShell>
</template>

<script setup lang="ts">
import { computed, onUnmounted, ref } from 'vue'
import { onShow } from '@dcloudio/uni-app'
import AppShell from '@/components/AppShell.vue'
import CaptchaSheet from '@/components/CaptchaSheet.vue'
import Icon from '@/components/Icon.vue'
import { api } from '@/api'
import { auth, clearAuth, isLoggedIn, maskPhone } from '@/utils/auth'
import { toastError } from '@/utils/request'
import { go, goLogin, switchTab } from '@/utils/nav'

const EFFECTS = [
  '账号无法再登录，昵称显示为“已注销用户”，所有设备自动退出。',
  '手机号解除绑定，之后可以用它注册一个全新的账号，但看不到原来的订单。',
  '你留下的游戏账号密码会被删除。订单和付款记录按法律要求保留，不再和你关联。',
  '还有进行中的订单时不能注销，请先完成或退款。',
]

const loading = ref(true)
const blocked = ref('')
const code = ref('')
const understood = ref(false)
const busy = ref(false)
const capShow = ref(false)
const countdown = ref(0)
let timer: ReturnType<typeof setInterval> | undefined

const phone = computed(() => auth.user?.phone || '')
const asBooster = computed(() => blocked.value.includes('作为打手'))
const goOrders = () => (asBooster.value ? go('/pages/booster/index') : switchTab('/pages/orders/list'))
const canSubmit = computed(() => code.value.length >= 4 && understood.value)

onShow(async () => {
  if (!isLoggedIn()) {
    goLogin()
    return
  }
  loading.value = true
  try {
    const r = await api.deletionCheck()
    blocked.value = r.ok ? '' : r.reason || '暂时不能注销'
  } catch (e) {
    toastError(e)
  } finally {
    loading.value = false
  }
})
onUnmounted(() => timer && clearInterval(timer))

function send() {
  if (countdown.value) return
  capShow.value = true
}

function startCountdown() {
  countdown.value = 60
  timer = setInterval(() => {
    countdown.value--
    if (countdown.value <= 0 && timer) clearInterval(timer)
  }, 1000)
}

function submit() {
  if (!canSubmit.value || busy.value) return
  uni.showModal({
    title: '确认注销账号',
    content: '注销后无法恢复，确定继续？',
    confirmText: '注销',
    cancelText: '取消',
    confirmColor: '#CE2C31',
    success: async (r) => {
      if (!r.confirm) return
      busy.value = true
      try {
        await api.deleteAccount(code.value)
        clearAuth()
        uni.showToast({ title: '账号已注销', icon: 'none' })
        setTimeout(() => uni.reLaunch({ url: '/pages/index/index' }), 800)
      } catch (e) {
        toastError(e)
        // 业务状态变了（例如刚好有订单进来）时，重新显示原因
        api
          .deletionCheck()
          .then((c) => (blocked.value = c.ok ? '' : c.reason || ''))
          .catch(() => {})
      } finally {
        busy.value = false
      }
    },
  })
}
</script>

<style lang="scss" scoped>
.del-wrap {
  gap: 12px;
}
.del-card {
  padding: 16px;
  gap: 12px;
}
.effect {
  align-items: flex-start;
  gap: 8px;
}
.dot {
  width: 4px;
  height: 4px;
  margin-top: 10px;
  border-radius: 2px;
  background: var(--s9);
  flex: none;
}
.para {
  line-height: 1.7;
}
.go-orders {
  align-self: flex-start;
}
.blocked {
  padding: 10px 12px;
  border-radius: 10px;
  background: #ffefd6;
  color: var(--a11);
  line-height: 1.6;
}
.agree {
  gap: 0;
}
.tick {
  width: 16px;
  height: 16px;
  margin-right: 6px;
  border-radius: 50%;
  box-sizing: border-box;
  box-shadow: inset 0 0 0 1px var(--s8);
  display: flex;
  align-items: center;
  justify-content: center;
}
.tick.on {
  background: var(--s12);
  box-shadow: none;
}
.cta.danger:not(.disabled) {
  background: #ce2c31;
}
@media (min-width: 1024px) {
  .del-wrap {
    max-width: 560px;
  }
}
</style>
