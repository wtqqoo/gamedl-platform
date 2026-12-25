<template>
  <AppShell title="商家入驻" back nav="me">
    <view class="wrap col" style="gap: 16px">
      <view v-if="loading" class="empty">加载中</view>
      <template v-else>
        <!-- 已有申请：审核中 / 已通过 / 没通过 -->
        <view v-if="app && !editing" class="dark state col">
          <text class="tx b">{{ STATE[app.status].title }}</text>
          <text class="t14" style="color: #b0b4ba">{{ stateHint }}</text>
          <view class="row" style="gap: 8px; flex-wrap: wrap">
            <text class="tag">{{ app.shop_name }}</text>
            <text v-for="k in app.kinds" :key="k" class="tag">{{ kindName(k) }}</text>
          </view>
          <text class="t12" style="color: #8b8d98">{{ dateTime(app.created_at) }} 提交</text>
          <view v-if="app.status === 'rejected'" class="btn primary press" style="height: 44px" @tap="edit">修改后重新申请</view>
        </view>

        <template v-if="!app || editing">
          <view class="surface col intro">
            <text class="t14 b">在{{ APP_NAME }}开店</text>
            <text class="t12 muted">平台统一收款，订单完成后货款进你的钱包，可以随时提现。提交后平台一般 1 个工作日内审核，通过后用这个手机号登录商家后台上架商品。</text>
          </view>

          <view class="surface col form">
            <view class="col" style="gap: 8px">
              <text class="t14 b">店铺名称</text>
              <view class="field"><input v-model="form.shop_name" class="input" maxlength="64" placeholder="例如 星耀代练工作室" placeholder-class="placeholder" /></view>
            </view>
            <view class="col" style="gap: 8px">
              <text class="t14 b">联系人</text>
              <view class="field"><input v-model="form.contact_name" class="input" maxlength="32" placeholder="真实姓名，审核时联系你" placeholder-class="placeholder" /></view>
            </view>
            <view class="col" style="gap: 8px">
              <text class="t14 b">主营游戏</text>
              <view class="chips">
                <view v-for="g in games" :key="g.id" class="chip press" :class="{ on: form.game_ids.includes(g.id) }" @tap="toggle(form.game_ids, g.id)">{{ g.name }}</view>
              </view>
            </view>
            <view class="col" style="gap: 8px">
              <text class="t14 b">要做的业务</text>
              <view class="chips">
                <view v-for="k in KINDS" :key="k" class="chip press" :class="{ on: form.kinds.includes(k) }" @tap="toggle(form.kinds, k)">{{ kindName(k) }}</view>
              </view>
            </view>
            <view class="col" style="gap: 8px">
              <text class="t14 b">介绍（选填）</text>
              <textarea v-model="form.intro" class="note t14" maxlength="1000" placeholder="团队规模、擅长的段位和区服、营业时间等" placeholder-class="placeholder" />
            </view>
            <view class="col" style="gap: 8px">
              <text class="t14 b">资质图片（选填）</text>
              <text class="t12 muted">身份证、营业执照或以往的接单记录，最多 6 张，只给平台审核看</text>
              <view class="pics">
                <view v-for="(p, i) in pics" :key="p.path" class="pic">
                  <image :src="p.path" mode="aspectFill" class="pic-img" />
                  <text class="pic-del t12" @tap="pics.splice(i, 1)">删除</text>
                </view>
                <view v-if="pics.length < 6" class="pic add press" @tap="addPics">
                  <text class="tl faint">+</text>
                </view>
              </view>
            </view>
          </view>
          <view class="cta press" :class="{ disabled: busy }" @tap="submit">{{ busy ? '提交中' : '提交申请' }}</view>
        </template>
      </template>
    </view>
  </AppShell>
</template>

<script setup lang="ts">
import { computed, reactive, ref } from 'vue'
import { onShow } from '@dcloudio/uni-app'
import AppShell from '@/components/AppShell.vue'
import { APP_NAME } from '@/config'
import { api, type Game, type ItemKind, type MerchantApplication } from '@/api'
import { dateTime } from '@/utils/format'
import { requireLogin } from '@/utils/nav'
import { toastError } from '@/utils/request'
import { chooseImages, uploadImage, type PickedImage } from '@/utils/upload'

