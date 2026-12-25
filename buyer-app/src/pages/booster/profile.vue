<template>
  <AppShell title="陪玩师主页" back nav="me">
    <view class="wrap col" style="gap: 16px">
      <view v-if="loading" class="empty">加载中</view>
      <view v-else-if="!booster" class="empty">你还不是打手</view>
      <template v-else>
        <view class="surface col" style="padding: 16px; gap: 16px">
          <text class="t12 muted">公开后，你会出现在店铺页的“陪玩师”里，买家下陪玩单时可以点名要你；点名单只有你能接。</text>
          <view class="row" style="gap: 16px; align-items: center">
            <view class="face-box press" @tap="pickAvatar">
              <image v-if="avatar" class="face" :src="avatar" mode="aspectFill" />
              <text v-else class="t12 muted">{{ uploading ? '上传中' : '上传头像' }}</text>
            </view>
            <view class="col" style="gap: 4px">
              <text class="tl b">{{ booster.nickname }}</text>
              <text class="t12 muted press accent" @tap="pickAvatar">{{ avatar ? '换一张头像' : '公开前需要先上传头像' }}</text>
            </view>
          </view>
          <view class="col" style="gap: 8px">
            <view class="row between">
              <text class="t14 b">自我介绍</text>
              <text class="t12 faint num">{{ intro.length }}/200</text>
            </view>
            <textarea
              v-model="intro"
              class="note t14"
              maxlength="200"
              placeholder="擅长的英雄和位置、段位、声音风格、常在线的时间"
              placeholder-class="placeholder"
            />
            <text class="t12 faint">不要留手机号、微信、QQ，买家下单后可以在订单消息里和你沟通。</text>
          </view>
          <view class="row between hairline-top" style="padding-top: 16px; gap: 12px">
            <view class="col" style="gap: 2px">
              <text class="t14 b">公开到店铺页</text>
              <text class="t12 muted">关掉后买家看不到你，也不能点名</text>
            </view>
            <switch :checked="listed" color="#1c2024" @change="listed = ($event as any).detail.value" />
          </view>
        </view>
        <view class="cta press" :class="{ disabled: saving || uploading }" @tap="save">{{ saving ? '保存中' : '保存' }}</view>
      </template>
    </view>
  </AppShell>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { onLoad } from '@dcloudio/uni-app'
import AppShell from '@/components/AppShell.vue'
import { api, type Booster } from '@/api'
import { requireLogin } from '@/utils/nav'
import { toastError } from '@/utils/request'
import { chooseImages, uploadImage } from '@/utils/upload'

const loading = ref(true)
const booster = ref<Booster | null>(null)
const avatar = ref('')
const intro = ref('')
const listed = ref(false)
const uploading = ref(false)
const saving = ref(false)

onLoad(async () => {
  if (!requireLogin()) return
  try {
    const b = (await api.myTenants()).booster
    booster.value = b
    if (b) {
      avatar.value = b.avatar_url
      intro.value = b.intro
      listed.value = b.listed || !b.avatar_url // 第一次设置时默认打开公开
    }
  } catch (e) {
    toastError(e)
  } finally {
    loading.value = false
  }
})

async function pickAvatar() {
  if (uploading.value) return
  const [img] = await chooseImages(1)
  if (!img) return
  uploading.value = true
  try {
    avatar.value = await uploadImage(img, 'shop')
  } catch (e) {
    toastError(e)
  } finally {
    uploading.value = false
  }
}

async function save() {
  if (saving.value || uploading.value) return
  if (listed.value && !avatar.value) {
    uni.showToast({ title: '公开前请先上传头像', icon: 'none' })
    return
  }
  saving.value = true
  try {
    booster.value = await api.setProfile({ avatar_url: avatar.value, intro: intro.value.trim(), listed: listed.value })
    uni.showToast({ title: listed.value ? '已公开' : '已保存', icon: 'success' })
    setTimeout(() => uni.navigateBack(), 600)
  } catch (e) {
    toastError(e)
  } finally {
    saving.value = false
  }
}
</script>

<style lang="scss" scoped>
.face-box {
  flex: none;
  width: 72px;
  height: 72px;
  border-radius: 36px;
  background: var(--s3);
  box-shadow: inset 0 0 0 var(--hair) var(--s6);
  display: flex;
  align-items: center;
  justify-content: center;
  overflow: hidden;
}
.face {
  width: 72px;
  height: 72px;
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
