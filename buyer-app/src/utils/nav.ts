import { isLoggedIn } from './auth'

export const TABS = [
  { key: 'home', text: '首页', url: '/pages/index/index' },
  { key: 'orders', text: '订单', url: '/pages/orders/list' },
  { key: 'messages', text: '消息', url: '/pages/messages/list' },
  { key: 'me', text: '我的', url: '/pages/me/me' },
] as const

export type TabKey = (typeof TABS)[number]['key']

export function go(url: string) {
  uni.navigateTo({ url })
}

// 切换主栏目：清掉页面栈，避免来回切换后返回键越积越深
export function switchTab(url: string) {
  uni.reLaunch({ url })
}

export function back() {
  if (getCurrentPages().length > 1) uni.navigateBack()
  else uni.reLaunch({ url: '/pages/index/index' })
}

function currentUrl() {
  const pages = getCurrentPages()
  const p = pages[pages.length - 1] as any
  if (!p) return '/pages/index/index'
  const q = p.options || p.$page?.options || {}
  const qs = Object.keys(q)
    .map((k) => `${k}=${encodeURIComponent(q[k])}`)
    .join('&')
  return '/' + p.route + (qs ? '?' + qs : '')
}

export function goLogin() {
  uni.navigateTo({ url: '/pages/login/login?redirect=' + encodeURIComponent(currentUrl()) })
}

// 没登录就去登录页，登录后回到当前页
export function requireLogin() {
  if (isLoggedIn()) return true
  goLogin()
  return false
}
