<template>
  <AppShell title="打手工作台" :sub="booster ? booster.nickname : ''" back nav="me">
    <view class="wrap">
      <view class="page-title row between">
        <text class="tx b">打手工作台</text>
        <text v-if="booster" class="t14 muted">{{ booster.nickname }}，信用分 {{ booster.credit_score }}</text>
      </view>

      <view v-if="checking" class="empty">加载中</view>
      <view v-else-if="!booster" class="empty">你还不是打手。需要接单的话，请联系店铺把你加为打手。</view>
      <template v-else>
        <view v-if="booster.status !== 'active'" class="surface t14" style="padding: 12px 16px; color: var(--a11)">
          你的打手身份已被店铺暂停，暂时不能接新单。
        </view>
        <view v-if="earn" class="surface earn press" @tap="go('/pages/booster/earnings')">
          <view class="col" style="gap: 4px">
            <text class="t12 muted">待结算收入</text>
            <text class="tl b num">¥{{ yuan(earn.unsettled_cents) }}</text>
          </view>
          <view class="col" style="gap: 4px; align-items: flex-end">
            <text class="t12 muted">{{ earn.unsettled_orders }} 单 · 分成 {{ earn.share_bps / 100 }}%</text>
            <text class="t14 accent">我的收入 ›</text>
          </view>
        </view>
        <view class="surface profile press" @tap="go('/pages/booster/profile')">
          <image v-if="booster.avatar_url" class="face" :src="booster.avatar_url" mode="aspectFill" />
          <view class="col grow" style="gap: 2px">
            <text class="t14 b">陪玩师主页</text>
            <text class="t12 muted">{{ booster.listed ? '已公开在店铺页，买家可以点名找你' : '还没公开，公开后买家可以点名找你' }}</text>
          </view>
          <text class="t14 accent">{{ booster.listed ? '编辑' : '去设置' }} ›</text>
        </view>
        <view v-if="booster.listed" class="surface profile">
          <view class="col grow" style="gap: 2px">
            <text class="t14 b">{{ online ? '接单中' : '休息中' }}</text>
            <text class="t12 muted">{{ online ? `买家能看到你“在线”，排在前面；${offAt} 自动下线` : '开始接单后，买家能看到你在线，8 小时后自动下线' }}</text>
          </view>
          <switch class="online-switch" :checked="online" :disabled="switching" color="#30A46C" @change="toggleOnline" />
        </view>
        <view class="seg-tabs">
          <view v-for="t in TABS" :key="t.key" class="seg-tab press" :class="{ on: tab === t.key }" @tap="switchTab(t.key)">
            <text>{{ t.text }}</text>
            <text v-if="count(t.key)" class="num" style="margin-left: 4px">{{ count(t.key) }}</text>
          </view>
        </view>

        <view v-if="tab === 'pool' ? loading : mine.loading.value" class="empty">加载中</view>
        <view v-else-if="!shown.length" class="empty">{{ tab === 'pool' ? '暂时没有待接的单，稍后下拉刷新看看' : '没有订单' }}</view>
        <view v-else class="tasks">
          <view v-for="o in shown" :key="o.id" class="surface task press" @tap="open(o)">
            <view class="row between" style="gap: 12px">
              <text class="t12 muted">{{ o.game_name }}{{ o.server ? '，' + o.server : '' }}</text>
              <text class="badge" :class="o.overdue ? 'accent' : 'normal'">{{ o.overdue ? '已超时' : statusText(o) }}</text>
            </view>
            <view v-if="o.kind === 'companion'" class="row" style="gap: 12px">
              <text class="tl b">陪玩 {{ o.steps }} 小时</text>
            </view>
            <view v-else class="row" style="gap: 12px">
              <text class="tl b">{{ o.from_rank }}</text>
              <Icon name="arrow" :size="18" color="#8B8D98" />
              <text class="tl b">{{ o.to_rank }}</text>
              <text class="t12 muted">{{ o.steps }} 段</text>
            </view>
            <text v-if="o.designated_booster_id" class="t12 b accent">买家点名要你</text>
            <text v-if="o.buyer_note" class="t12 muted">买家备注：{{ o.buyer_note }}</text>
            <view class="row between hairline-top" style="padding-top: 12px; gap: 12px">
              <text class="t12" :class="o.overdue ? 'accent' : 'muted'">{{ timeHint(o) }}</text>
              <view v-if="tab === 'pool'" class="btn primary small press" @tap.stop="accept(o)">接单</view>
              <Icon v-else name="chevron" :size="18" color="#8B8D98" />
            </view>
          </view>
        </view>
        <view v-if="tab !== 'pool' && mine.hasMore.value" class="more t12 muted press" @tap="mine.more()">{{
          mine.loadingMore.value ? '加载中' : '加载更多'
        }}</view>
      </template>
    </view>
  </AppShell>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { onPullDownRefresh, onReachBottom, onShow } from '@dcloudio/uni-app'
import AppShell from '@/components/AppShell.vue'
import Icon from '@/components/Icon.vue'
import { api, type BoostOrder, type BoostStatus, type Booster, type MyEarnings } from '@/api'
import { remain, statusText, yuan } from '@/utils/format'
import { go, requireLogin } from '@/utils/nav'
import { toastError } from '@/utils/request'
import { usePaged } from '@/utils/paged'

const TABS = [
  { key: 'pool', text: '接单池' },
  { key: 'doing', text: '进行中', status: ['in_progress'] },
  { key: 'check', text: '待验收', status: ['delivered'] },
  { key: 'done', text: '已结束', status: ['completed', 'disputed', 'refunding', 'refunded'] },
] as const
type Tab = (typeof TABS)[number]['key']

