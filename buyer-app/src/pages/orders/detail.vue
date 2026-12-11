<template>
  <AppShell title="订单详情" :sub="o ? o.shop_name : ''" back nav="orders">
    <view class="wrap">
      <view class="crumb t14 muted">
        <text class="press" @tap="switchTab('/pages/orders/list')">我的订单</text>
        <text>/</text>
        <text style="color: var(--s12)">{{ o ? o.game_name + '代练' : '' }}</text>
      </view>

      <view v-if="loading" class="empty">加载中</view>
      <view v-else-if="!o" class="empty">订单不存在</view>
      <view v-else class="dcols">
        <view class="col" style="gap: 16px; min-width: 0">
          <view class="dark status">
            <view class="row between" style="gap: 12px">
              <text class="tx b">{{ STATUS_TEXT[o.status] }}</text>
              <text class="tl b num" style="color: var(--a9)">¥{{ yuan(o.amount_cents) }}</text>
            </view>
            <text class="t14" style="color: #b0b4ba">{{ hint }}</text>
            <view class="row" style="gap: 12px">
              <text class="t14 b">{{ o.from_rank }}</text>
              <view class="row grow" style="gap: 4px">
                <view v-for="i in o.steps" :key="i" class="seg" :class="{ done: segDone }" />
              </view>
              <text class="t14 b">{{ o.to_rank }}</text>
            </view>
          </view>

          <view class="surface col" style="padding: 16px; gap: 16px">
            <text class="t14 b">进度</text>
            <view v-if="!events.length" class="t14 muted">暂无记录</view>
            <view v-for="(e, i) in events" :key="e.id" class="ev">
              <view class="ev-rail">
                <view class="ev-dot" :class="{ first: i === 0 }" />
                <view v-if="i < events.length - 1" class="ev-line" />
              </view>
              <view class="col grow" style="gap: 4px; padding-bottom: 16px">
                <view class="row between" style="gap: 12px">
                  <text class="t14" :class="{ b: i === 0 }">{{ eventText(e.type) }}</text>
                  <text class="t12 faint num">{{ dateTime(e.created_at) }}</text>
                </view>
                <text v-if="actorText(e.actor_role)" class="t12 muted">{{ actorText(e.actor_role) }}</text>
                <text v-if="e.note" class="t14 muted">{{ eventNote(e.note) }}</text>
                <view v-if="e.images && e.images.length" class="shots">
                  <image v-for="src in e.images" :key="src" :src="src" mode="aspectFill" class="shot" @tap="preview(e.images!, src)" />
                </view>
              </view>
            </view>
          </view>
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
    <view v-if="disputing" class="sheet-mask" @tap="disputing = false">
      <view class="sheet" @tap.stop>
        <text class="tl b">申请平台介入</text>
        <text class="t12 muted">说明遇到的问题，平台会查看操作记录后裁定：判给商家、部分退款或全额退款。</text>
        <textarea v-model="reason" class="reason t14" maxlength="1000" placeholder="例如：打手两天没有上线，段位没有变化" placeholder-class="placeholder" />
        <view class="row" style="gap: 8px">
          <view class="btn grow press" @tap="disputing = false">取消</view>
          <view class="btn primary grow press" @tap="submitDispute">提交申诉</view>
        </view>
      </view>
    </view>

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
import { api, type BoostOrderDetail } from '@/api'
import { STATUS_TEXT, actorText, dateTime, eventNote, eventText, remain, yuan } from '@/utils/format'
import { switchTab } from '@/utils/nav'
import { payOrder } from '@/utils/pay'
import { toastError } from '@/utils/request'
import { cancelOrder, confirmOrder } from '@/utils/actions'

const id = ref(0)
const o = ref<BoostOrderDetail | null>(null)
const loading = ref(true)
const disputing = ref(false)
const reason = ref('')

const events = computed(() => [...(o.value?.events || [])].reverse())
const segDone = computed(() => ['delivered', 'completed'].includes(o.value?.status || ''))

