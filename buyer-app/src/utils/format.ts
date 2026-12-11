import type { BoostStatus } from '@/api'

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
  credential_viewed: '打手查看了账号',
  progress: '更新进度',
  delivered: '提交验收',
  confirmed: '确认完成',
  auto_confirmed: '超时自动确认完成',
  disputed: '发起申诉',
  refund_requested: '发起退款',
  refund_processing: '退款处理中',
  refunded: '退款成功',
  refund_failed: '退款失败，订单已恢复',
  resolved_release: '平台裁定：代练已完成',
}

export function eventText(type: string) {
  return EVENT[type] || type
}

export function actorText(role: string, viewer: 'buyer' | 'booster' = 'buyer') {
  if (role === viewer) return '你'
  if (role === 'buyer') return '买家'
  return ACTOR[role] || ''
}

// 后端操作记录里的金额写的是“1500 分”，展示时换成元
export function eventNote(note: string) {
  return (note || '').replace(/(\d+) 分/g, (_, c) => '¥' + yuan(Number(c)))
}
