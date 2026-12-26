import type { BoostOrder, BoostStatus, ItemKind } from '@/api'

// 分转元，整数元不带小数
export function yuan(cents: number) {
  const s = (cents / 100).toFixed(2)
  return s.endsWith('.00') ? s.slice(0, -3) : s
}

function pad(n: number) {
  return n < 10 ? '0' + n : String(n)
}

export function dateTime(iso: string | null | undefined) {
  if (!iso) return ''
  const d = new Date(iso)
  if (isNaN(d.getTime())) return ''
  return `${d.getMonth() + 1}月${d.getDate()}日 ${pad(d.getHours())}:${pad(d.getMinutes())}`
}

// 距离某个时间还有多久，例如“2 天 3 小时”“45 分钟”
export function remain(iso: string | null | undefined) {
  if (!iso) return ''
  const ms = new Date(iso).getTime() - Date.now()
  if (ms <= 0) return '即将到期'
  const m = Math.floor(ms / 60000)
  const d = Math.floor(m / 1440)
  const h = Math.floor((m % 1440) / 60)
  if (d > 0) return `${d} 天 ${h} 小时`
  if (h > 0) return `${h} 小时 ${m % 60} 分钟`
  return `${Math.max(1, m)} 分钟`
}

export function kindName(k: ItemKind) {
  return k === 'companion' ? '陪玩' : k === 'rental' ? '租号' : k === 'sale' ? '买号' : '代练'
}

// 订单状态文字；陪玩订单的“进行中”按是否已开始分成“待开始”和“陪玩中”
export function statusText(o: Pick<BoostOrder, 'status' | 'kind' | 'started_at'>) {
  if (o.kind === 'companion') {
    if (o.status === 'in_progress') return o.started_at ? '陪玩中' : '待开始'
    if (o.status === 'delivered') return '待确认'
  }
  if (o.kind === 'rental') {
    if (o.status === 'in_progress') return '租用中'
    if (o.status === 'delivered') return '待验号'
  }
  if (o.kind === 'sale' && o.status === 'delivered') return '待确认收货'

  return STATUS_TEXT[o.status] || o.status
}

// 订单内容一行：代练是“黄金 → 钻石”，陪玩和租号是“2 小时”，买号是“整号交易”
export function orderSpec(o: Pick<BoostOrder, 'kind' | 'from_rank' | 'to_rank' | 'steps'>) {
  if (o.kind === 'sale') return '整号交易'
  return o.kind === 'boost' ? `${o.from_rank} → ${o.to_rank}` : `${o.steps} 小时`
}

export const STATUS_TEXT: Record<BoostStatus, string> = {
  pending_payment: '待付款',
  waiting: '待接单',
  in_progress: '代练中',
  delivered: '待验收',
  completed: '已完成',
  disputed: '申诉中',
  refunding: '退款中',
  refunded: '已退款',
  closed: '已关闭',
}

// 需要买家动手的状态用强调色，其余用中性色
export function statusTone(s: BoostStatus): 'accent' | 'normal' | 'muted' {
  if (s === 'pending_payment' || s === 'delivered') return 'accent'
  if (s === 'closed' || s === 'refunded') return 'muted'
  return 'normal'
}

const ACTOR: Record<string, string> = { buyer: '你', booster: '打手', tenant: '商家', platform: '平台', system: '系统' }

const EVENT: Record<string, string> = {
  paid: '付款成功',
  assigned: '商家派单',
  accepted: '打手接单',
  started: '开始陪玩',
  returned: '提前归还账号',
  expired: '租期结束，账号已收回',
  deposit_claimed: '商家申请扣押金',
  deposit_released: '验号通过',
  rental_conflict: '账号已被别人买走或租走，自动退款',
  credential_viewed: '查看了账号',
  progress: '更新进度',
  delivered: '提交验收',
  confirmed: '确认完成',
  auto_confirmed: '超时自动确认完成',
  disputed: '发起申诉',
  refund_requested: '发起退款',
  refund_processing: '退款处理中',
  refunded: '退款成功',
  refund_failed: '退款失败，订单已恢复',
  resolved_release: '平台裁定：服务已完成',
}

// 陪玩订单里接单的人叫陪玩师，几条记录换个说法
const COMPANION_EVENT: Record<string, string> = {
  accepted: '陪玩师接单',
  delivered: '陪玩结束',
}

export function eventText(type: string, kind?: string) {
  return (kind === 'companion' && COMPANION_EVENT[type]) || EVENT[type] || type
}

export function actorText(role: string, viewer: 'buyer' | 'booster' = 'buyer', kind?: string) {
  if (role === viewer) return '你'
  if (role === 'buyer') return '买家'
  if (role === 'booster' && kind === 'companion') return '陪玩师'
  return ACTOR[role] || ''
}

// 后端操作记录里的金额写的是“1500 分”，展示时换成元
export function eventNote(note: string) {
  return (note || '').replace(/(\d+) 分/g, (_, c) => '¥' + yuan(Number(c)))
}

// 订单完成后 30 天内、还没评价过可以评价（和服务端规则一致）
export function canReview(o: Pick<BoostOrder, 'status' | 'reviewed' | 'finished_at'>) {
  if (o.status !== 'completed' || o.reviewed || !o.finished_at) return false
  return Date.now() - new Date(o.finished_at).getTime() < 30 * 24 * 3600 * 1000
}

// 服务端把手机号、微信号、QQ 号换成的文字（防止私下交易）
export const CONTACT_HIDDEN = '[联系方式已隐藏]'
