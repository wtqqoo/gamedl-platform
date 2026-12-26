import { test, expect, type Page } from '@playwright/test'
import { BUYER_WEB, CONSOLE, PASSWORD, USERS, buyerAppAs, consoleAs, modalConfirm, uniInput, visible } from './helpers'

// 陪玩：买家选时长下单付款 → 陪玩师接单，和买家在订单消息里约时间 → 开始陪玩、结束陪玩 → 买家确认完成
// → 店主在后台看到订单、订单消息并回复，以及陪玩商品。
// 演示数据里有一个每小时 30 元、一次 1 到 6 小时的陪玩商品（server/cmd/server/seed.go）。

// 设置 SHOTS=目录 时顺便截图，给人看页面效果用
async function shot(page: Page, name: string) {
  if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/${name}.png` })
}

test('陪玩下单到完成', async ({ browser }) => {
  // ---------- 买家选时长下单、模拟付款 ----------
  const buyerCtx = await buyerAppAs(browser, USERS.buyer)
  const buyer = await buyerCtx.newPage()
  await buyer.goto(`${BUYER_WEB}/pages/shop/shop?slug=xingyao`)
  await visible(buyer, '.pill', '陪玩').click()
  await expect(buyer.locator('.item:visible')).toHaveCount(1)
  await expect(visible(buyer, '.item', '王者荣耀陪玩开黑')).toContainText('¥30每小时')
  await shot(buyer, 'shop-companion')
  await visible(buyer, '.item', '王者荣耀陪玩开黑').click()
  await expect(buyer).toHaveURL(/order\/companion/)

  await buyer.locator('.pickrow:visible', { hasText: '时长' }).locator('.chip', { hasText: '3 小时' }).click()
  await expect(buyer.locator('.journey')).toContainText('¥90')
  // 备注必填
  await visible(buyer, '.cta', '提交订单并付款').click()
  await expect(buyer.getByText('请留下游戏昵称或 ID')).toBeVisible()
  await uniInput(buyer, '游戏昵称或 ID').fill('小李，今晚 8 点后')
  await shot(buyer, 'order-companion')
  await visible(buyer, '.cta', '提交订单并付款').click()
  await expect(buyer.locator('.uni-modal:visible')).toContainText('模拟支付')
  await modalConfirm(buyer).click()
  await expect(buyer).toHaveURL(/orders\/detail\?id=\d+/)
  const orderId = Number(new URL(buyer.url()).searchParams.get('id'))
  await expect(buyer.getByText('¥90').first()).toBeVisible()
  await expect(buyer.getByText('待接单').first()).toBeVisible()

  // ---------- 陪玩师接单、开始、结束 ----------
  const boosterCtx = await buyerAppAs(browser, USERS.booster)
  const booster = await boosterCtx.newPage()
  await booster.goto(`${BUYER_WEB}/pages/booster/index`)
  const card = visible(booster, '.task', '陪玩 3 小时')
  await expect(card).toContainText('小李，今晚 8 点后')
  await card.locator('.btn', { hasText: '接单' }).click()
  await expect(booster.locator('.uni-modal:visible')).toContainText('按买家备注联系约时间')
  await modalConfirm(booster).click()
  // 接单成功后页面自己跳到任务页。不能马上 goto：接单请求还没回来时打开任务页会显示“订单不存在”
  await expect(booster).toHaveURL(new RegExp(`booster/task\\?id=${orderId}`))
  await expect(booster.getByText('待开始').first()).toBeVisible()
  await expect(booster.getByText('联系买家')).toBeVisible()
  await shot(booster, 'task-before-start')

  // ---------- 订单消息：陪玩师和买家约时间 ----------
  const chat = (p: Page) => p.locator('#chat:visible')
  await expect(chat(booster)).toContainText('可以在这里和买家约时间')
  await uniInput(booster, '输入消息').fill('你好，我是陪玩师阿强，8 点在游戏里加你')
  await chat(booster).locator('.btn', { hasText: '发送' }).click()
  await expect(chat(booster)).toContainText('我 ·')
  await buyer.reload()
  await expect(chat(buyer)).toContainText('陪玩师 ·')
  await expect(chat(buyer)).toContainText('8 点在游戏里加你')
  await uniInput(buyer, '输入消息').fill('好的，我游戏 ID 是 小李')
  await chat(buyer).locator('.btn', { hasText: '发送' }).click()
  await expect(chat(buyer)).toContainText('我游戏 ID 是 小李')
  await expect(uniInput(buyer, '输入消息')).toHaveValue('') // 发出后清空输入框
  // 手机号、微信号、QQ 号会被隐藏
  await uniInput(buyer, '输入消息').fill('方便的话加我微信 xiaoli_2026')
  await chat(buyer).locator('.btn', { hasText: '发送' }).click()
  await expect(buyer.getByText('联系方式已隐藏，请在平台内沟通')).toBeVisible()
  await expect(chat(buyer)).toContainText('方便的话加我[联系方式已隐藏]')
  await expect(chat(buyer)).not.toContainText('xiaoli_2026')
  await chat(buyer).scrollIntoViewIfNeeded()
  await shot(buyer, 'chat-buyer')
  // 陪玩师这边不用刷新，几秒内自动收到
  await expect(chat(booster)).toContainText('买家 ·', { timeout: 10_000 })
  await expect(chat(booster)).toContainText('我游戏 ID 是 小李')
  await chat(booster).scrollIntoViewIfNeeded()
  await shot(booster, 'chat-booster')
  await visible(booster, '.btn', '开始陪玩').click()
  await modalConfirm(booster).click()
  await expect(booster.getByText('陪玩中').first()).toBeVisible()

  // 结束陪玩截图可选
  await visible(booster, '.btn', '结束陪玩').click()
  await booster.locator('.sheet textarea').fill('陪了 3 小时，6 胜 2 负')
  await booster.locator('.sheet .btn.primary').click()
  await expect(booster.getByText('已结束陪玩').first()).toBeVisible()

  // ---------- 买家确认完成 ----------
  await buyer.reload()
  await expect(buyer.getByText('待确认').first()).toBeVisible()
  await expect(buyer.getByText('陪玩师已结束陪玩')).toBeVisible()
  // 进度里叫“陪玩师”，不叫“打手”
  await expect(buyer.locator('.ev:visible', { hasText: '陪玩师接单' })).toBeVisible()
  await expect(buyer.locator('.ev:visible', { hasText: '陪玩结束' })).toContainText('陪玩师')
  await expect(buyer.locator('.ev:visible', { hasText: '打手' })).toHaveCount(0)
  await shot(buyer, 'detail-delivered')
  await visible(buyer, '.btn', '确认完成').click()
  await modalConfirm(buyer).click()
  await expect(buyer.getByText('已完成').first()).toBeVisible()

  // ---------- 店主后台 ----------
  const ownerCtx = await consoleAs(browser, USERS.owner, PASSWORD)
  const owner = await ownerCtx.newPage()
  await owner.goto(`${CONSOLE}/t/1/orders`)
  await expect(owner.getByRole('cell', { name: '王者荣耀陪玩' }).first()).toBeVisible()
  await expect(owner.getByRole('cell', { name: '3 小时' }).first()).toBeVisible()
  await shot(owner, 'console-orders')

  // 店主在订单详情里看到消息，以店铺身份回复
  await owner.getByRole('row', { name: /王者荣耀陪玩/ }).first().getByRole('button', { name: '详情' }).click()
  const drawer = owner.locator('.ant-drawer', { hasText: '订单消息' })
  await expect(drawer).toContainText('订单消息')
  await expect(drawer).toContainText('8 点在游戏里加你')
  await expect(drawer).toContainText('我游戏 ID 是 小李')
  await drawer.getByPlaceholder('以店铺身份回复').fill('玩得开心的话记得给个好评')
  await drawer.getByRole('button', { name: '发 送' }).click()
  await expect(drawer.locator('.order-msg').last()).toContainText('店铺 ·')
  await owner.waitForTimeout(500)
  await shot(owner, 'console-chat')
  await owner.keyboard.press('Escape')
  await buyer.reload()
  await expect(chat(buyer)).toContainText('玩得开心的话记得给个好评')
  await owner.goto(`${CONSOLE}/t/1/items`)
  const row = owner.getByRole('row', { name: /王者荣耀陪玩开黑/ })
  await expect(row).toContainText('¥30 每小时')
  await row.getByRole('button', { name: '编辑价格' }).click()
  await expect(owner.locator('.ant-drawer')).toContainText('每小时价格')
  await shot(owner, 'console-item-edit')

  for (const c of [buyerCtx, boosterCtx, ownerCtx]) await c.close()
})
