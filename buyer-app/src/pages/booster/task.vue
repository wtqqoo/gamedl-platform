<template>
  <AppShell :title="companion ? '陪玩任务' : '代练任务'" :sub="o ? o.game_name : ''" back nav="me">
    <view class="wrap">
      <view class="crumb t14 muted">
        <text class="press" @tap="back()">打手工作台</text>
        <text>/</text>
        <text style="color: var(--s12)">{{ o ? `${o.game_name} ${orderSpec(o)}` : '' }}</text>
      </view>

      <view v-if="loading" class="empty">加载中</view>
      <view v-else-if="!o" class="empty">任务不存在</view>
      <view v-else class="tcols">
        <view class="col" style="gap: 16px; min-width: 0">
          <view class="dark status">
            <view class="row between" style="gap: 12px">
              <text class="tx b">{{ o.overdue ? '已超时' : statusText(o) }}</text>
              <text class="t14" style="color: #b0b4ba">{{ o.game_name }}{{ o.server ? '，' + o.server : '' }}</text>
            </view>
            <view v-if="companion" class="row" style="gap: 12px">
              <text class="tl b">陪玩 {{ o.steps }} 小时</text>
            </view>
            <view v-else class="row" style="gap: 12px">
              <text class="tl b">{{ o.from_rank }}</text>
              <Icon name="arrow" color="#B0B4BA" />
              <text class="tl b">{{ o.to_rank }}</text>
              <text class="t12" style="color: #b0b4ba">{{ o.steps }} 段</text>
            </view>
            <text class="t14" :style="{ color: o.overdue ? 'var(--a9)' : '#B0B4BA' }">{{ hint }}</text>
          </view>

          <view v-if="companion" class="surface col" style="padding: 16px; gap: 8px">
            <text class="t14 b">联系买家</text>
            <text class="t14">{{ o.buyer_note }}</text>
            <text class="t12 muted">按备注加好友约时间，开黑时点“开始陪玩”，陪完点“结束陪玩”。</text>
          </view>
          <view v-else-if="o.has_account || o.buyer_note" class="surface col" style="padding: 16px; gap: 12px">
            <view class="row between" style="gap: 12px; align-items: baseline">
              <text class="t14 b">买家账号</text>
              <text class="t12 muted">每次查看都会记录</text>
            </view>
            <template v-if="o.has_account">
              <view v-if="cred" class="col" style="gap: 8px">
                <view class="field">
                  <text class="field-label">账号</text>
                  <text class="grow num" style="user-select: all">{{ cred.account }}</text>
                  <text class="t14 accent press" @tap="copy(cred.account)">复制</text>
                </view>
                <view class="field">
                  <text class="field-label">密码</text>
                  <text class="grow num" style="user-select: all">{{ cred.password }}</text>
                  <text class="t14 accent press" @tap="copy(cred.password)">复制</text>
                </view>
                <text v-if="cred.note" class="t12 muted">{{ cred.note }}</text>
              </view>
              <view v-else-if="o.status === 'in_progress'" class="btn dark-btn press" style="height: 44px" @tap="showCredential">查看账号密码</view>
              <text v-else class="t12 muted">只有代练中可以查看账号，订单结束后账号会被删除。</text>
            </template>
            <text v-else class="t12 muted">买家没有提供账号，请按备注或在下面的消息里联系买家。</text>
            <text v-if="o.buyer_note" class="t14">备注：{{ o.buyer_note }}</text>
          </view>

          <OrderChat :order-id="o.id" as="booster" :kind="o.kind" :status="o.status" />
          <Timeline :events="o.events || []" viewer="booster" />
        </view>

        <view class="col tside" style="gap: 16px">
          <view class="surface col" style="padding: 16px; gap: 10px">
            <text class="t14 b" style="margin-bottom: 2px">任务信息</text>
            <view v-for="r in info" :key="r[0]" class="row between t14" style="gap: 16px">
              <text class="muted">{{ r[0] }}</text>
              <text class="num" style="text-align: right">{{ r[1] }}</text>
            </view>
            <view v-if="canRelease" class="row between t14 release" style="gap: 12px">
              <text class="muted">接了打不了？</text>
              <text class="accent press" @tap="release">退单</text>
            </view>
          </view>
          <view v-if="actions.length" class="desk-actions col" style="gap: 8px">
            <view v-for="a in actions" :key="a.key" class="btn press" :class="{ primary: a.primary }" style="height: 48px" @tap="run(a.key)">
              {{ a.text }}
            </view>
          </view>
        </view>
      </view>
    </view>

    <EvidenceSheet
      :show="!!sheet"
      :title="sheetText.title"
      :desc="sheetText.desc"
      :placeholder="sheetText.placeholder"
      :confirm-text="sheetText.confirm"
      :min-images="companion && sheet === 'deliver' ? 0 : 1"
      @close="sheet = ''"
      @submit="submitEvidence"
    />

    <template v-if="actions.length" #bar>
      <view v-for="a in actions" :key="a.key" class="btn grow press" :class="{ primary: a.primary }" style="height: 48px" @tap="run(a.key)">
        {{ a.text }}
      </view>
    </template>
  </AppShell>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { onLoad, onShow } from '@dcloudio/uni-app'
