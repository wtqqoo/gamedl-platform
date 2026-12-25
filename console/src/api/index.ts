// 后台用到的接口，字段说明见 server/docs/openapi.yaml。金额一律是分。
import { download, request, type Tokens } from './client'

// 登录第二步：验证码已发到 phone（打码），用 mfa_token 调 login2fa
export interface SecondFactor {
  second_factor: 'sms'
  mfa_token: string
  phone: string
  sent: boolean
}

export type Role = 'owner' | 'admin' | 'staff'

export interface User {
  id: number
  role: 'user' | 'platform_admin'
  phone?: string
  username?: string
  display_name?: string
}

export interface Tenant {
  id: number
  code: string
  name: string
  status: 'active' | 'suspended'
  commission_bps: number | null
  created_at: string
}

export interface Membership {
  tenant: Tenant
  role: Role
}

export interface Member {
  user_id: number
  role: Role
  display_name: string
  phone: string
  created_at: string
}

export interface Booster {
  id: number
  user_id: number
  tenant_id: number
  nickname: string
  status: 'active' | 'suspended'
  credit_score: number
  share_bps: number // 分成比例（万分比）：店铺到手收入里归打手的部分，接单时记到订单上
  avatar_url: string
  intro: string
  listed: boolean // 陪玩师主页公开在店铺页，买家可以点名。由打手自己在 App 里设置，店铺只能撤下
  created_at: string
}

// 打手收入：店铺到手（实收 - 平台抽佣）× 接单时的分成比例。只是店铺和打手之间的记账
export interface BoosterEarning {
  booster_id: number
  nickname: string
  status: Booster['status']
  share_bps: number
  unsettled_orders: number
  unsettled_cents: number
  settled_cents: number
  last_settled_at: string | null
}
export interface EarningOrder {
  id: number
  order_no: string
  kind: ItemKind
  title: string
  amount_cents: number // 实收（扣掉退款）
  income_cents: number // 店铺到手
  share_bps: number
  earning_cents: number
  settlement_id: number
  finished_at: string | null
}
export interface Settlement {
  id: number
  booster_id: number
  nickname: string
  order_count: number
  amount_cents: number
  note: string
  created_at: string
}

export interface Game {
  id: number
  code: string
  name: string
  attrs: { servers?: string[]; ranks?: string[] }
}

export interface Shop {
  id: number
  tenant_id: number
  slug: string
  name: string
  intro: string
  logo_url: string
  status: 'open' | 'closed'
  created_at: string
}

export interface ShopGame {
  id: number
  shop_id: number
  game: Game
  display_name: string
  cover_url: string
  sort: number
  boost_enabled: boolean
  companion_enabled: boolean
  rental_enabled: boolean
  sale_enabled: boolean
}

// boost 代练（按段位计价） / companion 陪玩（按小时计价） / rental 租号（按小时计价加押金） / sale 卖号（一口价）
export type ItemKind = 'boost' | 'companion' | 'rental' | 'sale'

export interface BoostItem {
  id: number
  shop_id: number
  game_id: number
  kind: ItemKind
  hour_price_cents: number
  min_hours: number
  max_hours: number
  deposit_cents: number
  has_account: boolean // 租号、卖号账号密码已保存（不返回内容）
  rented: boolean
  price_cents: number // 卖号一口价
  sold: boolean // 卖号已卖出或交易中
  // 只在发布或修改租号、卖号时传：账号密码
  account?: { account: string; password: string; note?: string }
  title: string
  description: string
  step_prices: Record<string, number>
  hours_per_step: number
  require_account: boolean
  active: boolean
  created_at: string
}

// 买家评价：订单完成后 1 到 5 星加文字，店铺可以回复一次
export interface Review {
  id: number
  order_id: number
  order_no?: string
  shop_id: number
  kind: ItemKind
  title: string
  rating: number
  content: string
  reply: string
  replied_at: string | null
  buyer_name: string
  created_at: string
  hidden?: boolean // 被平台按举报隐藏：店铺页不显示，不算评分
}