const booster = ref<Booster | null>(null)
// 陪玩师在线状态：到 online_until 之前算在线
const now = ref(Date.now())
const online = computed(() => !!booster.value?.online_until && new Date(booster.value.online_until).getTime() > now.value)
const offAt = computed(() => {
  const t = booster.value?.online_until ? new Date(booster.value.online_until) : null
  return t ? `${String(t.getHours()).padStart(2, '0')}:${String(t.getMinutes()).padStart(2, '0')}` : ''
})
const switching = ref(false)
async function toggleOnline(e: Event) {
  const want = !!(e as unknown as { detail: { value: boolean } }).detail.value
  if (switching.value) return
  switching.value = true
  try {
    booster.value = await api.setOnline(want)
    now.value = Date.now()
    uni.showToast({ title: online.value ? '已开始接单' : '已休息', icon: 'none' })
  } catch (err) {
    toastError(err)
    booster.value = booster.value ? { ...booster.value } : null // 让开关回到原来的状态
  } finally {
    switching.value = false
  }
}
const checking = ref(true)
const loading = ref(true)
const tab = ref<Tab>('pool')
const pool = ref<BoostOrder[]>([])
const earn = ref<MyEarnings | null>(null)
// 我接的单按标签在服务器上筛选、滑到底加载更多；数量来自 counts
const statusOf = (key: Tab): readonly BoostStatus[] | undefined => {
  const t = TABS.find((x) => x.key === key)
  return t && 'status' in t ? t.status : undefined
}
const mine = usePaged((before?: number) => api.tasks(statusOf(tab.value), before))
const shown = computed(() => (tab.value === 'pool' ? pool.value : mine.items.value))
const count = (key: Tab) => {
  if (key === 'pool') return pool.value.length
  if (key === 'done') return 0
  return (statusOf(key) || []).reduce((n, st) => n + (mine.counts.value[st] || 0), 0)
}

function switchTab(key: Tab) {
  if (tab.value === key) return
  tab.value = key
  if (key !== 'pool') {
    mine.loading.value = true
    mine.reload()
  }
}

function timeHint(o: BoostOrder) {
  if (o.status === 'waiting') return `接单后 ${o.promised_hours} 小时内${o.kind === 'companion' ? '约好并陪完' : '完成'}`
  if (o.status === 'in_progress') return o.overdue ? '已超过承诺时间，请尽快完成' : `剩 ${remain(o.deadline_at)}`
  if (o.status === 'delivered') return o.auto_accept_at ? `${remain(o.auto_accept_at)}后自动确认` : '等买家验收'
  return statusText(o)
}

async function load() {
  if (!requireLogin()) return
  try {
    booster.value = (await api.myTenants()).booster // 每次进来都刷新：主页可能刚改过
    now.value = Date.now()
  } catch (e) {
    toastError(e)
  } finally {
    checking.value = false
  }
  if (!booster.value) return
  try {
    const [p, e] = await Promise.all([api.pool(), api.myEarnings(), mine.reload()])
    pool.value = p.items || []
    earn.value = e
  } catch (e) {
    toastError(e)
  } finally {
    loading.value = false
  }
}

onShow(load)
onReachBottom(() => {
  if (tab.value !== 'pool') mine.more()
})
onPullDownRefresh(async () => {
  await load()
  uni.stopPullDownRefresh()
})

function open(o: BoostOrder) {
  if (tab.value !== 'pool') go('/pages/booster/task?id=' + o.id)
}

function accept(o: BoostOrder) {
  uni.showModal({
    title: '接单',
    content:
      o.kind === 'companion'
        ? `${o.game_name} 陪玩 ${o.steps} 小时，接单后请按买家备注联系约时间，${o.promised_hours} 小时内陪完。`
        : `${o.game_name} ${o.from_rank}到${o.to_rank}，承诺 ${o.promised_hours} 小时内完成。接单后请尽快上号。`,
    confirmText: '接单',
    confirmColor: '#CC4E00',
    success: async (r) => {
      if (!r.confirm) return
      try {
        await api.accept(o.id)
        uni.showToast({ title: '接单成功', icon: 'success' })
        go('/pages/booster/task?id=' + o.id)
      } catch (e) {
        toastError(e)
        load()
      }
    },
  })
}
</script>

<style lang="scss" scoped>
.profile {
  padding: 12px 16px;
  display: flex;
  align-items: center;
  gap: 12px;
}
.profile .face {
  flex: none;
  width: 40px;
  height: 40px;
  border-radius: 20px;
}
.earn {
  padding: 16px;
  display: flex;
  justify-content: space-between;
  align-items: flex-end;
  gap: 12px;
}
.page-title {
  display: none;
  align-items: baseline;
}
.seg-tabs {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 4px;
  padding: 4px;
  border-radius: 12px;
  background: var(--s3);
}
.seg-tab {
  height: 36px;
  border-radius: 8px;
  display: flex;
  align-items: center;
  justify-content: center;
  color: var(--s11);
  font-size: var(--fs-m);
}
.seg-tab.on {
  background: #ffffff;
  color: var(--s12);
  font-weight: 600;
  box-shadow: 0 1px 2px rgba(0, 0, 0, 0.08);
}
.more {
  text-align: center;
  padding: 16px 0;
}
.tasks {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 12px;
}
.task {
  padding: 16px;
  display: flex;
  flex-direction: column;
  gap: 10px;
}
@media (min-width: 768px) {
  .tasks {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 16px;
  }
}
@media (min-width: 1024px) {
  .page-title {
    display: flex;
  }
  .seg-tabs {
    max-width: 480px;
  }
}
@media (min-width: 1440px) {
  .tasks {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }
}
</style>
