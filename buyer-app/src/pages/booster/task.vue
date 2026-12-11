<template>
  <AppShell title="代练任务" :sub="o ? o.game_name : ''" back nav="me">
    <view class="wrap">
      <view class="crumb t14 muted">
        <text class="press" @tap="back()">打手工作台</text>
        <text>/</text>
        <text style="color: var(--s12)">{{ o ? `${o.game_name} ${o.from_rank}到${o.to_rank}` : '' }}</text>
      </view>

      <view v-if="loading" class="empty">加载中</view>
      <view v-else-if="!o" class="empty">任务不存在</view>
      <view v-else class="tcols">
        <view class="col" style="gap: 16px; min-width: 0">
          <view class="dark status">
            <view class="row between" style="gap: 12px">
              <text class="tx b">{{ o.overdue ? '已超时' : STATUS_TEXT[o.status] }}</text>
              <text class="t14" style="color: #b0b4ba">{{ o.game_name }}{{ o.server ? '，' + o.server : '' }}</text>
            </view>
            <view class="row" style="gap: 12px">
              <text class="tl b">{{ o.from_rank }}</text>
              <Icon name="arrow" color="#B0B4BA" />
              <text class="tl b">{{ o.to_rank }}</text>
              <text class="t12" style="color: #b0b4ba">{{ o.steps }} 段</text>
            </view>
            <text class="t14" :style="{ color: o.overdue ? 'var(--a9)' : '#B0B4BA' }">{{ hint }}</text>
          </view>

          <view v-if="o.has_account || o.buyer_note" class="surface col" style="padding: 16px; gap: 12px">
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
            <text v-else class="t12 muted">买家没有提供账号，请按备注联系买家。</text>
            <text v-if="o.buyer_note" class="t14">备注：{{ o.buyer_note }}</text>
          </view>

          <Timeline :events="o.events || []" viewer="booster" />
        </view>

        <view class="col tside" style="gap: 16px">
          <view class="surface col" style="padding: 16px; gap: 10px">
            <text class="t14 b" style="margin-bottom: 2px">任务信息</text>
            <view v-for="r in info" :key="r[0]" class="row between t14" style="gap: 16px">
              <text class="muted">{{ r[0] }}</text>
              <text class="num" style="text-align: right">{{ r[1] }}</text>
            </view>
          </view>
          <view v-if="o.status === 'in_progress'" class="desk-actions col" style="gap: 8px">
            <view class="btn press" style="height: 48px" @tap="openSheet('progress')">上报进度</view>
            <view class="btn primary press" style="height: 48px" @tap="openSheet('deliver')">提交验收</view>
          </view>
        </view>
      </view>
    </view>

    <EvidenceSheet
      :show="!!sheet"
      :title="sheet === 'deliver' ? '提交验收' : '上报进度'"
      :desc="sheet === 'deliver' ? '上传打完后的段位截图，买家确认后订单完成；买家 72 小时不处理会自动完成。' : '上传当前段位截图，买家能在订单里看到进度。'"
      :placeholder="sheet === 'deliver' ? '例如：已上星耀，请上号查看' : '例如：已打到铂金，继续冲钻石'"
      :confirm-text="sheet === 'deliver' ? '提交验收' : '上报'"
      @close="sheet = ''"
      @submit="submitEvidence"
    />

    <template v-if="o && o.status === 'in_progress'" #bar>
      <view class="btn grow press" style="height: 48px" @tap="openSheet('progress')">上报进度</view>
      <view class="btn primary grow press" style="height: 48px" @tap="openSheet('deliver')">提交验收</view>
    </template>
  </AppShell>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { onLoad, onShow } from '@dcloudio/uni-app'
import AppShell from '@/components/AppShell.vue'
import EvidenceSheet from '@/components/EvidenceSheet.vue'
import Icon from '@/components/Icon.vue'
import Timeline from '@/components/Timeline.vue'
import { api, type BoostOrderDetail, type Credential } from '@/api'
import { STATUS_TEXT, dateTime, remain } from '@/utils/format'
import { back } from '@/utils/nav'
import { toastError } from '@/utils/request'

const id = ref(0)
const o = ref<BoostOrderDetail | null>(null)
const cred = ref<Credential | null>(null)
const loading = ref(true)
const sheet = ref<'' | 'progress' | 'deliver'>('')

const hint = computed(() => {
  const v = o.value
  if (!v) return ''
  if (v.status === 'in_progress') return v.overdue ? '已超过承诺时间，买家可以申请平台介入，请尽快完成' : `剩 ${remain(v.deadline_at)}，截止 ${dateTime(v.deadline_at)}`
  if (v.status === 'delivered') return `已提交验收，${v.auto_accept_at ? remain(v.auto_accept_at) + '后自动确认' : '等买家确认'}`
  if (v.status === 'completed') return '订单已完成'
  if (v.status === 'disputed') return '买家申请了平台介入，等平台处理'
  return ''
})

const info = computed(() => {
  const v = o.value
  if (!v) return []
  const rows: [string, string][] = [
    ['店铺', v.shop_name],
    ['承诺时长', `${v.promised_hours} 小时`],
  ]
  if (v.accepted_at) rows.push(['接单时间', dateTime(v.accepted_at)])
  if (v.deadline_at) rows.push(['截止时间', dateTime(v.deadline_at)])
  if (v.delivered_at) rows.push(['提交验收', dateTime(v.delivered_at)])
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
    uni.showToast({ title: kind === 'deliver' ? '已提交验收' : '进度已上报', icon: 'success' })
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
