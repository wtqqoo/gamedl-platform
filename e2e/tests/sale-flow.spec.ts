import { test, expect, type Page } from '@playwright/test'
import { BUYER_WEB, CONSOLE, PASSWORD, USERS, buyerAppAs, consoleAs, modalConfirm, visible } from './helpers'

// 账号买卖：买家一口价付款 → 马上看到账号密码 → 店主看到待买家收货、商品已售出 → 买家确认收货 → 订单完成，店铺不再列出这个号。
// 演示数据里有一个一口价 1288 元的卖号商品（server/cmd/server/seed.go）。

async function shot(page: Page, name: string) {
  if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/${name}.png` })
}

test('买号下单到确认收货', async ({ browser }) => {
  // ---------- 买家一口价付款 ----------
  const buyerCtx = await buyerAppAs(browser, USERS.buyer)
  const buyer = await buyerCtx.newPage()
  await buyer.goto(`${BUYER_WEB}/pages/shop/shop?slug=xingyao`)
  await visible(buyer, '.pill', '买号').click()
  const card = visible(buyer, '.item', '王者荣耀王者 50 星账号')
  await expect(card).toContainText('¥1288')
  await shot(buyer, 'shop-sale')
  await card.click()
  await expect(buyer).toHaveURL(/order\/sale/)
  await expect(buyer.locator('.journey')).toContainText('¥1288')
  await shot(buyer, 'order-sale')
  await visible(buyer, '.cta', '立即购买').click()
  await expect(buyer.locator('.uni-modal:visible')).toContainText('模拟支付')
  await modalConfirm(buyer).click()
  await expect(buyer).toHaveURL(/orders\/detail\?id=\d+/)

  // ---------- 付款即发货：看账号 ----------
  await expect(buyer.getByText('待确认收货').first()).toBeVisible()
  await visible(buyer, '.btn', '查看账号密码').click()
  await expect(buyer.getByText('qq_demo_sale')).toBeVisible()
  await expect(buyer.getByText('登录后到安全中心换绑手机')).toBeVisible()
  await shot(buyer, 'detail-sale-account')

  // ---------- 店主看到订单和已售出 ----------
  const ownerCtx = await consoleAs(browser, USERS.owner, PASSWORD)
  const owner = await ownerCtx.newPage()
  await owner.goto(`${CONSOLE}/t/1/orders`)
  const row = owner.getByRole('row', { name: /王者荣耀卖号/ }).first()
  await expect(row).toContainText('待买家收货')
  await expect(row).toContainText('王者荣耀王者 50 星账号')
  await row.getByRole('button', { name: '详情' }).click()
  await expect(owner.locator('.ant-drawer')).toContainText('整号交易')
  await shot(owner, 'console-sale-order')
  await owner.goto(`${CONSOLE}/t/1/items`)
  await expect(owner.getByRole('row', { name: /王者荣耀王者 50 星账号/ })).toContainText('已售出')
  await owner.waitForTimeout(800) // 等页面淡入动画结束再截图
  await shot(owner, 'console-sale-items')

  // ---------- 买家确认收货 ----------
  await visible(buyer, '.btn', '确认收货').click()
  await expect(buyer.locator('.uni-modal:visible')).toContainText('换绑')
  await modalConfirm(buyer).click()
  await expect(buyer.getByText('交易完成，账号归你了')).toBeVisible()
  await expect(buyer.getByText('qq_demo_sale')).toHaveCount(0)
  await shot(buyer, 'detail-sale-done')

  // 卖出的号不再出现在店铺里
  await buyer.goto(`${BUYER_WEB}/pages/shop/shop?slug=xingyao`)
  await expect(visible(buyer, '.item', '王者荣耀星耀号出租')).toBeVisible()
  await expect(buyer.locator('.item', { hasText: '王者荣耀王者 50 星账号' })).toHaveCount(0)

  // 我的订单里，买号卡片显示账号标题，不显示时长
  await buyer.goto(`${BUYER_WEB}/pages/orders/list`)
  const saleCard = visible(buyer, '.ocard', '王者荣耀买号')
  await expect(saleCard).toContainText('王者荣耀王者 50 星账号')
  await expect(saleCard).not.toContainText('小时')
  await shot(buyer, 'orders-sale-card')

  for (const c of [buyerCtx, ownerCtx]) await c.close()
})
