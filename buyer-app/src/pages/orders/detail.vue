<template>
  <AppShell title="订单详情" :sub="o ? o.shop_name : ''" back nav="orders">
    <view class="wrap">
      <view class="crumb t14 muted">
        <text class="press" @tap="switchTab('/pages/orders/list')">我的订单</text>
        <text>/</text>
        <text style="color: var(--s12)">{{ o ? o.game_name + kindName(o.kind) : '' }}</text>
      </view>

      <view v-if="loading" class="empty">加载中</view>
      <view v-else-if="!o" class="empty">订单不存在</view>
      <view v-else class="dcols">
        <view class="col" style="gap: 16px; min-width: 0">
          <view class="dark status">
            <view class="row between" style="gap: 12px">
              <text class="tx b">{{ statusText(o) }}</text>
              <text class="tl b num" style="color: var(--a9)">¥{{ yuan(o.amount_cents) }}</text>
            </view>
            <text class="t14" style="color: #b0b4ba">{{ hint }}</text>
            <view v-if="o.kind === 'boost'" class="row" style="gap: 12px">
              <text class="t14 b">{{ o.from_rank }}</text>
              <view class="row grow" style="gap: 4px">
                <view v-for="i in o.steps" :key="i" class="seg" :class="{ done: segDone }" />
              </view>
              <text class="t14 b">{{ o.to_rank }}</text>
            </view>
          </view>

          <view v-if="showCred" class="surface col" style="padding: 16px; gap: 12px">
            <view class="row between" style="gap: 12px; align-items: baseline">
              <text class="t14 b">游戏账号</text>
              <text class="t12 muted">{{ o.kind === 'sale' ? '确认收货前可以查看' : '租期内可以查看' }}，每次查看都会记录</text>
            </view>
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
            <view v-else class="btn dark-btn press" style="height: 44px" @tap="showAccount">查看账号密码</view>
            <text v-if="o.kind === 'sale'" class="t12 muted">请尽快登录，修改密码并换绑手机和实名。账号有问题请在确认收货前申请平台介入。</text>
            <text v-else class="t12 muted">请勿修改密码、绑定或删除角色、分解道具，否则商家可以申请扣押金。</text>
          </view>

          <view v-if="o.extend && o.status === 'in_progress'" class="surface col extend-card" style="padding: 16px; gap: 10px">
            <text class="t14 b">{{ o.extend.role === 'booster' ? (o.kind === 'companion' ? '陪玩师' : '打手') : '店铺' }}申请延长 {{ o.extend.hours }} 小时</text>
            <text class="t14">{{ o.extend.reason }}</text>
            <text class="t12 muted">同意后完成时间延后 {{ o.extend.hours }} 小时；拒绝就按原来的时间{{ o.deadline_at ? '（' + dateTime(o.deadline_at) + '）' : '' }}。</text>
            <view class="row" style="gap: 8px">
              <view class="btn grow press" @tap="answerExtend(false)">拒绝</view>
              <view class="btn primary grow press" @tap="answerExtend(true)">同意延期</view>
            </view>
          </view>

          <view v-if="o.review" class="surface col" style="padding: 16px; gap: 12px">
            <text class="t14 b">我的评价</text>
            <ReviewItem :review="o.review" :show-title="false" />
          </view>

          <OrderChat v-if="o.status !== 'pending_payment' && o.status !== 'closed'" :order-id="o.id" as="buyer" :kind="o.kind" :status="o.status" />
          <Timeline :events="o.events || []" />
        </view>

        <view class="col dside" style="gap: 16px">
          <view class="surface col" style="padding: 16px; gap: 10px">
            <text class="t14 b" style="margin-bottom: 2px">订单信息</text>
            <view v-for="r in info" :key="r[0]" class="row between t14" style="gap: 16px; align-items: flex-start">
              <text class="muted" style="flex: none">{{ r[0] }}</text>
              <text class="num" style="text-align: right; word-break: break-all">{{ r[1] }}</text>
            </view>
          </view>
          <view v-if="actions.length" class="desk-actions col" style="gap: 8px">
            <view v-for="a in actions" :key="a.key" class="btn press" :class="a.primary ? 'primary' : ''" style="height: 48px" @tap="run(a.key)">
              {{ a.text }}
            </view>
          </view>
        </view>
      </view>
    </view>

    <!-- 申诉填写 -->
    <EvidenceSheet
      ref="sheet"
      :show="disputing"
      title="申请平台介入"
      desc="说明遇到的问题，可以附上游戏截图。平台会查看操作记录后裁定：判给商家、部分退款或全额退款。"
      placeholder="例如：打手两天没有上线，段位没有变化"
      confirm-text="提交申诉"
      :min-images="0"
      require-note
      @close="disputing = false"
      @submit="submitDispute"
    />

    <ReviewSheet :show="reviewing" :busy="reviewBusy" @close="reviewing = false" @submit="submitReview" />

    <template v-if="o && actions.length" #bar>
      <view v-for="a in actions" :key="a.key" class="btn press grow" :class="a.primary ? 'primary' : ''" style="height: 48px" @tap="run(a.key)">
        {{ a.text }}
      </view>
    </template>
  </AppShell>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { onLoad, onShow } from '@dcloudio/uni-app'
