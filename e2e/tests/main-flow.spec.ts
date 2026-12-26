import { test, expect } from '@playwright/test'
import { ADMIN, BUYER_WEB, CONSOLE, PASSWORD, PNG, USERS, buyerAppAs, consoleAs, lastSMS, mobile, modalConfirm, rememberAdmin, uniInput, visible } from './helpers'

// 主流程：买家登录下单付款 → 打手接单、交付截图 → 买家确认完成 → 店主申请提现 → 平台自动打款。
// 用的是 DEV_SEED 的演示数据（server/cmd/server/seed.go）和开发模式的模拟支付、模拟打款。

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

  // 有进行中的订单时不能注销，注销页给出去看订单的按钮
  const del = await buyerCtx.newPage()
  await del.goto(`${BUYER_WEB}/pages/account/delete`)
  // 前面的陪玩测试可能还留着进行中的单，所以不写死单数
  await expect(del.getByText(/你还有 \d+ 个进行中的订单，完成或退款后才能注销/)).toBeVisible()
  await del.locator('.go-orders:visible').click()
  await expect(del).toHaveURL(/orders\/list/)
  await del.close()

  // ---------- 打手接单、交付 ----------
  const boosterCtx = await buyerAppAs(browser, USERS.booster)
  const booster = await boosterCtx.newPage()
  await booster.goto(`${BUYER_WEB}/pages/booster/index`)
  await visible(booster, '.btn', '接单').click()
  await modalConfirm(booster).click()
  // 接单成功后页面自己跳到任务页（马上 goto 可能赶在接单请求之前，会显示“订单不存在”）
  await expect(booster).toHaveURL(new RegExp(`booster/task\\?id=${orderId}`))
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
  await rememberAdmin(admin) // 后面的测试共用这次登录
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