import AppShell from '@/components/AppShell.vue'
import EvidenceSheet from '@/components/EvidenceSheet.vue'
import Icon from '@/components/Icon.vue'
import OrderChat from '@/components/OrderChat.vue'
import Timeline from '@/components/Timeline.vue'
import { api, type BoostOrderDetail, type Credential } from '@/api'
import { dateTime, orderSpec, remain, statusText } from '@/utils/format'
import { back } from '@/utils/nav'
import { toastError } from '@/utils/request'

const id = ref(0)
const o = ref<BoostOrderDetail | null>(null)
const cred = ref<Credential | null>(null)
const loading = ref(true)
const sheet = ref<'' | 'progress' | 'deliver'>('')
const companion = computed(() => o.value?.kind === 'companion')

type Action = 'progress' | 'deliver' | 'start'
// 代练：上报进度、提交验收。陪玩：先开始陪玩，开始后才能结束陪玩
const actions = computed<{ key: Action; text: string; primary: boolean }[]>(() => {
  const v = o.value
  if (!v || v.status !== 'in_progress') return []
  if (v.kind === 'companion') {
    return v.started_at ? [{ key: 'deliver', text: '结束陪玩', primary: true }] : [{ key: 'start', text: '开始陪玩', primary: true }]
  }
  return [
    { key: 'progress', text: '上报进度', primary: false },
    { key: 'deliver', text: '提交验收', primary: true },
  ]
})

const sheetText = computed(() => {
  if (sheet.value === 'deliver' && companion.value)
    return {
      title: '结束陪玩',
      desc: '可以附上战绩截图。买家确认后订单完成；买家 24 小时不处理会自动完成。',
      placeholder: '例如：陪了 2 小时，5 胜 2 负',
      confirm: '结束陪玩',
    }
  if (sheet.value === 'deliver')
    return {
      title: '提交验收',
      desc: '上传打完后的段位截图，买家确认后订单完成；买家 72 小时不处理会自动完成。',
      placeholder: '例如：已上星耀，请上号查看',
      confirm: '提交验收',
    }
  return { title: '上报进度', desc: '上传当前段位截图，买家能在订单里看到进度。', placeholder: '例如：已打到铂金，继续冲钻石', confirm: '上报' }
})

function run(key: Action) {
  if (key !== 'start') return openSheet(key)
  uni.showModal({
    title: '开始陪玩',
    content: '确认已和买家进入游戏？开始时间会记录在订单里。',
    success: async (r) => {
      if (!r.confirm) return
      try {
        await api.start(id.value)
        uni.showToast({ title: '已开始', icon: 'success' })
        load()
      } catch (e) {
        toastError(e)
      }
    },
  })
}

// 退单：订单回到抢单池。点名单、已开始的陪玩单不能退（后端也会拦）
const canRelease = computed(() => {
  const v = o.value
  return !!v && v.status === 'in_progress' && (v.kind === 'boost' || v.kind === 'companion') && !v.designated_booster_id && !v.started_at
})

