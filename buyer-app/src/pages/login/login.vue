<template>
  <view class="login">
    <view class="login-back press" @tap="leave"><Icon name="back" /></view>
    <view class="login-brand">
      <view class="brand-mark"><Icon name="logo" :size="20" color="#FFFFFF" :width="2" /></view>
      <text class="tx b" style="color: #ffffff">{{ APP_NAME }}</text>
      <text class="t14" style="color: #b0b4ba">代练下单，平台托管资金，验收后才结算</text>
    </view>

    <view class="login-panel">
      <view class="login-box col">
        <text class="tx b">{{ mode === 'sms' ? '手机号登录' : '密码登录' }}</text>
        <text class="t14 muted">{{ mode === 'sms' ? '没注册过的手机号会自动注册' : '用手机号和密码登录' }}</text>

        <view class="col" style="gap: 12px; margin-top: 8px">
          <view class="field" style="height: 52px">
            <text class="t14 muted" style="flex: none">+86</text>
            <input v-model="phone" class="input" type="number" maxlength="11" placeholder="手机号" placeholder-class="placeholder" />
          </view>
          <view v-if="mode === 'sms'" class="field" style="height: 52px">
            <input v-model="code" class="input" type="number" maxlength="6" placeholder="验证码" placeholder-class="placeholder" />
            <text class="t14 press" :class="countdown || !phoneOk ? 'faint' : 'accent b'" @tap="send">{{ countdown ? countdown + ' 秒后重发' : '获取验证码' }}</text>
          </view>
          <view v-else class="field" style="height: 52px">
            <input v-model="password" class="input" password placeholder="密码" placeholder-class="placeholder" @confirm="submit" />
          </view>
        </view>

        <view class="cta press" style="margin-top: 8px" :class="{ disabled: !canSubmit || busy }" @tap="submit">{{ busy ? '登录中' : '登录' }}</view>
        <text class="t14 muted press" style="text-align: center" @tap="mode = mode === 'sms' ? 'password' : 'sms'">
          {{ mode === 'sms' ? '用密码登录' : '用验证码登录' }}
        </text>
        <view class="agree t12" @tap="agreed = !agreed">
          <view class="tick" :class="{ on: agreed }"><Icon v-if="agreed" name="check" :size="12" color="#FFFFFF" :width="2.5" /></view>
          <text class="muted">我已阅读并同意</text>
          <text class="accent press" @tap.stop="go('/pages/legal/legal?doc=terms')">《用户协议》</text>
          <text class="muted">和</text>
          <text class="accent press" @tap.stop="go('/pages/legal/legal?doc=privacy')">《隐私政策》</text>
        </view>
      </view>
    </view>

    <!-- 发短信前的图形验证码 -->
    <view v-if="cap.show" class="sheet-mask" @tap="cap.show = false">
      <view class="sheet" @tap.stop>
        <text class="tl b">输入图中的数字</text>
        <text class="t12 muted">防止有人冒用你的手机号刷短信。看不清可以点图片换一张。</text>
        <view class="row" style="gap: 12px">
          <image v-if="cap.image" :src="cap.image" class="cap-img press" mode="aspectFit" @tap="loadCaptcha" />
          <view v-else class="cap-img" />
          <view class="field grow" style="height: 52px">
            <input v-model="cap.answer" class="input" type="number" maxlength="4" placeholder="4 位数字" placeholder-class="placeholder" :focus="cap.show" @confirm="confirmCaptcha" />
          </view>
        </view>
        <view class="row" style="gap: 8px">
          <view class="btn grow press" @tap="cap.show = false">取消</view>
          <view class="btn primary grow press" :class="{ disabled: cap.answer.length !== 4 || cap.busy }" @tap="confirmCaptcha">
            {{ cap.busy ? '发送中' : '发送验证码' }}
          </view>
        </view>
      </view>
    </view>
  </view>
</template>

<script setup lang="ts">
import { computed, onUnmounted, reactive, ref } from 'vue'
import { onLoad } from '@dcloudio/uni-app'
import Icon from '@/components/Icon.vue'
import { APP_NAME } from '@/config'
import { api } from '@/api'
import { setTokens, setUser } from '@/utils/auth'
import { toastError } from '@/utils/request'
import { go } from '@/utils/nav'

const mode = ref<'sms' | 'password'>('sms')
const phone = ref('')
const code = ref('')
const password = ref('')
const countdown = ref(0)
const busy = ref(false)
// 按个人信息保护的要求，同意勾选框默认不勾选
const agreed = ref(false)
let redirect = ''
let timer: ReturnType<typeof setInterval> | undefined

