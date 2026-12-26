<template>
  <AppShell title="账号与安全" back>
    <view class="wrap sec-wrap">
      <view class="surface col">
        <view class="menu press" @tap="toggle('phone')">
          <text class="t14 grow">手机号</text>
          <text class="t14 muted">{{ user?.phone ? maskPhone(user.phone) : '未绑定' }}</text>
          <text class="t14 accent">{{ user?.phone ? '更换' : '绑定' }}</text>
        </view>
        <view v-if="open === 'phone'" class="col form hairline-top">
          <text class="t12 muted">换绑后用新手机号登录，原手机号不能再登录这个账号。</text>
          <view v-if="user?.phone" class="field" style="height: 52px">
            <input v-model="verifyCode" class="input" type="number" maxlength="6" placeholder="原手机号验证码" placeholder-class="placeholder" />
            <text class="t14 press" :class="verifyCountdown ? 'faint' : 'accent b'" @tap="sendVerify">
              {{ verifyCountdown ? verifyCountdown + ' 秒后重发' : '发到 ' + maskPhone(user.phone) }}
            </text>
          </view>
          <view class="field" style="height: 52px">
            <text class="t14 muted" style="flex: none">+86</text>
            <input v-model="newPhone" class="input" type="number" maxlength="11" placeholder="新手机号" placeholder-class="placeholder" />
          </view>
          <view class="field" style="height: 52px">
            <input v-model="code" class="input" type="number" maxlength="6" placeholder="新手机号验证码" placeholder-class="placeholder" />
            <text class="t14 press" :class="countdown || !phoneOk ? 'faint' : 'accent b'" @tap="send">{{ countdown ? countdown + ' 秒后重发' : '获取验证码' }}</text>
          </view>
          <view class="cta press" :class="{ disabled: !phoneFormOk || busy }" @tap="savePhone">{{ busy ? '保存中' : '确认更换' }}</view>
        </view>

        <view class="menu press hairline-top" @tap="toggle('password')">
          <text class="t14 grow">登录密码</text>
          <text class="t14 muted">{{ user?.has_password ? '已设置' : '未设置' }}</text>
          <text class="t14 accent">{{ user?.has_password ? '修改' : '设置' }}</text>
        </view>
        <view v-if="open === 'password'" class="col form hairline-top">
          <text class="t12 muted">设置后可以用手机号和密码登录。保存后所有设备需要重新登录。</text>
          <view v-if="user?.has_password" class="field" style="height: 52px">
            <input v-model="oldPw" class="input" password placeholder="原密码" placeholder-class="placeholder" />
          </view>
          <view class="field" style="height: 52px">
            <input v-model="newPw" class="input" password maxlength="64" placeholder="新密码，至少 8 位" placeholder-class="placeholder" />
          </view>
          <view class="field" style="height: 52px">
            <input v-model="newPw2" class="input" password maxlength="64" placeholder="再输一次新密码" placeholder-class="placeholder" @confirm="savePassword" />
          </view>
          <text v-if="pwHint" class="t12 warn">{{ pwHint }}</text>
          <view class="cta press" :class="{ disabled: !pwOk || busy }" @tap="savePassword">{{ busy ? '保存中' : '保存密码' }}</view>
        </view>
      </view>

      <view class="surface col">
        <view class="menu press" @tap="logoutAll">
          <view class="col grow" style="gap: 2px">
            <text class="t14">退出所有设备</text>
            <text class="t12 muted">手机丢了或在别人设备上登录过时使用</text>
          </view>
          <Icon name="chevron" :size="18" color="#8B8D98" />
        </view>
        <view class="menu press hairline-top" @tap="go('/pages/account/delete')">
          <text class="t14 grow">注销账号</text>
          <Icon name="chevron" :size="18" color="#8B8D98" />
        </view>
      </view>
    </view>
    <CaptchaSheet v-model:show="capShow" :phone="newPhone" purpose="bind_phone" @sent="startCountdown" />
  </AppShell>
</template>

<script setup lang="ts">
import { computed, onUnmounted, ref } from 'vue'
import { onShow } from '@dcloudio/uni-app'
import AppShell from '@/components/AppShell.vue'
import CaptchaSheet from '@/components/CaptchaSheet.vue'
import Icon from '@/components/Icon.vue'
import { api } from '@/api'
import { auth, clearAuth, isLoggedIn, maskPhone, setUser } from '@/utils/auth'
import { toastError } from '@/utils/request'
import { go, goLogin } from '@/utils/nav'