const hint = computed(() => {
  const v = o.value
  if (!v) return ''
  switch (v.status) {
    case 'pending_payment':
      return '订单还没付款，超时未付会自动关闭'
    case 'waiting':
      return '已付款，等待打手接单。24 小时没人接单会自动全额退款'
    case 'in_progress':
      return v.overdue ? '已超过承诺完成时间，可以联系商家或申请平台介入' : `打手代练中，预计 ${remain(v.deadline_at)} 内完成`
    case 'delivered':
      return `打手已提交验收，请上号确认。${v.auto_accept_at ? remain(v.auto_accept_at) + '后自动确认完成' : ''}`
    case 'completed':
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
  rows.push(['段位', `${v.from_rank}到${v.to_rank}，${v.steps} 段`])
  rows.push(['承诺时长', `${v.promised_hours} 小时`])
  rows.push(['游戏账号', v.has_account ? '已提供，加密保存' : '未提供'])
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
      return [{ key: 'dispute', text: '申请平台介入', primary: false }]
    case 'delivered':
      return [
        { key: 'dispute', text: '申请平台介入', primary: false },
        { key: 'confirm', text: '确认完成', primary: true },
      ]
    default:
      return []
  }
})

async function load() {
  if (!id.value) return
  try {
    o.value = await api.myOrder(id.value)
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

async function run(key: string) {
  const v = o.value
  if (!v) return
  if (key === 'pay') {
    try {
      if ((await payOrder(v.order_no, v.amount_cents)) === 'paid') uni.showToast({ title: '付款成功', icon: 'success' })
    } catch (e) {
      toastError(e)
    }
  } else if (key === 'cancel') {
    await cancelOrder(v.id)
  } else if (key === 'confirm') {
    await confirmOrder(v.id)
  } else if (key === 'dispute') {
    reason.value = ''
    disputing.value = true
    return
  }
  load()
}

async function submitDispute() {
  if (!o.value) return
  if (!reason.value.trim()) {
    uni.showToast({ title: '请说明遇到的问题', icon: 'none' })
    return
  }
  try {
    await api.dispute(o.value.id, reason.value.trim())
    disputing.value = false
    uni.showToast({ title: '已提交，等平台处理', icon: 'none' })
    load()
  } catch (e) {
    toastError(e)
  }
}

function preview(urls: string[], current: string) {
  uni.previewImage({ urls, current })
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
.ev {
  display: flex;
  gap: 12px;
}
.ev-rail {
  width: 12px;
  flex: none;
  display: flex;
  flex-direction: column;
  align-items: center;
}
.ev-dot {
  margin-top: 6px;
  width: 8px;
  height: 8px;
  border-radius: 4px;
  background: var(--s6);
}
.ev-dot.first {
  background: var(--a9);
}
.ev-line {
  flex: 1;
  width: 0;
  margin-top: 4px;
  border-left: var(--hair) solid var(--s6);
}
.shots {
  display: grid;
  grid-template-columns: repeat(3, 80px);
  gap: 8px;
  margin-top: 4px;
}
.shot {
  width: 80px;
  height: 80px;
  border-radius: 8px;
  background: var(--s3);
}
.desk-actions {
  display: none;
}
.sheet-mask {
  position: fixed;
  inset: 0;
  z-index: 50;
  background: rgba(0, 0, 0, 0.4);
  display: flex;
  align-items: flex-end;
  justify-content: center;
}
.sheet {
  width: 100%;
  max-width: 560px;
  box-sizing: border-box;
  padding: 20px 16px calc(16px + env(safe-area-inset-bottom));
  border-radius: 16px 16px 0 0;
  background: #ffffff;
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.reason {
  width: 100%;
  height: 120px;
  box-sizing: border-box;
  padding: 12px;
  border-radius: 10px;
  background: var(--s2);
  box-shadow: inset 0 0 0 var(--hair) var(--s6);
}
@media (min-width: 768px) {
  .sheet-mask {
    align-items: center;
  }
  .sheet {
    border-radius: 16px;
    padding: 24px;
  }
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