export type BoostStatus =
  | 'pending_payment'
  | 'waiting'
  | 'in_progress'
  | 'delivered'
  | 'completed'
  | 'disputed'
  | 'refunding'
  | 'refunded'
  | 'closed'

export interface BoostOrder {
  id: number
  order_no: string
  shop_id: number
  shop_name: string
  game_name: string
  kind: ItemKind
  buyer_id: number
  booster_id: number
  designated_booster_id: number // 买家点名的陪玩师，只能派给 Ta
  designated_nickname: string
  title: string
  server: string
  from_rank: string
  to_rank: string
  steps: number
  amount_cents: number
  deposit_cents: number // 租号押金，含在 amount_cents 里
  deposit_claim_cents: number
  refunded_cents: number
  commission_bps: number
  promised_hours: number
  buyer_note: string
  dispute_reason: string
  status: BoostStatus
  has_account: boolean
  paid_at: string | null
  accepted_at: string | null
  started_at: string | null
  deadline_at: string | null
  delivered_at: string | null
  auto_accept_at: string | null
  finished_at: string | null
  overdue: boolean
  created_at: string
}

export interface BoostEvent {
  id: number
  actor_role: 'buyer' | 'booster' | 'tenant' | 'platform' | 'system'
  type: string
  note: string
  images: string[] | null
  created_at: string
}

export interface BoostOrderDetail extends BoostOrder {
  events: BoostEvent[]
  review: Review | null
}

// 订单消息：买家、打手（陪玩师）、店铺在订单里沟通，平台只读
export interface OrderMessage {
  id: number
  sender_role: 'buyer' | 'booster' | 'shop'
  content: string
  images: string[]
  created_at: string
}
export interface MessagePage {
  items: OrderMessage[]
  open: boolean // 还能不能发（付款后到订单结束后 7 天）
}

export interface Wallet {
  pending_cents: number
  available_cents: number
  withdrawing_cents: number
}

export interface LedgerEntry {
  id: number
  bucket: string
  delta_cents: number
  balance_after: number
  kind: string
  ref_type: string
  ref_id: number
  memo: string
  created_at: string
}

export interface Withdrawal {
  id: number
  tenant_id: number
  amount_cents: number
  status: 'pending' | 'paying' | 'paid' | 'rejected'
  payee_channel: 'alipay' | 'bank'
  payee_name: string
  payee_account: string
  note: string
  review_note: string
  external_ref: string
  payout_no: string
  payout_attempts: number
  payout_error: string
  created_at: string
  reviewed_at: string | null
}

const items = <T>(p: Promise<{ items: T[] | null }>) => p.then((r) => r.items || [])

// 倒序翻页的列表：before 是上一页最后一条的 id
export interface OrderQuery {
  status?: BoostStatus[]
  keyword?: string
  tenant_id?: number
}
const qs = (params: Record<string, string | number | undefined>) => {
  const q = Object.entries(params)
    .filter(([, v]) => v !== undefined && v !== '' && v !== 0)
    .map(([k, v]) => `${k}=${encodeURIComponent(String(v))}`)
    .join('&')
  return q ? '?' + q : ''
}
const orderQS = (q: OrderQuery, before?: number) =>
  qs({ status: q.status?.join(','), keyword: q.keyword?.trim(), tenant_id: q.tenant_id, before_id: before })
const orderPage = (p: Promise<{ items: BoostOrder[] | null; has_more: boolean; counts: Record<string, number> | null }>) =>
  p.then((r) => ({ items: r.items || [], hasMore: r.has_more, counts: r.counts || {} }))
const withdrawalPage = (p: Promise<{ items: Withdrawal[] | null; has_more: boolean }>) => p.then((r) => ({ items: r.items || [], hasMore: r.has_more }))
// 流水接口没有 has_more：取满一页就当还有
const ENTRY_PAGE = 50
const entryPage = (p: Promise<{ items: LedgerEntry[] | null }>) => p.then((r) => ({ items: r.items || [], hasMore: (r.items || []).length === ENTRY_PAGE }))

