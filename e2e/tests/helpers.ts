import { expect, type Browser, type BrowserContext, type Page } from '@playwright/test'

// 端到端测试共用的地址、账号和小工具。

export const BUYER_WEB = 'http://127.0.0.1:5173'
export const CONSOLE = 'http://127.0.0.1:5174'
export const API = 'http://127.0.0.1:8080/api/v1'
export const PASSWORD = 'password123'
export const USERS = { owner: '13800000001', booster: '13800000002', buyer: '13800000003' }
export const ADMIN = { phone: '13900000000', password: 'adminpass1' }

// 1x1 的 PNG，当作段位截图上传
export const PNG = Buffer.from(
  'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==',
  'base64',
)

export const mobile = { viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true }

// 开发模式下读最近一条模拟短信验证码（后端 GET /dev/sms/last，只在 DEV_MODE 存在）
export async function lastSMS(phone: string, purpose: string) {
  const r = await fetch(`${API}/dev/sms/last?phone=${phone}&purpose=${purpose}`)
  expect(r.status, `sms ${purpose} to ${phone}`).toBe(200)
  return ((await r.json()) as { code: string }).code
}

// 同一个账号只登录一次，几个测试文件共用（都在一个进程里跑）：后端按 IP 限制登录频率，每个用例都重新登录会被限流
const sessions = new Map<string, Promise<{ access_token: string; refresh_token: string; user: unknown }>>()

export function apiLogin(phone: string, password: string) {
  let s = sessions.get(phone)
  if (!s) {
    s = (async () => {
      const r = await fetch(`${API}/auth/login`, {
        method: 'POST',
        headers: { 'content-type': 'application/json' },
        body: JSON.stringify({ username: phone, password }),
      })
      expect(r.status, `login ${phone}`).toBe(200)
      return (await r.json()) as { access_token: string; refresh_token: string; user: unknown }
    })()
    sessions.set(phone, s)
  }
  return s
}

// 改过密码或退出所有设备后，共用的登录已经失效：忘掉它，下次用到时重新登录
export function forgetLogin(phone: string) {
  sessions.delete(phone)
}

// 买家网页（uni-app）把登录信息存在 localStorage 的 buyer.auth，格式是 uni.setStorageSync 的包装
export async function buyerAppAs(browser: Browser, phone: string): Promise<BrowserContext> {
  const t = await apiLogin(phone, PASSWORD)
  const ctx = await browser.newContext(mobile)
  await ctx.addInitScript((t) => {
    localStorage.setItem('buyer.auth', JSON.stringify({ type: 'object', data: { access: t.access_token, refresh: t.refresh_token, user: t.user } }))
  }, t)
  return ctx
}

// 用于店主等不需要第二步验证的账号
export async function consoleAs(browser: Browser, phone: string, password: string): Promise<BrowserContext> {
  const t = await apiLogin(phone, password)
  const ctx = await browser.newContext({ viewport: { width: 1280, height: 800 } })
  await ctx.addInitScript((t) => {
    localStorage.setItem('console.auth', JSON.stringify({ access: t.access_token, refresh: t.refresh_token }))
  }, t)
  return ctx
}

// 页面上同一个按钮可能有桌面版和手机版两份，只点看得见的那个
export const visible = (page: Page, selector: string, text: string) => page.locator(`${selector}:visible`, { hasText: text }).first()

// uni.showModal 的确认按钮
export const modalConfirm = (page: Page) => page.locator('.uni-modal:visible .uni-modal__btn_primary')

// uni-app 的 input 外面包了一层，占位文字不在 input 上
export const uniInput = (page: Page, placeholder: string) => page.locator('uni-input', { hasText: placeholder }).locator('input')

// 平台管理员要密码 + 短信两步登录：用接口登好，把令牌放进平台后台的 localStorage。
// 同一个手机号 60 秒内不会再发新验证码（沿用上一条，而上一条已经用掉了），所以几个测试文件共用一次登录：
// 主流程在页面上登录后调 rememberAdmin 记下令牌，后面的测试直接用。
let adminTokens: Promise<{ access_token: string; refresh_token: string }> | undefined
export async function rememberAdmin(page: Page) {
  const raw = await page.evaluate(() => localStorage.getItem('console.auth'))
  const a = JSON.parse(raw || '{}') as { access?: string; refresh?: string }
  if (a.access && a.refresh) adminTokens = Promise.resolve({ access_token: a.access, refresh_token: a.refresh })
}
export async function adminConsole(browser: Browser): Promise<BrowserContext> {
  adminTokens ??= (async () => {
    const r = await fetch(`${API}/auth/login`, {
      method: 'POST',
      headers: { 'content-type': 'application/json' },
      body: JSON.stringify({ username: ADMIN.phone, password: ADMIN.password }),
    })
    expect(r.status, 'admin login step 1').toBe(202)
    const { mfa_token } = (await r.json()) as { mfa_token: string }
    const r2 = await fetch(`${API}/auth/login/2fa`, {
      method: 'POST',
      headers: { 'content-type': 'application/json' },
      body: JSON.stringify({ mfa_token, code: await lastSMS(ADMIN.phone, 'login_2fa') }),
    })
    expect(r2.status, 'admin login step 2').toBe(200)
    return (await r2.json()) as { access_token: string; refresh_token: string }
  })()
  const t = await adminTokens
  const ctx = await browser.newContext({ viewport: { width: 1280, height: 800 } })
  await ctx.addInitScript((t) => {
    localStorage.setItem('console.auth', JSON.stringify({ access: t.access_token, refresh: t.refresh_token }))
  }, t)
  return ctx
}
