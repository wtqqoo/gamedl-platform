// 买家端用到的后端接口，字段说明见 server/docs/openapi.yaml。金额一律是分。
import { request } from '@/utils/request'
import { orderQuery, type Page } from '@/utils/paged'
import type { Tokens, User } from '@/utils/auth'

export interface GameAttrs {
  servers?: string[]
  ranks?: string[]
}

export interface Game {
  id: number
  code: string
  name: string
  icon_url: string
  attrs: GameAttrs
}

export interface Shop {
  id: number
  tenant_id: number
  slug: string
  name: string
  intro: string
  logo_url: string
  status: string
}

export interface ShopGame {
  id: number
  game: Game
  display_name: string
  cover_url: string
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
  has_account: boolean
  rented: boolean // 租号正在出租中
  price_cents: number // 卖号一口价
  sold: boolean
  title: string
  description: string
  step_prices: Record<string, number>
  hours_per_step: number
  require_account: boolean
  active: boolean
}

// 首页跨店铺列表里的商品，带上所属店铺
export interface MarketItem extends BoostItem {
  shop: { slug: string; name: string; logo_url: string; rating: ReviewSummary }
}

export interface Quote {
  from_rank: string
  to_rank: string
  steps: number
  amount_cents: number
  promised_hours: number
  deposit_cents: number
  breakdown: { from: string; to: string; cents: number }[]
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
  reviewed: boolean
  designated_booster_id: number // 买家点名的陪玩师，0 表示没点名
  designated_nickname: string
  id: number
  order_no: string
  shop_id: number
  shop_name: string
  game_name: string
  item_id: number
  kind: ItemKind
  title: string
  server: string
  from_rank: string
  to_rank: string
  steps: number
  amount_cents: number
  deposit_cents: number // 租号押金，含在 amount_cents 里
  deposit_claim_cents: number
  refunded_cents: number
  promised_hours: number
  buyer_note: string
  dispute_reason: string
  status: BoostStatus
  pay_status: string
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

export interface Review {
  id: number
  order_id: number
  shop_id: number
  kind: ItemKind
  title: string
  rating: number
  content: string
  reply: string
  replied_at: string | null
  buyer_name: string
  created_at: string
}

// 店铺评分：avg 保留一位小数，good_rate 是 4 星及以上的百分比
export interface ReviewSummary {
  count: number
  avg: number
  good_rate: number
}

export interface Notification {
  id: number
  kind: string
  title: string
  body: string
  ref_type: string
  ref_id: number
  read_at: string | null
  created_at: string
}

export interface Booster {
  id: number
  tenant_id: number
  nickname: string
  status: 'active' | 'suspended'
  credit_score: number
  share_bps: number
  avatar_url: string
  intro: string
  listed: boolean // 主页公开在店铺页，接受买家点名
}

// 店铺页上展示的陪玩师
export interface Companion {
  id: number
  nickname: string
  avatar_url: string
  intro: string
  completed: number
  rating_avg: number
  rating_count: number
}

// 打手收入：店铺到手（实收扣掉平台抽佣）× 接单时的分成比例；店铺线下打款后登记结算
export interface EarningOrder {
  id: number
  order_no: string
  kind: ItemKind
  title: string
  amount_cents: number
  income_cents: number
  share_bps: number
  earning_cents: number
  settlement_id: number // 0 是还没结算
  finished_at: string | null
}
export interface Settlement {
  id: number
  order_count: number
  amount_cents: number
  note: string
  created_at: string
}
export interface MyEarnings {
  share_bps: number
  unsettled_orders: number
  unsettled_cents: number
  settled_cents: number
  orders: EarningOrder[]
  settlements: Settlement[]
}

export interface Membership {
  tenant: { id: number; code: string; name: string; status: string }
  role: 'owner' | 'admin' | 'staff'
}

export interface Credential {
  account: string
  password: string
  note?: string
}

export interface UploadForm {
  url: string
  fields: Record<string, string>
  file_url: string
  max_bytes: number
}

export interface PayOrder {
  order_no: string
  amount_cents: number
  status: string
  expires_at: string
}

export interface Prepay {
  order: PayOrder
  prepay: { channel: string; params: Record<string, any> }
}

export type CodePurpose = 'login' | 'delete_account' | 'bind_phone'

// 订单消息
export type MsgRole = 'buyer' | 'booster'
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
const msgPath = (as: MsgRole, id: number) => (as === 'buyer' ? `/me/boost-orders/${id}/messages` : `/booster/orders/${id}/messages`)

// 商家入驻申请
export interface MerchantApplication {
  id: number
  shop_name: string
  contact_name: string
  game_ids: number[]
  kinds: ItemKind[]
  intro: string
  images: string[]
  status: 'pending' | 'approved' | 'rejected'
  reject_reason: string
  reviewed_at: string | null
  created_at: string
}
export interface ApplyInput {
  shop_name: string
  contact_name: string
  game_ids: number[]
  kinds: ItemKind[]
  intro: string
  images: string[]
}

export const api = {
  // 账号
  captcha: () => request<{ id: string; image: string }>('/auth/captcha', { auth: false }),
  sendCode: (phone: string, captchaToken: string, purpose: CodePurpose = 'login') =>
    request<void>('/auth/sms/send', { method: 'POST', data: { phone, purpose, captcha_token: captchaToken }, auth: false }),
  deletionCheck: () => request<{ ok: boolean; reason?: string }>('/auth/delete-account'),
  deleteAccount: (code: string) => request<void>('/auth/delete-account', { method: 'POST', data: { code } }),
  smsLogin: (phone: string, code: string) =>
    request<Tokens & { created?: boolean }>('/auth/sms/login', { method: 'POST', data: { phone, code }, auth: false }),
  passwordLogin: (username: string, password: string) =>
    request<Tokens>('/auth/login', { method: 'POST', data: { username, password }, auth: false }),
  logout: (refresh_token: string) => request<void>('/auth/logout', { method: 'POST', data: { refresh_token }, auth: false }),
  // 改密码和退出所有设备都会让这台设备的登录也失效
  changePassword: (old_password: string, new_password: string) =>
    request<void>('/auth/password', { method: 'POST', data: { old_password, new_password } }),
  logoutAll: () => request<void>('/auth/logout-all', { method: 'POST', data: {} }),
  // 换绑手机号：验证码发到新手机号（用途 bind_phone）
  // 已经绑定手机号的，还要发到原手机号的确认验证码 verifyCode（sendVerify 发）
  bindPhone: (phone: string, code: string, verifyCode = '') =>
    request<User>('/auth/contact', { method: 'POST', data: { kind: 'phone', value: phone, code, verify_code: verifyCode } }),
  sendVerify: () => request<{ phone: string }>('/auth/sms/send-verify', { method: 'POST', data: {} }),
  me: () => request<User>('/me'),
  myTenants: () => request<{ memberships: Membership[]; booster: Booster | null }>('/me/tenants'),
  uploadForm: (purpose: 'evidence' | 'shop', content_type: string) =>
    request<UploadForm>('/uploads', { method: 'POST', data: { purpose, content_type } }),

  // 大市场
  games: () => request<{ items: Game[] }>('/market/games', { auth: false }),
  gameShops: (code: string) => request<{ game: Game; items: Shop[] }>(`/market/games/${encodeURIComponent(code)}/shops`, { auth: false }),
  // 跨店铺逛某个游戏的陪玩、租号或买号；sort 为空时新发布的在前
  browse: (code: string, q: { kind: ItemKind; sort?: string; q?: string; offset?: number; limit?: number }) =>
    request<{ items: MarketItem[]; has_more: boolean }>(
      `/market/games/${encodeURIComponent(code)}/boost-items?` +
        Object.entries(q)
          .filter(([, v]) => v !== undefined && v !== '')
          .map(([k, v]) => `${k}=${encodeURIComponent(String(v))}`)
          .join('&'),
      { auth: false },
    ),
  shop: (slug: string) => request<{ shop: Shop; games: ShopGame[] }>(`/market/shops/${encodeURIComponent(slug)}`, { auth: false }),
  shopItems: (slug: string, game?: string) =>
    request<{ items: BoostItem[] }>(
      `/market/shops/${encodeURIComponent(slug)}/boost-items` + (game ? `?game=${encodeURIComponent(game)}` : ''),
      { auth: false },
    ),
  quote: (item_id: number, from_rank: string, to_rank: string) =>
    request<Quote>('/market/boost/quote', { method: 'POST', data: { item_id, from_rank, to_rank }, auth: false }),
  quoteHours: (item_id: number, hours: number) =>
    request<Quote>('/market/boost/quote', { method: 'POST', data: { item_id, hours }, auth: false }),

  // 代练订单
  createOrder: (data: {
    item_id: number
    server?: string
    from_rank?: string
    to_rank?: string
    hours?: number
    account?: { account: string; password: string; note?: string }
    note?: string
    booster_id?: number // 陪玩点名
  }) => request<BoostOrder>('/market/boost/orders', { method: 'POST', data }),
  shopCompanions: (slug: string) =>
    request<{ items: Companion[] }>(`/market/shops/${encodeURIComponent(slug)}/companions`, { auth: false }),
  // 倒序翻页，status 可以传多个；counts 是各状态的订单数
  myOrders: (status?: readonly BoostStatus[], before?: number) => request<Page<BoostOrder>>('/me/boost-orders' + orderQuery(status, before)),
  myOrder: (id: number) => request<BoostOrderDetail>(`/me/boost-orders/${id}`),
  confirm: (id: number) => request<BoostOrder>(`/me/boost-orders/${id}/confirm`, { method: 'POST', data: {} }),
  review: (id: number, rating: number, content: string) =>
    request<Review>(`/me/boost-orders/${id}/review`, { method: 'POST', data: { rating, content } }),
  shopReviews: (slug: string, before = 0) =>
    request<{ summary?: ReviewSummary; items: Review[]; has_more: boolean }>(
      `/market/shops/${encodeURIComponent(slug)}/reviews?limit=10` + (before ? `&before_id=${before}` : ''),
      { auth: false },
    ),
  shopRatings: (ids: number[]) =>
    request<{ ratings: Record<string, ReviewSummary> }>(`/market/shop-ratings?ids=${ids.join(',')}`, { auth: false }),
  cancel: (id: number) => request<BoostOrder>(`/me/boost-orders/${id}/cancel`, { method: 'POST', data: {} }),
  rentalAccount: (id: number) => request<Credential>(`/me/boost-orders/${id}/account`),
  returnRental: (id: number) => request<BoostOrder>(`/me/boost-orders/${id}/return`, { method: 'POST', data: {} }),
  dispute: (id: number, note: string, images: string[] = []) =>
    request<BoostOrder>(`/me/boost-orders/${id}/dispute`, { method: 'POST', data: { note, images } }),

  // 订单消息：as 是以谁的身份（买家或打手）；after 之后的用于轮询
  messages: (as: MsgRole, id: number, after = 0) => request<MessagePage>(msgPath(as, id) + (after ? `?after=${after}` : '')),
  sendMessage: (as: MsgRole, id: number, content: string, images: string[] = []) =>
    request<OrderMessage>(msgPath(as, id), { method: 'POST', data: { content, images } }),

  // 打手
  pool: () => request<{ items: BoostOrder[] }>('/booster/pool'),
  tasks: (status?: readonly BoostStatus[], before?: number) => request<Page<BoostOrder>>('/booster/orders' + orderQuery(status, before)),
  task: (id: number) => request<BoostOrderDetail>(`/booster/orders/${id}`),
  accept: (id: number) => request<BoostOrder>(`/booster/orders/${id}/accept`, { method: 'POST', data: {} }),
  credential: (id: number) => request<Credential>(`/booster/orders/${id}/credential`),
  progress: (id: number, note: string, images: string[]) =>
    request<BoostOrder>(`/booster/orders/${id}/progress`, { method: 'POST', data: { note, images } }),
  myApplication: () => request<{ application: MerchantApplication | null }>('/me/merchant-application').then((r) => r.application),
  apply: (data: ApplyInput) => request<MerchantApplication>('/me/merchant-application', { method: 'POST', data }),
  myEarnings: () => request<MyEarnings>('/booster/earnings'),
  setProfile: (data: { avatar_url: string; intro: string; listed: boolean }) =>
    request<Booster>('/booster/profile', { method: 'PUT', data }),
  start: (id: number) => request<BoostOrder>(`/booster/orders/${id}/start`, { method: 'POST', data: {} }),
  deliver: (id: number, note: string, images: string[]) =>
    request<BoostOrder>(`/booster/orders/${id}/deliver`, { method: 'POST', data: { note, images } }),

  // 支付
  channels: () => request<{ channels: string[] }>('/pay/products'),
  pay: (no: string, channel: string, scene = '', returnPath = '') =>
    request<Prepay>(`/pay/orders/${encodeURIComponent(no)}/pay`, { method: 'POST', data: { channel, scene, return_path: returnPath } }),
  payOrder: (no: string, sync = false) => request<PayOrder>(`/pay/orders/${encodeURIComponent(no)}` + (sync ? '?sync=1' : '')),
  // 公众号网页授权地址（微信里付款前拿 OpenID），授权完回到 returnPath
  wechatOAuthURL: (returnPath: string) => request<{ url: string }>('/wechat/oauth/url', { method: 'POST', data: { return_path: returnPath } }),
  mockConfirm: (no: string) => request<PayOrder>(`/pay/mock/${encodeURIComponent(no)}/confirm`, { method: 'POST', data: {} }),

  // 通知
  notifications: () => request<{ items: Notification[] }>('/me/notifications?limit=50'),
  unreadCount: () => request<{ count: number }>('/me/notifications/unread-count'),
  markRead: (ids?: number[]) => request<void>('/me/notifications/read', { method: 'POST', data: ids ? { ids } : {} }),
}