export const api = {
  captcha: () => request<{ id: string; image: string }>('/auth/captcha', { auth: false }),
  sendCode: (phone: string, captchaToken: string) =>
    request<void>('/auth/sms/send', { method: 'POST', body: { phone, purpose: 'login', captcha_token: captchaToken }, auth: false }),
  smsLogin: (phone: string, code: string) => request<Tokens>('/auth/sms/login', { method: 'POST', body: { phone, code }, auth: false }),
  // 平台管理员密码正确时返回 202 和 mfa_token，要再走 login2fa
  login: (username: string, password: string) =>
    request<Tokens | SecondFactor>('/auth/login', { method: 'POST', body: { username, password }, auth: false }),
  login2fa: (mfaToken: string, code: string) => request<Tokens>('/auth/login/2fa', { method: 'POST', body: { mfa_token: mfaToken, code }, auth: false }),
  login2faResend: (mfaToken: string) => request<void>('/auth/login/2fa/resend', { method: 'POST', body: { mfa_token: mfaToken }, auth: false }),
  // 给自己手机发确认验证码（申请提现前）
  sendVerify: () => request<{ phone: string }>('/auth/sms/send-verify', { method: 'POST', body: {} }),
  logout: (refresh_token: string) => request<void>('/auth/logout', { method: 'POST', body: { refresh_token }, auth: false }),
  me: () => request<User>('/me'),
  myTenants: () => request<{ memberships: Membership[] | null }>('/me/tenants').then((r) => r.memberships || []),
  games: () => items(request<{ items: Game[] }>('/market/games', { auth: false })),

  unreadCount: () => request<{ count: number }>('/me/notifications/unread-count').then((r) => r.count),
  notifications: (unread = false, limit = 20) => items(request<{ items: Notice[] }>(`/me/notifications${qs({ unread: unread ? 1 : undefined, limit })}`)),
  // ids 为空表示全部标为已读
  markRead: (ids: number[] = []) => request<void>('/me/notifications/read', { method: 'POST', body: { ids } }),
}

// 站内通知（订单事件等），后台顶栏的铃铛用
export interface Notice {
  id: number
  kind: string
  title: string
  body: string
  ref_type: string
  ref_id: number
  read_at?: string
  created_at: string
}

// 操作日志：后台动钱、改权限、改设置的操作
export interface AuditLog {
  id: number
  actor_id: number
  actor_name: string
  actor_role: 'platform' | 'owner' | 'admin' | 'staff'
  tenant_id: number | null
  tenant_name?: string
  action: string
  target_type: string
  target_id: string
  ref: string
  summary: string
  detail?: Record<string, unknown>
  ip?: string
  created_at: string
}

export interface AuditPage {
  items: AuditLog[]
  hasMore: boolean
  actions: Record<string, string>
}

const auditPage = (p: Promise<{ items: AuditLog[] | null; has_more: boolean; actions: Record<string, string> }>): Promise<AuditPage> =>
  p.then((r) => ({ items: r.items || [], hasMore: r.has_more, actions: r.actions || {} }))

// 商家群机器人推送设置
export interface WebhookSettings {
  configured: boolean
  platform?: 'wecom' | 'dingtalk' | 'feishu'
  url_masked?: string
  updated_at?: string
  keyword: string
  recent: WebhookPush[]
}

export interface WebhookPush {
  id: number
  kind: string
  text: string
  status: 'pending' | 'sent' | 'failed'
  attempts: number
  last_error?: string
  created_at: string
  sent_at?: string
}

