import { test, expect, type Page } from '@playwright/test'
import { BUYER_WEB, CONSOLE, PASSWORD, USERS, buyerAppAs, consoleAs, modalConfirm, uniInput, visible } from './helpers'

// 陪玩：买家选时长下单付款 → 陪玩师接单、开始陪玩、结束陪玩 → 买家确认完成 → 店主在后台看到订单和陪玩商品。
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

  await booster.goto(`${BUYER_WEB}/pages/booster/task?id=${orderId}`)
  await expect(booster.getByText('待开始').first()).toBeVisible()
  await expect(booster.getByText('联系买家')).toBeVisible()
  await shot(booster, 'task-before-start')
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
  await owner.goto(`${CONSOLE}/t/1/items`)
  const row = owner.getByRole('row', { name: /王者荣耀陪玩开黑/ })
  await expect(row).toContainText('¥30 每小时')
  await row.getByRole('button', { name: '编辑价格' }).click()
  await expect(owner.locator('.ant-drawer')).toContainText('每小时价格')
  await shot(owner, 'console-item-edit')

  for (const c of [buyerCtx, boosterCtx, ownerCtx]) await c.close()
})
