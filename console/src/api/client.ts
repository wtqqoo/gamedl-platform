// 统一请求：带登录令牌，过期时自动刷新一次（刷新令牌只能用一次，所以并发请求共用同一次刷新）
const BASE = '/api/v1'
const KEY = 'console.auth'

export interface Tokens {
  access_token: string
  refresh_token: string
  expires_in: number
}

interface Saved {
  access: string
  refresh: string
}

function load(): Saved {
  try {
    const v = JSON.parse(localStorage.getItem(KEY) || 'null')
    if (v && v.refresh) return v
  } catch {
    // 读不到就当没登录
  }
  return { access: '', refresh: '' }
}

let saved = load()
const listeners = new Set<() => void>()

export function onAuthChange(fn: () => void) {
  listeners.add(fn)
  return () => {
    listeners.delete(fn)
  }
}

function persist(next: Saved) {
  saved = next
  try {
    if (next.refresh) localStorage.setItem(KEY, JSON.stringify(next))
    else localStorage.removeItem(KEY)
  } catch {
    // 忽略
  }
  listeners.forEach((fn) => fn())
}

export const isLoggedIn = () => !!saved.refresh
export const setTokens = (t: Tokens) => persist({ access: t.access_token, refresh: t.refresh_token })
export const clearTokens = () => persist({ access: '', refresh: '' })
export const refreshToken = () => saved.refresh

export class ApiError extends Error {
  status: number
  constructor(status: number, message: string) {
    super(message)
    this.status = status
  }
}

async function raw(path: string, method: string, body: unknown, token: string) {
  const headers: Record<string, string> = {}
  if (body !== undefined) headers['Content-Type'] = 'application/json'
  if (token) headers.Authorization = 'Bearer ' + token
  let res: Response
  try {
    res = await fetch(BASE + path, { method, headers, body: body === undefined ? undefined : JSON.stringify(body) })
  } catch {
    throw new ApiError(0, '网络连接失败，请稍后再试')
  }
  const text = await res.text()
  let data: any = null
  try {
    data = text ? JSON.parse(text) : null
  } catch {
    data = null
  }
  return { status: res.status, data, rid: res.headers.get('X-Request-Id') || '' }
}

let refreshing: Promise<boolean> | null = null

function refresh() {
  if (!saved.refresh) return Promise.resolve(false)
  if (!refreshing) {
    const used = saved.refresh
    refreshing = raw('/auth/refresh', 'POST', { refresh_token: used }, '')
      .then((r) => {
        if (r.status === 200 && r.data?.access_token) {
          setTokens(r.data)
          return true
        }
        if (saved.refresh === used) clearTokens()
        return false
      })
      .catch(() => false)
      .finally(() => {
        refreshing = null
      })
  }
  return refreshing
}

export async function request<T = any>(path: string, opts: { method?: string; body?: unknown; auth?: boolean } = {}): Promise<T> {
  const method = opts.method || 'GET'
  const useAuth = opts.auth !== false
  let r = await raw(path, method, opts.body, useAuth ? saved.access : '')
  if (r.status === 401 && useAuth && saved.refresh && (await refresh())) {
    r = await raw(path, method, opts.body, saved.access)
  }
  if (r.status >= 200 && r.status < 300) return r.data as T
  if (r.status === 401 && useAuth) clearTokens()
  let msg = r.data?.error ? String(r.data.error) : '出错了，请稍后再试'
  // 服务器出错时带上编号（响应头 X-Request-Id），截图反馈后能在日志里直接找到这次请求
  if (r.status >= 500 && r.rid) msg += `（编号 ${r.rid}）`
  throw new ApiError(r.status, msg)
}

// download 取一个文件（例如 Excel 对账表）并让浏览器保存。出错时服务器返回 JSON，抛出里面的错误。
export async function download(path: string, fallbackName: string) {
  const get = () =>
    fetch(BASE + path, { headers: saved.access ? { Authorization: 'Bearer ' + saved.access } : {} }).catch(() => {
      throw new ApiError(0, '网络连接失败，请稍后再试')
    })
  let res = await get()
  if (res.status === 401 && saved.refresh && (await refresh())) res = await get()
  if (!res.ok) {
    let msg = '出错了，请稍后再试'
    try {
      const data = await res.json()
      if (data?.error) msg = String(data.error)
    } catch {
      // 不是 JSON
    }
    const rid = res.headers.get('X-Request-Id')
    if (res.status >= 500 && rid) msg += `（编号 ${rid}）`
    if (res.status === 401) clearTokens()
    throw new ApiError(res.status, msg)
  }
  const m = /filename\*=UTF-8''([^;]+)/.exec(res.headers.get('Content-Disposition') || '')
  const name = m ? decodeURIComponent(m[1]) : fallbackName
  const url = URL.createObjectURL(await res.blob())
  const a = document.createElement('a')
  a.href = url
  a.download = name
  document.body.appendChild(a)
  a.click()
  a.remove()
  setTimeout(() => URL.revokeObjectURL(url), 10_000)
  return name
}

// uploadImage 上传一张图片，返回图片地址：先向后端要直传凭证，再把文件直接传到存储（生产是 OSS，开发是本服务）。
// purpose：evidence 是订单截图，shop 是店铺图片。
export async function uploadImage(file: File, purpose: 'evidence' | 'shop'): Promise<string> {
  const form = await request<{ url: string; fields: Record<string, string>; file_url: string; max_bytes: number }>('/uploads', {
    method: 'POST',
    body: { purpose, content_type: file.type },
  })
  if (file.size > form.max_bytes) throw new ApiError(400, `图片不能超过 ${Math.floor(form.max_bytes / 1024 / 1024)} MB`)
  const body = new FormData()
  Object.entries(form.fields).forEach(([k, v]) => body.append(k, v))
  body.append('file', file) // 文件字段要放在最后
  let res: Response
  try {
    res = await fetch(form.url, { method: 'POST', body })
  } catch {
    throw new ApiError(0, '图片上传失败，请检查网络')
  }
  if (!res.ok) {
    let msg = '图片上传失败'
    try {
      const j = await res.json()
      if (j?.error) msg = String(j.error)
    } catch {
      // OSS 出错返回 XML，用默认提示
    }
    throw new ApiError(res.status, msg)
  }
  return form.file_url
}