// 租户后台：/console/tenants/{tid}
export function tenantApi(tid: number) {
  const t = `/console/tenants/${tid}`
  return {
    info: () => request<{ tenant: Tenant; my_role: Role; effective_commission_bps: number }>(t),
    dashboard: (days: number) => request<Dashboard>(`${t}/dashboard?days=${days}`),

    orders: (q: OrderQuery, before?: number) => orderPage(request(`${t}/boost-orders${orderQS(q, before)}`)),
    order: (id: number) => request<BoostOrderDetail>(`${t}/boost-orders/${id}`),
    assign: (id: number, booster_id: number) => request<BoostOrder>(`${t}/boost-orders/${id}/assign`, { method: 'POST', body: { booster_id } }),
    reviews: (before?: number) =>
      request<{ items: Review[] | null; has_more: boolean }>(`${t}/reviews${qs({ before_id: before })}`).then((r) => ({ items: r.items || [], hasMore: r.has_more })),
    replyReview: (id: number, reply: string) => request<Review>(`${t}/reviews/${id}/reply`, { method: 'POST', body: { reply } }),
    releaseDeposit: (id: number) => request<BoostOrder>(`${t}/boost-orders/${id}/release-deposit`, { method: 'POST', body: {} }),
    claimDeposit: (id: number, amount_cents: number, note: string, images: string[] = []) =>
      request<BoostOrder>(`${t}/boost-orders/${id}/claim-deposit`, { method: 'POST', body: { amount_cents, note, images } }),
    refund: (id: number, amount_cents: number, note: string, images: string[] = []) =>
      request<BoostOrder>(`${t}/boost-orders/${id}/refund`, { method: 'POST', body: { amount_cents, note, images } }),
    messages: (id: number, after = 0) => request<MessagePage>(`${t}/boost-orders/${id}/messages${qs({ after: after || undefined })}`),
    sendMessage: (id: number, content: string, images: string[] = []) =>
      request<OrderMessage>(`${t}/boost-orders/${id}/messages`, { method: 'POST', body: { content, images } }),

    items: () => items(request<{ items: BoostItem[] }>(`${t}/boost-items`)),
    createItem: (body: Partial<BoostItem>) => request<BoostItem>(`${t}/boost-items`, { method: 'POST', body }),
    updateItem: (id: number, body: Partial<BoostItem>) => request<BoostItem>(`${t}/boost-items/${id}`, { method: 'PUT', body }),

    shops: () => items(request<{ items: Shop[] }>(`${t}/shops`)),
    createShop: (body: Partial<Shop>) => request<Shop>(`${t}/shops`, { method: 'POST', body }),
    updateShop: (sid: number, body: Partial<Shop>) => request<Shop>(`${t}/shops/${sid}`, { method: 'PUT', body }),
    shopGames: (sid: number) => items(request<{ items: ShopGame[] }>(`${t}/shops/${sid}/games`)),
    setShopGame: (sid: number, gid: number, body: Partial<ShopGame>) =>
      request<ShopGame>(`${t}/shops/${sid}/games/${gid}`, { method: 'PUT', body }),
    removeShopGame: (sid: number, gid: number) => request<void>(`${t}/shops/${sid}/games/${gid}`, { method: 'DELETE' }),

    boosters: () => items(request<{ items: Booster[] }>(`${t}/boosters`)),
    addBooster: (phone: string, nickname: string) => request<Booster>(`${t}/boosters`, { method: 'POST', body: { phone, nickname } }),
    setBooster: (bid: number, status: Booster['status']) => request<Booster>(`${t}/boosters/${bid}`, { method: 'PATCH', body: { status } }),
    setBoosterShare: (bid: number, share_bps: number) => request<Booster>(`${t}/boosters/${bid}`, { method: 'PATCH', body: { share_bps } }),
    hideBooster: (bid: number) => request<Booster>(`${t}/boosters/${bid}`, { method: 'PATCH', body: { listed: false } }),
    earnings: () => items(request<{ items: BoosterEarning[] }>(`${t}/booster-earnings`)),
    unsettled: (bid: number) => items(request<{ items: EarningOrder[] }>(`${t}/booster-earnings/${bid}/orders`)),
    settle: (booster_id: number, expected_cents: number, note: string) =>
      request<Settlement>(`${t}/booster-settlements`, { method: 'POST', body: { booster_id, expected_cents, note } }),
    settlements: (before?: number) =>
      request<{ items: Settlement[] | null; has_more: boolean }>(`${t}/booster-settlements${qs({ before_id: before })}`).then((r) => ({ items: r.items || [], hasMore: r.has_more })),

    members: () => items(request<{ items: Member[] }>(`${t}/members`)),
    putMember: (phone: string, role: Role) => request<void>(`${t}/members`, { method: 'PUT', body: { phone, role } }),
    removeMember: (uid: number) => request<void>(`${t}/members/${uid}`, { method: 'DELETE' }),

    webhook: () => request<WebhookSettings>(`${t}/webhook`),
    saveWebhook: (url: string) => request<WebhookSettings>(`${t}/webhook`, { method: 'PUT', body: { url } }),
    removeWebhook: () => request<void>(`${t}/webhook`, { method: 'DELETE' }),
    testWebhook: () => request<void>(`${t}/webhook/test`, { method: 'POST' }),

    auditLogs: (action?: string, before?: number) => auditPage(request(`${t}/audit-logs${qs({ action, before_id: before })}`)),
    // from、to 是北京时间的日期（YYYY-MM-DD），都含
    exportBook: (from: string, to: string) => download(`${t}/export${qs({ from, to })}`, `对账表_${from}至${to}.xlsx`),

    wallet: () => request<Wallet>(`${t}/wallet`),
    entries: (before?: number) => entryPage(request(`${t}/wallet/entries${qs({ limit: ENTRY_PAGE, before_id: before })}`)),
    withdrawals: (before?: number) => withdrawalPage(request(`${t}/withdrawals${qs({ before_id: before })}`)),
    withdraw: (body: { amount_cents: number; payee_channel: string; payee_name: string; payee_account: string; note?: string; sms_code: string }) =>
      request<Withdrawal>(`${t}/withdrawals`, { method: 'POST', body }),
  }
}

