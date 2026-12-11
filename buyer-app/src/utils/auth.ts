import { reactive } from 'vue'

export interface User {
  id: number
  role: string
  username?: string
  phone?: string
  email?: string
  display_name?: string
  has_password?: boolean
}

export interface Tokens {
  access_token: string
  refresh_token: string
  expires_in: number
}

const KEY = 'buyer.auth'

interface Saved {
  access: string
  refresh: string
  user: User | null
}

function load(): Saved {
  try {
    const v = uni.getStorageSync(KEY)
    if (v && typeof v === 'object' && v.access) return v as Saved
  } catch (e) {
    // 读不到就当没登录
  }
  return { access: '', refresh: '', user: null }
}

// 全局登录状态：页面直接读 auth.user 判断是否登录。
export const auth = reactive(load())

function save() {
  try {
    uni.setStorageSync(KEY, { access: auth.access, refresh: auth.refresh, user: auth.user })
  } catch (e) {
    // 存不下也不影响本次使用
  }
}

export function setTokens(t: Tokens) {
  auth.access = t.access_token
  auth.refresh = t.refresh_token
  save()
}

export function setUser(u: User | null) {
  auth.user = u
  save()
}

export function clearAuth() {
  auth.access = ''
  auth.refresh = ''
  auth.user = null
  try {
    uni.removeStorageSync(KEY)
  } catch (e) {
    // 忽略
  }
}

export function isLoggedIn() {
  return !!auth.refresh
}

export function displayName(u: User | null) {
  if (!u) return ''
  if (u.display_name) return u.display_name
  if (u.phone) return maskPhone(u.phone)
  return u.username || '用户'
}

export function maskPhone(p: string) {
  return p.length === 11 ? p.slice(0, 3) + '****' + p.slice(7) : p
}
