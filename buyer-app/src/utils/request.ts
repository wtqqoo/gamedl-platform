import { API_BASE } from '@/config'
import { auth, clearAuth, setTokens, type Tokens } from './auth'

export class ApiError extends Error {
  status: number
  // 后端在部分错误里带的机器可读代码，例如 wechat_oauth_required
  code: string
  constructor(status: number, message: string, code = '') {
    super(message)
    this.status = status
    this.code = code
  }
}

type Method = 'GET' | 'POST' | 'PUT' | 'DELETE'

interface Options {
  method?: Method
  data?: unknown
  // 不带登录信息（公开接口）。带了也没关系，但没登录时不会去刷新令牌。
  auth?: boolean
}

function raw(path: string, method: Method, data: unknown, token: string) {
  return new Promise<{ status: number; body: any }>((resolve, reject) => {
    uni.request({
      url: API_BASE + path,
      method,
      data: data as any,
      header: token ? { Authorization: 'Bearer ' + token } : {},
      success: (res) => resolve({ status: res.statusCode, body: res.data }),
      fail: () => reject(new ApiError(0, '网络连接失败，请稍后再试')),
    })
  })
}

// 同一时间只发一个刷新请求：刷新令牌只能用一次，并发刷新会把彼此作废。
let refreshing: Promise<boolean> | null = null

function refresh(): Promise<boolean> {
  if (!auth.refresh) return Promise.resolve(false)
  if (!refreshing) {
    const used = auth.refresh
    refreshing = raw('/auth/refresh', 'POST', { refresh_token: used }, '')
      .then((r) => {
        if (r.status === 200 && r.body && r.body.access_token) {
          setTokens(r.body as Tokens)
          return true
        }
        // 别的请求可能已经换过一对新令牌，只在仍是旧令牌时退出登录
        if (auth.refresh === used) clearAuth()
        return false
      })
      .catch(() => false)
      .finally(() => {
        refreshing = null
      })
  }
  return refreshing
}

export async function request<T = any>(path: string, opts: Options = {}): Promise<T> {
  const method = opts.method || 'GET'
  const useAuth = opts.auth !== false
  let r = await raw(path, method, opts.data, useAuth ? auth.access : '')
  if (r.status === 401 && useAuth && auth.refresh) {
    if (await refresh()) r = await raw(path, method, opts.data, auth.access)
  }
  if (r.status >= 200 && r.status < 300) return r.body as T
  const body = r.body && typeof r.body === 'object' ? r.body : {}
  if (r.status === 401) {
    clearAuth()
    // 被平台停用的账号：说清楚，免得一直以为是没登录
    throw new ApiError(401, body.code === 'account_disabled' ? '账号已被平台停用' : '请先登录', body.code ? String(body.code) : '')
  }
  const msg = body.error ? String(body.error) : '出错了，请稍后再试'
  throw new ApiError(r.status, msg, body.code ? String(body.code) : '')
}

export function toastError(e: unknown) {
  const msg = e instanceof Error ? e.message : '出错了，请稍后再试'
  uni.showToast({ title: msg, icon: 'none', duration: 2500 })
}