import AppShell from '@/components/AppShell.vue'
import Timeline from '@/components/Timeline.vue'
import EvidenceSheet from '@/components/EvidenceSheet.vue'
import ReviewItem from '@/components/ReviewItem.vue'
import ReviewSheet from '@/components/ReviewSheet.vue'
import OrderChat from '@/components/OrderChat.vue'
import { api, type BoostOrderDetail, type Credential } from '@/api'
import { CONTACT_HIDDEN, canReview as canReviewOrder, dateTime, kindName, remain, statusText, yuan } from '@/utils/format'
import { switchTab } from '@/utils/nav'
import { payOrder, waitPaid } from '@/utils/pay'
import { ApiError, toastError } from '@/utils/request'
import { cancelOrder, confirmOrder, returnRental } from '@/utils/actions'

const id = ref(0)
const o = ref<BoostOrderDetail | null>(null)
const loading = ref(true)
const disputing = ref(false)
const confirming = ref(false) // 从支付页回来，正在确认是否到账
let fromPay = false
// 微信里付款先跳公众号授权，授权完回到这里：ok 就自动接着付款
let wxAuth = ''
const sheet = ref<InstanceType<typeof EvidenceSheet> | null>(null)
// 打手或店铺申请延期，买家同意或拒绝
async function answerExtend(accept: boolean) {
  if (!o.value) return
  try {
    await api.answerExtend(o.value.id, accept)
    uni.showToast({ title: accept ? '已同意延期' : '已拒绝', icon: 'none' })
    load()
  } catch (e) {
    toastError(e)
  }
}
const cred = ref<Credential | null>(null)
const reviewing = ref(false)
const reviewBusy = ref(false)
let wantReview = false // 从订单列表点“去评价”进来，加载完自动打开

// 订单完成后 30 天内、还没评价过可以评价
const canReview = computed(() => !!o.value && canReviewOrder(o.value))

async function submitReview(rating: number, content: string) {
  if (!o.value) return
  reviewBusy.value = true
  try {
    const r = await api.review(o.value.id, rating, content)
    reviewing.value = false
    if (r.content.includes(CONTACT_HIDDEN)) uni.showToast({ title: '感谢评价，联系方式已隐藏', icon: 'none', duration: 2500 })
    else uni.showToast({ title: '感谢评价', icon: 'success' })
    load()
  } catch (e) {
    toastError(e)
  } finally {
    reviewBusy.value = false
  }
}

async function showAccount() {
  try {
    cred.value = await api.rentalAccount(id.value)
  } catch (e) {
    toastError(e)
  }
}

function copy(text: string) {
  uni.setClipboardData({ data: text })
}

// 租号在租期内、买号在确认收货前能看账号密码
const showCred = computed(() => {
  const v = o.value
  return !!v && ((v.kind === 'rental' && v.status === 'in_progress') || (v.kind === 'sale' && v.status === 'delivered'))
})

const segDone = computed(() => ['delivered', 'completed'].includes(o.value?.status || ''))