export type TenantApi = ReturnType<typeof tenantApi>

export interface LedgerSummary {
  tenant_pending_cents: number
  tenant_available_cents: number
  tenant_withdrawing_cents: number
  commission_cents: number
  held_cents: number
  balanced: boolean
}

export interface DashboardDay {
  date: string
  orders: number
  gmv_cents: number
  refund_cents: number
  commission_cents: number
  income_cents: number
}

// 运营看板：最近 days 天（北京时间，含今天）。todo 是当前待办，不随天数变
export interface Dashboard {
  days: number
  from: string
  to: string
  totals: {
    orders: number
    gmv_cents: number
    refund_cents: number
    commission_cents: number
    income_cents: number
    buyers: number
    completed: number
    withdraw_paid_cents: number
    withdraw_paid_count: number
  }
  daily: DashboardDay[]
  top_tenants: { tenant_id: number; name: string; orders: number; gmv_cents: number }[]
  top_boosters: { booster_id: number; nickname: string; completed: number; amount_cents: number }[]
  todo: { disputed: number; waiting: number; overdue: number; withdrawals_pending: number; withdrawals_paying: number; reports?: number }
}

// 平台后台：/admin，需要平台管理员
// 商家入驻申请（平台后台带申请人手机号）
export interface MerchantApplication {
  id: number
  user_id: number
  phone: string
  shop_name: string
  contact_name: string
  game_ids: number[]
  kinds: ItemKind[]
  intro: string
  images: string[]
  status: 'pending' | 'approved' | 'rejected'
  reject_reason: string
  tenant_id: number
  reviewed_at: string | null
  created_at: string
}