function release() {
  uni.showModal({
    title: '退单',
    content: '',
    editable: true,
    placeholderText: '退单原因（必填），买家和店铺会看到',
    confirmText: '确认退单',
    success: async (r) => {
      if (!r.confirm) return
      const reason = (r.content || '').trim()
      if (!reason) return uni.showToast({ title: '请写退单原因', icon: 'none' })
      try {
        await api.release(id.value, reason)
        uni.showToast({ title: '已退单', icon: 'success' })
        setTimeout(() => uni.redirectTo({ url: '/pages/booster/index' }), 600)
      } catch (e) {
        toastError(e)
      }
    },
  })
}

const hint = computed(() => {
  const v = o.value
  if (!v) return ''
  if (v.status === 'in_progress' && v.kind === 'companion' && !v.overdue) {
    return v.started_at ? `${dateTime(v.started_at)} 开始，陪满 ${v.steps} 小时后点结束` : `请在 ${dateTime(v.deadline_at)} 前约好时间陪完`
  }
  if (v.status === 'in_progress') return v.overdue ? '已超过承诺时间，买家可以申请平台介入，请尽快完成' : `剩 ${remain(v.deadline_at)}，截止 ${dateTime(v.deadline_at)}`
  if (v.status === 'delivered' && v.kind === 'companion') return `已结束陪玩，${v.auto_accept_at ? remain(v.auto_accept_at) + '后自动确认' : '等买家确认'}`
  if (v.status === 'delivered') return `已提交验收，${v.auto_accept_at ? remain(v.auto_accept_at) + '后自动确认' : '等买家确认'}`
  if (v.status === 'completed') return '订单已完成'
  if (v.status === 'disputed') return '买家申请了平台介入，等平台处理'
  return ''
})

const info = computed(() => {
  const v = o.value
  if (!v) return []
  const rows: [string, string][] = [['店铺', v.shop_name]]
  if (v.kind === 'companion') rows.push(['时长', `${v.steps} 小时`])
  else rows.push(['承诺时长', `${v.promised_hours} 小时`])
  if (v.accepted_at) rows.push(['接单时间', dateTime(v.accepted_at)])
  if (v.started_at) rows.push(['开始陪玩', dateTime(v.started_at)])
  if (v.deadline_at) rows.push(['截止时间', dateTime(v.deadline_at)])
  if (v.delivered_at) rows.push([v.kind === 'companion' ? '结束陪玩' : '提交验收', dateTime(v.delivered_at)])
  if (v.finished_at) rows.push(['结束时间', dateTime(v.finished_at)])
  return rows
})

async function load() {
  try {
    o.value = await api.task(id.value)
  } catch (e) {
    toastError(e)
  } finally {
    loading.value = false
  }
}

onLoad((q) => {
  id.value = Number(q?.id || 0)
})
onShow(load)

async function showCredential() {
  try {
    cred.value = await api.credential(id.value)
  } catch (e) {
    toastError(e)
  }
}

function copy(text: string) {
  uni.setClipboardData({ data: text })
}

function openSheet(kind: 'progress' | 'deliver') {
  sheet.value = kind
}

async function submitEvidence(note: string, images: string[]) {
  const kind = sheet.value
  try {
    if (kind === 'deliver') await api.deliver(id.value, note, images)
    else await api.progress(id.value, note, images)
    sheet.value = ''
    uni.showToast({ title: kind === 'deliver' ? (companion.value ? '已结束陪玩' : '已提交验收') : '进度已上报', icon: 'success' })
    if (kind === 'deliver') cred.value = null
    load()
  } catch (e) {
    toastError(e)
    sheet.value = ''
  }
}
</script>

<style lang="scss" scoped>
.crumb {
  display: none;
  gap: 8px;
  align-items: center;
}
.tcols {
  display: flex;
  flex-direction: column;
  gap: 16px;
}
.status {
  padding: 20px;
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.desk-actions {
  display: none;
}
.release {
  margin-top: 4px;
  padding-top: 10px;
  border-top: 1px solid var(--s4);
}
@media (min-width: 1024px) {
  .crumb {
    display: flex;
  }
  .tcols {
    display: grid;
    grid-template-columns: minmax(0, 1fr) clamp(320px, 26vw, 420px);
    gap: 24px;
    align-items: start;
  }
  .tside {
    position: sticky;
    top: 88px;
  }
  .desk-actions {
    display: flex;
  }
}
</style>