const hint = computed(() => {
  const v = o.value
  if (!v) return ''
  switch (v.status) {
    case 'pending_payment':
      return confirming.value ? '正在确认付款结果' : '订单还没付款，超时未付会自动关闭'
    case 'waiting':
      if (v.designated_nickname) return `已付款，等待你点名的 ${v.designated_nickname} 接单。24 小时没接会自动全额退款，接单前也可以随时取消`
      return `已付款，等待${v.kind === 'companion' ? '陪玩师' : '打手'}接单。24 小时没人接单会自动全额退款`
    case 'in_progress':
      if (v.kind === 'rental') return `租用中，${remain(v.deadline_at)}后到期（${dateTime(v.deadline_at)}），到期自动收回`
      if (v.kind === 'companion' && !v.overdue) {
        return v.started_at ? `陪玩中，${dateTime(v.started_at)} 开始` : `陪玩师已接单，会按你的备注联系你约时间。需在 ${remain(v.deadline_at)} 内陪完`
      }
      return v.overdue ? '已超过承诺完成时间，可以联系商家或申请平台介入' : `打手代练中，预计 ${remain(v.deadline_at)} 内完成`
    case 'delivered':
      if (v.kind === 'sale') return `账号已发给你，请登录验号，修改密码并换绑手机和实名，没问题点确认收货。${v.auto_accept_at ? remain(v.auto_accept_at) + '后自动确认收货' : ''}`
      if (v.kind === 'rental') return `账号已归还，商家验号后退还押金 ¥${yuan(v.deposit_cents)}。${v.auto_accept_at ? remain(v.auto_accept_at) + '后商家没处理会自动退' : ''}`
      if (v.kind === 'companion') return `陪玩师已结束陪玩，没问题请确认完成。${v.auto_accept_at ? remain(v.auto_accept_at) + '后自动确认完成' : ''}`
      return `打手已提交验收，请上号确认。${v.auto_accept_at ? remain(v.auto_accept_at) + '后自动确认完成' : ''}`
    case 'completed':
      if (v.kind === 'sale') return v.refunded_cents > 0 ? `交易完成，其中 ¥${yuan(v.refunded_cents)} 已退回` : '交易完成，账号归你了'
      if (v.kind === 'rental') return v.refunded_cents > 0 ? `订单已完成，押金 ¥${yuan(v.refunded_cents)} 已原路退回` : '订单已完成'
      return v.refunded_cents > 0 ? `订单已完成，其中 ¥${yuan(v.refunded_cents)} 已退回` : '订单已完成，感谢使用'
    case 'disputed':
      return '你已申请平台介入，平台处理后会通知你'
    case 'refunding':
      return '退款处理中'
    case 'refunded':
      return `已退款 ¥${yuan(v.refunded_cents)}，原路退回`
    case 'closed':
      return '订单未付款，已关闭'
    default:
      return ''
  }
})

const info = computed(() => {
  const v = o.value
  if (!v) return []
  const rows: [string, string][] = [
    ['订单号', v.order_no],
    ['店铺', v.shop_name],
    ['游戏', v.game_name],
  ]
  if (v.server) rows.push(['区服', v.server])
  if (v.kind === 'rental') {
    rows.push(['租期', `${v.steps} 小时`])
    if (v.deadline_at) rows.push(['到期时间', dateTime(v.deadline_at)])
    rows.push(['租金', '¥' + yuan(v.amount_cents - v.deposit_cents)])
    rows.push(['押金', '¥' + yuan(v.deposit_cents)])
    if (v.deposit_claim_cents) rows.push(['商家申请扣押金', '¥' + yuan(v.deposit_claim_cents)])
  } else if (v.kind === 'sale') {
    rows.push(['商品', v.title])
    if (v.auto_accept_at && v.status === 'delivered') rows.push(['自动确认收货', dateTime(v.auto_accept_at)])
  } else if (v.kind === 'companion') {
    rows.push(['时长', `${v.steps} 小时`])
    if (v.designated_nickname) rows.push(['点名陪玩师', v.designated_nickname])
    if (v.started_at) rows.push(['开始时间', dateTime(v.started_at)])
  } else {
    rows.push(['段位', `${v.from_rank}到${v.to_rank}，${v.steps} 段`])
    rows.push(['承诺时长', `${v.promised_hours} 小时`])
    rows.push(['游戏账号', v.has_account ? '已提供，加密保存' : '未提供'])
  }
  if (v.buyer_note) rows.push(['备注', v.buyer_note])
  rows.push(['金额', '¥' + yuan(v.amount_cents)])
  if (v.refunded_cents) rows.push(['已退款', '¥' + yuan(v.refunded_cents)])
  rows.push(['下单时间', dateTime(v.created_at)])
  if (v.paid_at) rows.push(['付款时间', dateTime(v.paid_at)])
  if (v.dispute_reason) rows.push(['申诉理由', v.dispute_reason])
  return rows
})

