import dayjs from 'dayjs'
import type { BoostOrder, BoostStatus, ItemKind } from './api'

export const yuan = (cents: number) => {
  const s = (cents / 100).toFixed(2)
  return '¥' + (s.endsWith('.00') ? s.slice(0, -3) : s)
}

export const time = (iso?: string | null) => (iso ? dayjs(iso).format('MM-DD HH:mm') : '')
export const fullTime = (iso?: string | null) => (iso ? dayjs(iso).format('YYYY-MM-DD HH:mm') : '')

export const STATUS: Record<BoostStatus, { text: string; color: string }> = {
  pending_payment: { text: '待支付', color: 'default' },
  waiting: { text: '待接单', color: 'orange' },
  in_progress: { text: '进行中', color: 'processing' },
  delivered: { text: '待验收', color: 'cyan' },
  completed: { text: '已完成', color: 'success' },
  disputed: { text: '申诉中', color: 'red' },
  refunding: { text: '退款中', color: 'gold' },
  refunded: { text: '已退款', color: 'default' },
  closed: { text: '已关闭', color: 'default' },
}

export const kindName = (k: ItemKind) => ({ boost: '代练', companion: '陪玩', rental: '租号', sale: '卖号' })[k] || '代练'

// 订单列表的业务筛选
export const KIND_FILTER: { value: ItemKind | ''; label: string }[] = [
  { value: '', label: '全部业务' },
  { value: 'boost', label: '代练' },
  { value: 'companion', label: '陪玩' },
  { value: 'rental', label: '租号' },
  { value: 'sale', label: '卖号' },
]

// 订单状态；陪玩的进行中按是否已开始分成“待开始”和“陪玩中”
export const statusOf = (o: Pick<BoostOrder, 'status' | 'kind' | 'started_at'>) => {
  const st = STATUS[o.status]
  if (o.kind === 'companion' && o.status === 'in_progress') return { ...st, text: o.started_at ? '陪玩中' : '待开始' }
  if (o.kind === 'rental' && o.status === 'in_progress') return { ...st, text: '租用中' }
  if (o.kind === 'rental' && o.status === 'delivered') return { ...st, text: '待验号' }
  if (o.kind === 'sale' && o.status === 'delivered') return { ...st, text: '待买家收货' }
  if (o.status === 'in_progress') return { ...st, text: '代练中' }
  return st
}

// 订单内容：代练“黄金 到 钻石，3 段”，陪玩“陪玩 2 小时”，卖号“整号交易”
export const orderSpec = (o: Pick<BoostOrder, 'kind' | 'from_rank' | 'to_rank' | 'steps'>) =>
  o.kind === 'sale' ? '整号交易' : o.kind === 'boost' ? `${o.from_rank} 到 ${o.to_rank}，${o.steps} 段` : `${kindName(o.kind)} ${o.steps} 小时`

export const ROLE = { owner: '店主', admin: '管理员', staff: '客服' } as const

const EVENT: Record<string, string> = {
  paid: '买家付款',
  assigned: '商家派单',
  accepted: '打手接单',
  started: '开始陪玩',
  returned: '买家提前归还',
  expired: '租期结束，账号收回',
  deposit_claimed: '申请扣押金',
  deposit_released: '验号通过',
  rental_conflict: '账号已被占用，自动退款',
  credential_viewed: '查看账号',
  progress: '上报进度',
  delivered: '提交验收',
  confirmed: '买家确认完成',
  auto_confirmed: '超时自动确认',
  disputed: '买家申诉',
  refund_requested: '发起退款',
  refund_processing: '退款处理中',
  refunded: '退款成功',
  refund_failed: '退款失败',
  resolved_release: '平台裁定：结算给商家',
}
export const eventText = (t: string) => EVENT[t] || t
export const ACTOR: Record<string, string> = { buyer: '买家', booster: '打手', tenant: '商家', platform: '平台', system: '系统' }
// 后端操作记录里的金额写成“1500 分”，展示时换成元
export const eventNote = (n: string) => (n || '').replace(/(\d+) 分/g, (_, c) => yuan(Number(c)))

export const LEDGER_KIND: Record<string, string> = {
  paid: '买家付款',
  refund: '退款',
  settle: '订单结算',
  withdraw_request: '申请提现',
  withdraw_paid: '提现到账',
  withdraw_rejected: '提现驳回',
}
export const BUCKET: Record<string, string> = { pending: '冻结中', available: '可提现', withdrawing: '提现中' }
export const errMsg = (e: unknown) => (e instanceof Error ? e.message : '出错了，请稍后再试')

// 服务端把手机号、微信号、QQ 号换成的文字（防止私下交易）
export const CONTACT_HIDDEN = '[联系方式已隐藏]'