export const adminApi = {
  dashboard: (days: number) => request<Dashboard>(`/admin/dashboard?days=${days}`),
  auditLogs: (q: { action?: string; tenant_id?: number }, before?: number) => auditPage(request(`/admin/audit-logs${qs({ ...q, before_id: before })}`)),
  exportBook: (from: string, to: string, tenant_id?: number) => download(`/admin/export${qs({ from, to, tenant_id })}`, `对账表_${from}至${to}.xlsx`),
  tenants: () => request<{ items: Tenant[] | null; default_commission_bps: number }>('/admin/tenants').then((r) => ({ items: r.items || [], defaultBps: r.default_commission_bps })),
  createTenant: (body: { code: string; name: string; owner_phone: string }) => request<Tenant>('/admin/tenants', { method: 'POST', body }),
  patchTenant: (tid: number, body: { status?: Tenant['status']; commission_bps?: number }) => request<Tenant>(`/admin/tenants/${tid}`, { method: 'PATCH', body }),

  games: () => items(request<{ items: (Game & { icon_url: string; active: boolean; sort: number })[] }>('/admin/games')),
  applications: (status: MerchantApplication['status'] | '', before?: number) =>
    request<{ items: MerchantApplication[] | null; has_more: boolean }>(`/admin/merchant-applications${qs({ status, before_id: before })}`).then((r) => ({
      items: r.items || [],
      hasMore: r.has_more,
    })),
  approveApplication: (id: number, body: { code: string; name?: string; commission_bps?: number }) =>
    request<MerchantApplication>(`/admin/merchant-applications/${id}/approve`, { method: 'POST', body }),
  rejectApplication: (id: number, reason: string) => request<MerchantApplication>(`/admin/merchant-applications/${id}/reject`, { method: 'POST', body: { reason } }),
  createGame: (body: Record<string, unknown>) => request<Game>('/admin/games', { method: 'POST', body }),
  updateGame: (gid: number, body: Record<string, unknown>) => request<Game>(`/admin/games/${gid}`, { method: 'PUT', body }),

  orders: (q: OrderQuery, before?: number) => orderPage(request(`/admin/boost-orders${orderQS(q, before)}`)),
  order: (id: number) => request<BoostOrderDetail>(`/admin/boost-orders/${id}`),
  messages: (id: number, after = 0) => request<MessagePage>(`/admin/boost-orders/${id}/messages${qs({ after: after || undefined })}`),
  resolve: (id: number, refund_cents: number, note: string, images: string[] = []) =>
    request<BoostOrder>(`/admin/boost-orders/${id}/resolve`, { method: 'POST', body: { refund_cents, note, images } }),

  withdrawals: (status: Withdrawal['status'], before?: number) =>
    request<{ items: Withdrawal[] | null; has_more: boolean; payout_channels: string[] | null }>(`/admin/withdrawals${qs({ status, before_id: before })}`).then((r) => ({
      items: r.items || [],
      hasMore: r.has_more,
      payoutChannels: r.payout_channels || [],
    })),
  payout: (id: number, note: string) => request<Withdrawal>(`/admin/withdrawals/${id}/payout`, { method: 'POST', body: { note } }),
  approve: (id: number, external_ref: string, note: string) => request<Withdrawal>(`/admin/withdrawals/${id}/approve`, { method: 'POST', body: { external_ref, note } }),
  reject: (id: number, note: string) => request<Withdrawal>(`/admin/withdrawals/${id}/reject`, { method: 'POST', body: { note } }),
  reports: (status: '' | 'pending' | 'handled', before?: number) =>
    request<{ items: Report[]; has_more: boolean; pending: number; reasons: Record<string, string> }>(`/admin/reports${qs({ status: status || undefined, before_id: before })}`).then(
      (r) => ({ items: r.items, hasMore: r.has_more, pending: r.pending, reasons: r.reasons }),
    ),
  handleReport: (id: number, body: { result: 'resolved' | 'dismissed'; action: ReportAction; note: string }) =>
    request<Report>(`/admin/reports/${id}/handle`, { method: 'POST', body }),

  summary: () => request<LedgerSummary>('/admin/ledger/summary'),
  entries: (before?: number) => entryPage(request(`/admin/ledger/entries${qs({ limit: ENTRY_PAGE, before_id: before })}`)),
}

// 举报：买家举报店铺、商品或评价，平台处理。target_title 是举报时的样子
export type ReportAction = '' | 'item_off' | 'review_hide'
export interface Report {
  id: number
  target_type: 'shop' | 'item' | 'review'
  target_id: number
  target_title: string
  tenant_id: number
  shop_id: number
  shop_name: string
  shop_slug: string
  reason: string
  detail: string
  images: string[]
  status: 'pending' | 'resolved' | 'dismissed'
  action: ReportAction
  note: string
  reporter_phone: string
  handled_at: string | null
  created_at: string
}