const actions = computed(() => {
  switch (o.value?.status) {
    case 'pending_payment':
      return [{ key: 'pay', text: '去付款', primary: true }]
    case 'waiting':
      return [{ key: 'cancel', text: '取消订单', primary: false }]
    case 'in_progress':
      if (o.value?.kind === 'rental')
        return [
          { key: 'dispute', text: '申请平台介入', primary: false },
          { key: 'return', text: '提前归还', primary: true },
        ]
      return [{ key: 'dispute', text: '申请平台介入', primary: false }]
    case 'completed':
      return canReview.value ? [{ key: 'review', text: '评价', primary: true }] : []
    case 'delivered':
      if (o.value?.kind === 'rental') return []
      return [
        { key: 'dispute', text: '申请平台介入', primary: false },
        { key: 'confirm', text: o.value?.kind === 'sale' ? '确认收货' : '确认完成', primary: true },
      ]
    default:
      return []
  }
})

async function load() {
  if (!id.value) return
  try {
    o.value = await api.myOrder(id.value)
    if (wantReview && canReview.value) reviewing.value = true
    wantReview = false
  } catch (e) {
    // 打手点开的是自己接的单的通知（例如买家发来消息），转到打手工作台的订单页
    if (e instanceof ApiError && e.status === 404 && (await api.task(id.value).then(() => true, () => false))) {
      uni.redirectTo({ url: '/pages/booster/task?id=' + id.value })
      return
    }
    toastError(e)
  } finally {
    loading.value = false
  }
}

onLoad((q) => {
  id.value = Number(q?.id || 0)
  wantReview = q?.review === '1'
  fromPay = q?.from === 'pay'
  if (q?.from === 'wxauth') wxAuth = q?.wx_oauth === 'ok' ? 'ok' : 'fail'
  // #ifdef H5
  // 去掉地址上的授权结果，刷新页面时不会再自动拉起付款
  if (q?.from) window.history.replaceState(window.history.state, '', `${location.pathname}?id=${id.value}`)
  // #endif
})
onShow(async () => {
  await load()
  if (wxAuth) {
    const r = wxAuth
    wxAuth = ''
    if (r === 'fail') uni.showToast({ title: '微信授权没有成功，请再试一次', icon: 'none', duration: 2500 })
    else if (o.value?.status === 'pending_payment') run('pay')
    return
  }
  // 网页支付完成后回到这里：支付通知可能还没到，主动向渠道查一次
  if (fromPay && o.value?.status === 'pending_payment') {
    fromPay = false
    confirming.value = true
    try {
      if (await waitPaid(o.value.order_no, 4)) {
        uni.showToast({ title: '付款成功', icon: 'success' })
        await load()
      }
    } catch {
      // 查不到也没关系，支付通知到了以后刷新就能看到
    } finally {
      confirming.value = false
    }
  }
})

async function run(key: string) {
  const v = o.value
  if (!v) return
  if (key === 'pay') {
    try {
      const r = await payOrder(v.order_no, v.amount_cents, v.id)
      if (r === 'redirect') return
      if (r === 'paid') uni.showToast({ title: '付款成功', icon: 'success' })
    } catch (e) {
      toastError(e)
    }
  } else if (key === 'cancel') {
    await cancelOrder(v.id)
  } else if (key === 'confirm') {
    await confirmOrder(v.id, v.kind)
  } else if (key === 'return') {
    if (await returnRental(v.id)) cred.value = null
  } else if (key === 'review') {
    reviewing.value = true
    return
  } else if (key === 'dispute') {
    disputing.value = true
    return
  }
  load()
}

async function submitDispute(note: string, images: string[]) {
  if (!o.value) return
  try {
    await api.dispute(o.value.id, note, images)
    disputing.value = false
    uni.showToast({ title: '已提交，等平台处理', icon: 'none' })
    load()
  } catch (e) {
    toastError(e)
    sheet.value?.done()
  }
}
</script>

<style lang="scss" scoped>
.crumb {
  display: none;
  gap: 8px;
  align-items: center;
}
.dcols {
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
.seg {
  flex: 1;
  height: 4px;
  border-radius: 2px;
  background: #3a3f45;
}
.seg.done {
  background: var(--a9);
}
.desk-actions {
  display: none;
}
@media (min-width: 1024px) {
  .crumb {
    display: flex;
  }
  .dcols {
    display: grid;
    grid-template-columns: minmax(0, 1fr) clamp(360px, 28vw, 480px);
    gap: 24px;
    align-items: start;
  }
  .dside {
    position: sticky;
    top: 88px;
  }
  .desk-actions {
    display: flex;
  }
}
</style>