const user = computed(() => auth.user)
const open = ref<'' | 'phone' | 'password'>('')
const busy = ref(false)

const newPhone = ref('')
const code = ref('')
const capShow = ref(false)
const countdown = ref(0)
let timer: ReturnType<typeof setInterval> | undefined
const phoneOk = computed(() => /^1\d{10}$/.test(newPhone.value) && newPhone.value !== user.value?.phone)
// 已经绑定手机号的，先验证原手机号，免得登录被盗用时手机号被换掉
const verifyCode = ref('')
const verifyCountdown = ref(0)
let verifyTimer: ReturnType<typeof setInterval> | undefined
const phoneFormOk = computed(() => phoneOk.value && code.value.length >= 4 && (!user.value?.phone || verifyCode.value.length >= 4))

const oldPw = ref('')
const newPw = ref('')
const newPw2 = ref('')
const pwHint = computed(() => {
  if (newPw.value && newPw.value.length < 8) return '新密码至少 8 位'
  if (newPw2.value && newPw2.value !== newPw.value) return '两次输入的新密码不一样'
  return ''
})
const pwOk = computed(() => newPw.value.length >= 8 && newPw.value === newPw2.value && (!user.value?.has_password || oldPw.value !== ''))

onShow(() => {
  if (!isLoggedIn()) {
    goLogin()
    return
  }
  // 拿最新的手机号和是否设过密码
  api
    .me()
    .then(setUser)
    .catch(() => {})
})
onUnmounted(() => {
  if (timer) clearInterval(timer)
  if (verifyTimer) clearInterval(verifyTimer)
})

function toggle(k: 'phone' | 'password') {
  open.value = open.value === k ? '' : k
}

function send() {
  if (countdown.value || !phoneOk.value) return
  capShow.value = true
}

async function sendVerify() {
  if (verifyCountdown.value) return
  try {
    await api.sendVerify()
    uni.showToast({ title: '验证码已发到原手机号', icon: 'none' })
    verifyCountdown.value = 60
    verifyTimer = setInterval(() => {
      verifyCountdown.value--
      if (verifyCountdown.value <= 0 && verifyTimer) clearInterval(verifyTimer)
    }, 1000)
  } catch (e) {
    toastError(e)
  }
}

function startCountdown() {
  countdown.value = 60
  timer = setInterval(() => {
    countdown.value--
    if (countdown.value <= 0 && timer) clearInterval(timer)
  }, 1000)
}

async function savePhone() {
  if (!phoneFormOk.value || busy.value) return
  busy.value = true
  try {
    setUser(await api.bindPhone(newPhone.value, code.value, verifyCode.value))
    uni.showToast({ title: '手机号已更换', icon: 'none' })
    open.value = ''
    newPhone.value = ''
    code.value = ''
    verifyCode.value = ''
  } catch (e) {
    toastError(e)
  } finally {
    busy.value = false
  }
}

// 改密码后后端会让所有登录失效（包括这台设备），所以直接回到登录页
async function savePassword() {
  if (!pwOk.value || busy.value) return
  busy.value = true
  try {
    await api.changePassword(oldPw.value, newPw.value)
    clearAuth()
    uni.showToast({ title: '密码已保存，请重新登录', icon: 'none' })
    setTimeout(() => uni.reLaunch({ url: '/pages/login/login' }), 800)
  } catch (e) {
    toastError(e)
  } finally {
    busy.value = false
  }
}

function logoutAll() {
  uni.showModal({
    title: '退出所有设备',
    content: '所有登录这个账号的设备（包括这台）都需要重新登录，确定继续？',
    confirmText: '退出',
    confirmColor: '#CC4E00',
    success: async (r) => {
      if (!r.confirm) return
      try {
        await api.logoutAll()
        clearAuth()
        uni.showToast({ title: '已退出所有设备', icon: 'none' })
        setTimeout(() => uni.reLaunch({ url: '/pages/index/index' }), 800)
      } catch (e) {
        toastError(e)
      }
    },
  })
}
</script>

<style lang="scss" scoped>
.sec-wrap {
  gap: 12px;
}
.menu {
  min-height: 56px;
  padding: 0 16px;
  display: flex;
  align-items: center;
  gap: 12px;
}
.form {
  padding: 16px;
  gap: 12px;
}
.warn {
  color: #ce2c31;
}
@media (min-width: 1024px) {
  .sec-wrap {
    max-width: 560px;
  }
}
</style>
