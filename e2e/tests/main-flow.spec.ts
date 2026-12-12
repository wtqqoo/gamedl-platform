import { test, expect, type Browser, type BrowserContext, type Page } from '@playwright/test'

// 主流程：买家登录下单付款 → 打手接单、交付截图 → 买家确认完成 → 店主申请提现 → 平台自动打款。
// 用的是 DEV_SEED 的演示数据（server/cmd/server/seed.go）和开发模式的模拟支付、模拟打款。

const BUYER_WEB = 'http://127.0.0.1:5173'
const CONSOLE = 'http://127.0.0.1:5174'
const API = 'http://127.0.0.1:8080/api/v1'
const PASSWORD = 'password123'
const USERS = { owner: '13800000001', booster: '13800000002', buyer: '13800000003' }
const ADMIN = { phone: '13900000000', password: 'adminpass1' }

// 1x1 的 PNG，当作段位截图上传
const PNG = Buffer.from(
  'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==',
  'base64',
)

const mobile = { viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true }

// 开发模式下读最近一条模拟短信验证码（后端 GET /dev/sms/last，只在 DEV_MODE 存在）
async function lastSMS(phone: string, purpose: string) {
  const r = await fetch(`${API}/dev/sms/last?phone=${phone}&purpose=${purpose}`)
  expect(r.status, `sms ${purpose} to ${phone}`).toBe(200)
  return ((await r.json()) as { code: string }).code
}

async function apiLogin(phone: string, password: string) {
  const r = await fetch(`${API}/auth/login`, {
    method: 'POST',
    headers: { 'content-type': 'application/json' },
    body: JSON.stringify({ username: phone, password }),
  })
  expect(r.status, `login ${phone}`).toBe(200)
  return (await r.json()) as { access_token: string; refresh_token: string; user: unknown }
}

// 买家网页（uni-app）把登录信息存在 localStorage 的 buyer.auth，格式是 uni.setStorageSync 的包装
async function buyerAppAs(browser: Browser, phone: string): Promise<BrowserContext> {
  const t = await apiLogin(phone, PASSWORD)
  const ctx = await browser.newContext(mobile)
  await ctx.addInitScript((t) => {
    localStorage.setItem('buyer.auth', JSON.stringify({ type: 'object', data: { access: t.access_token, refresh: t.refresh_token, user: t.user } }))
  }, t)
  return ctx
}

// 用于店主等不需要第二步验证的账号
async function consoleAs(browser: Browser, phone: string, password: string): Promise<BrowserContext> {
  const t = await apiLogin(phone, password)
  const ctx = await browser.newContext({ viewport: { width: 1280, height: 800 } })
  await ctx.addInitScript((t) => {
    localStorage.setItem('console.auth', JSON.stringify({ access: t.access_token, refresh: t.refresh_token }))
  }, t)
  return ctx
}

// 页面上同一个按钮可能有桌面版和手机版两份，只点看得见的那个
const visible = (page: Page, selector: string, text: string) => page.locator(`${selector}:visible`, { hasText: text }).first()

// uni.showModal 的确认按钮
const modalConfirm = (page: Page) => page.locator('.uni-modal:visible .uni-modal__btn_primary')

// uni-app 的 input 外面包了一层，占位文字不在 input 上
const uniInput = (page: Page, placeholder: string) => page.locator('uni-input', { hasText: placeholder }).locator('input')