const phoneOk = computed(() => /^1\d{10}$/.test(phone.value))
const canSubmit = computed(() => phoneOk.value && (mode.value === 'sms' ? code.value.length >= 4 : password.value.length > 0))

onLoad((q) => {
  redirect = q?.redirect ? decodeURIComponent(String(q.redirect)) : ''
})
onUnmounted(() => timer && clearInterval(timer))

// 没勾选同意时先弹窗确认，用户点“同意”后再继续原来的操作
function ensureAgreed(): Promise<boolean> {
  if (agreed.value) return Promise.resolve(true)
  return new Promise((resolve) => {
    uni.showModal({
      title: '请阅读并同意',
      content: '登录前请阅读并同意《用户协议》和《隐私政策》',
      confirmText: '同意',
      cancelText: '不同意',
      confirmColor: '#CC4E00',
      success: (r) => {
        if (r.confirm) agreed.value = true
        resolve(r.confirm)
      },
      fail: () => resolve(false),
    })
  })
}

const cap = reactive({ show: false, id: '', image: '', answer: '', busy: false })

async function loadCaptcha() {
  cap.answer = ''
  try {
    const c = await api.captcha()
    cap.id = c.id
    cap.image = c.image
  } catch (e) {
    toastError(e)
  }
}

async function send() {
  if (countdown.value || !phoneOk.value) return
  if (!(await ensureAgreed())) return
  cap.show = true
  cap.image = ''
  loadCaptcha()
}

async function confirmCaptcha() {
  if (cap.answer.length !== 4 || cap.busy) return
  cap.busy = true
  try {
    await api.sendCode(phone.value, `${cap.id}:${cap.answer}`)
    cap.show = false
    uni.showToast({ title: '验证码已发送', icon: 'none' })
    countdown.value = 60
    timer = setInterval(() => {
      countdown.value--
      if (countdown.value <= 0 && timer) clearInterval(timer)
    }, 1000)
  } catch (e) {
    // 图形验证码答错就作废了，换一张
    toastError(e)
    loadCaptcha()
  } finally {
    cap.busy = false
  }
}

async function submit() {
  if (!canSubmit.value || busy.value) return
  if (!(await ensureAgreed())) return
  busy.value = true
  try {
    const t = mode.value === 'sms' ? await api.smsLogin(phone.value, code.value) : await api.passwordLogin(phone.value, password.value)
    setTokens(t)
    setUser(await api.me())
    done()
  } catch (e) {
    toastError(e)
  } finally {
    busy.value = false
  }
}

// 登录后回到原来的页面：从站内跳来的直接返回（保留填好的表单），直接打开登录页的跳到目标页
function done() {
  if (getCurrentPages().length > 1) uni.navigateBack()
  else uni.reLaunch({ url: redirect || '/pages/index/index' })
}

function leave() {
  if (getCurrentPages().length > 1) uni.navigateBack()
  else uni.reLaunch({ url: '/pages/index/index' })
}
</script>

<style lang="scss" scoped>
.login {
  min-height: 100vh;
  display: flex;
  flex-direction: column;
  background: #ffffff;
  position: relative;
}
.login-back {
  position: absolute;
  top: calc(var(--status-bar-height) + 6px);
  left: 8px;
  z-index: 2;
  width: 44px;
  height: 44px;
  display: flex;
  align-items: center;
  justify-content: center;
}
.login-brand {
  display: none;
}
.brand-mark {
  width: 40px;
  height: 40px;
  border-radius: 10px;
  background: var(--a11);
  display: flex;
  align-items: center;
  justify-content: center;
}
.agree {
  margin-top: 12px;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: center;
  row-gap: 4px;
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
.cap-img {
  width: 120px;
  height: 44px;
  flex: none;
  border-radius: 8px;
  overflow: hidden;
  background: var(--s3);
}
.login-panel {
  flex: 1;
  display: flex;
  justify-content: center;
}
.login-box {
  width: 100%;
  max-width: 400px;
  box-sizing: border-box;
  padding: calc(var(--status-bar-height) + 88px) 24px 32px;
  gap: 8px;
}
@media (min-width: 1024px) {
  .login {
    flex-direction: row;
  }
  .login-back {
    display: none;
  }
  .login-brand {
    flex: 1;
    display: flex;
    flex-direction: column;
    justify-content: center;
    gap: 16px;
    padding: 0 clamp(48px, 8vw, 160px);
    background: var(--s12);
  }
  .login-panel {
    flex: none;
    width: clamp(440px, 36vw, 600px);
    align-items: center;
  }
  .login-box {
    padding: 32px;
  }
}
</style>