const KINDS: ItemKind[] = ['boost', 'companion', 'rental', 'sale']
// 商家角度的叫法：买家端的“买号”在这里是“卖号”
const kindName = (k: ItemKind) => ({ boost: '代练', companion: '陪玩', rental: '租号', sale: '卖号' })[k]
const STATE = {
  pending: { title: '审核中' },
  approved: { title: '已开通' },
  rejected: { title: '没有通过' },
} as const

const loading = ref(true)
const app = ref<MerchantApplication | null>(null)
const editing = ref(false)
const games = ref<Game[]>([])
const pics = ref<PickedImage[]>([])
const busy = ref(false)
const form = reactive({ shop_name: '', contact_name: '', game_ids: [] as number[], kinds: [] as ItemKind[], intro: '' })

const stateHint = computed(() => {
  const a = app.value
  if (!a) return ''
  if (a.status === 'pending') return '平台正在审核，结果会发到消息通知里。'
  if (a.status === 'approved') return '用这个手机号登录商家后台，就可以上架商品了。店铺已经按申请建好。'
  return '原因：' + a.reject_reason
})

function toggle<T>(list: T[], v: T) {
  const i = list.indexOf(v)
  if (i >= 0) list.splice(i, 1)
  else list.push(v)
}

function edit() {
  const a = app.value
  if (a) Object.assign(form, { shop_name: a.shop_name, contact_name: a.contact_name, game_ids: [...a.game_ids], kinds: [...a.kinds], intro: a.intro })
  editing.value = true
}

async function addPics() {
  pics.value.push(...(await chooseImages(6 - pics.value.length)))
}

async function submit() {
  if (busy.value) return
  if (!form.shop_name.trim() || !form.contact_name.trim()) return uni.showToast({ title: '请填店铺名称和联系人', icon: 'none' })
  if (!form.game_ids.length || !form.kinds.length) return uni.showToast({ title: '请选择主营游戏和业务', icon: 'none' })
  busy.value = true
  try {
    const images: string[] = []
    for (const p of pics.value) images.push(await uploadImage(p))
    app.value = await api.apply({ ...form, images })
    editing.value = false
    pics.value = []
    uni.showToast({ title: '已提交', icon: 'success' })
  } catch (e) {
    toastError(e)
  } finally {
    busy.value = false
  }
}

onShow(async () => {
  if (!requireLogin()) return
  try {
    const [a, g] = await Promise.all([api.myApplication(), api.games()])
    app.value = a
    games.value = g.items || []
  } catch (e) {
    toastError(e)
  } finally {
    loading.value = false
  }
})
</script>

<style scoped>
.state {
  padding: 20px;
  gap: 12px;
}
.tag {
  padding: 2px 8px;
  border-radius: 6px;
  background: rgba(255, 255, 255, 0.12);
  font-size: 12px;
  color: #ffffff;
}
.intro {
  padding: 16px;
  gap: 6px;
}
.form {
  padding: 16px;
  gap: 20px;
}
.chips {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
.note {
  width: 100%;
  height: 96px;
  padding: 10px 12px;
  border-radius: 10px;
  background: var(--s2);
  box-shadow: inset 0 0 0 var(--hair) var(--s6);
  box-sizing: border-box;
}
.pics {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
.pic {
  position: relative;
  width: 80px;
  height: 80px;
  border-radius: 8px;
  overflow: hidden;
  background: var(--s3);
}
.pic.add {
  display: flex;
  align-items: center;
  justify-content: center;
  box-shadow: inset 0 0 0 var(--hair) var(--s6);
}
.pic-img {
  width: 80px;
  height: 80px;
}
.pic-del {
  position: absolute;
  left: 0;
  right: 0;
  bottom: 0;
  text-align: center;
  background: rgba(0, 0, 0, 0.5);
  color: #ffffff;
}
</style>