test('买家下单到店主提现到账', async ({ browser }) => {
  // ---------- 买家登录、下单、模拟付款 ----------
  const buyerCtx = await browser.newContext(mobile)
  const buyer = await buyerCtx.newPage()
  await buyer.goto(`${BUYER_WEB}/pages/login/login`)
  await buyer.getByText('用密码登录').click()
  await uniInput(buyer, '手机号').fill(USERS.buyer)
  await uniInput(buyer, '密码').fill(PASSWORD)
  await buyer.locator('.agree .tick').click()
  await buyer.locator('.cta', { hasText: '登录' }).click()
  await expect(buyer).not.toHaveURL(/login/)

  await buyer.goto(`${BUYER_WEB}/pages/shop/shop?slug=xingyao`)
  await visible(buyer, '.item', '王者荣耀排位代练').click()
  await expect(buyer).toHaveURL(/order\/create/)
  // 青铜打到王者，240 元，扣掉平台抽佣后店主可提现超过 100 元的最低提现额
  const rankRow = (label: string) => buyer.locator('.pickrow:visible', { hasText: label })
  await rankRow('当前段位').locator('.chip', { hasText: '青铜' }).click()
  await rankRow('目标段位').locator('.chip', { hasText: '王者' }).click()
  await uniInput(buyer, '微信号或 QQ 号').fill('wx_e2e_player')
  await uniInput(buyer, '游戏登录密码').fill('game-pass-123')
  await visible(buyer, '.cta', '提交订单并付款').click()
  await expect(buyer.locator('.uni-modal:visible')).toContainText('模拟支付')
  await modalConfirm(buyer).click()
  await expect(buyer).toHaveURL(/orders\/detail\?id=\d+/)
  await expect(buyer.getByText('¥240').first()).toBeVisible()
  const orderId = Number(new URL(buyer.url()).searchParams.get('id'))
  await expect(buyer.getByText('待接单').first()).toBeVisible()

  // ---------- 打手接单、交付 ----------
  const boosterCtx = await buyerAppAs(browser, USERS.booster)
  const booster = await boosterCtx.newPage()
  await booster.goto(`${BUYER_WEB}/pages/booster/index`)
  await visible(booster, '.btn', '接单').click()
  await modalConfirm(booster).click()
  await booster.goto(`${BUYER_WEB}/pages/booster/task?id=${orderId}`)
  await expect(booster.getByText('代练中').first()).toBeVisible()
  // 打手能看到买家交的游戏账号
  await visible(booster, '.btn', '查看账号密码').click()
  await expect(booster.getByText('wx_e2e_player')).toBeVisible()

  await visible(booster, '.btn', '提交验收').click()
  const chooser = booster.waitForEvent('filechooser')
  await booster.locator('.sheet .pic.add').click()
  await (await chooser).setFiles({ name: 'rank.png', mimeType: 'image/png', buffer: PNG })
  await expect(booster.locator('.sheet .pic-img')).toHaveCount(1)
  await booster.locator('.sheet textarea').fill('已打到王者')
  await booster.locator('.sheet .btn.primary').click()
  await expect(booster.getByText('待验收').first()).toBeVisible()

  // ---------- 买家确认完成 ----------
  await buyer.reload()
  await expect(buyer.getByText('待验收').first()).toBeVisible()
  await visible(buyer, '.btn', '确认完成').click()
  await modalConfirm(buyer).click()
  await expect(buyer.getByText('已完成').first()).toBeVisible()

  // ---------- 店主申请提现 ----------
  const ownerCtx = await consoleAs(browser, USERS.owner, PASSWORD)
  const owner = await ownerCtx.newPage()
  await owner.goto(`${CONSOLE}/t/1/wallet`)
  await owner.getByRole('button', { name: '申请提现' }).click()
  const form = owner.locator('.ant-modal')
  await form.getByLabel(/金额/).fill('100')
  await form.getByLabel('收款人姓名').fill('张三')
  await form.getByLabel('收款账号').fill('zs@example.com')
  // 没填验证码不能提交；验证码发到店主本人手机
  await form.getByRole('button', { name: '获取验证码' }).click()
  await expect(form).toContainText('验证码已发到 138****0001')
  await form.getByLabel('短信验证码').fill(await lastSMS(USERS.owner, 'verify'))
  await form.getByRole('button', { name: '提交申请' }).click()
  await expect(owner.locator('.ant-message')).toContainText('已提交')

  // ---------- 平台管理员登录（密码 + 短信两步）并自动打款 ----------
  const adminCtx = await browser.newContext({ viewport: { width: 1280, height: 800 } })
  const admin = await adminCtx.newPage()
  await admin.goto(`${CONSOLE}/admin/withdrawals`)
  await expect(admin).toHaveURL(/login/)
  await admin.getByPlaceholder('手机号').fill(ADMIN.phone)
  await admin.getByPlaceholder('密码').fill(ADMIN.password)
  await admin.getByRole('button', { name: /^登\s*录$/ }).click() // antd 会在两个汉字中间加空格
  await expect(admin.getByText('验证码已发到 139****0000')).toBeVisible()
  await admin.getByPlaceholder('6 位验证码').fill(await lastSMS(ADMIN.phone, 'login_2fa'))
  await admin.getByRole('button', { name: '验证并登录' }).click()
  await expect(admin).toHaveURL(/admin\/withdrawals/)
  await admin.getByRole('button', { name: '支付宝自动打款' }).click()
  await admin.locator('.ant-modal').getByRole('button', { name: '确认打款' }).click()
  await expect(admin.locator('.ant-message')).toContainText('已到账')

  // ---------- 店主看到已到账 ----------
  await owner.reload()
  await expect(owner.getByRole('cell', { name: '提现到账' })).toBeVisible()
  await owner.getByRole('tab', { name: '提现记录' }).click()
  await expect(owner.getByRole('tabpanel', { name: '提现记录' }).getByRole('cell', { name: '已到账' })).toBeVisible()

  for (const c of [buyerCtx, boosterCtx, ownerCtx, adminCtx]) await c.close()
})
