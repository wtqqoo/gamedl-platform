import { test, expect, type Page } from '@playwright/test'
import { BUYER_WEB, CONSOLE, PASSWORD, USERS, buyerAppAs, consoleAs, modalConfirm, visible } from './helpers'

// 租号：买家选时长付款 → 马上看到账号密码 → 提前归还 → 店主验号通过退押金 → 订单完成。
// 演示数据里有一个每小时 5 元、押金 50 元的租号商品（server/cmd/server/seed.go）。

async function shot(page: Page, name: string) {
  if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/${name}.png` })
}

test('租号下单到退押金', async ({ browser }) => {
  // ---------- 买家选时长付款 ----------
  const buyerCtx = await buyerAppAs(browser, USERS.buyer)
  const buyer = await buyerCtx.newPage()
  await buyer.goto(`${BUYER_WEB}/pages/shop/shop?slug=xingyao`)
  await visible(buyer, '.pill', '租号').click()
  const card = visible(buyer, '.item', '王者荣耀星耀号出租')
  await expect(card).toContainText('押金 ¥50')
  await shot(buyer, 'shop-rental')
  await card.click()
  await expect(buyer).toHaveURL(/order\/rental/)
  await buyer.locator('.pickrow:visible', { hasText: '租多久' }).locator('.chip', { hasText: /^3 小时$/ }).click()
  await expect(buyer.locator('.journey')).toContainText('¥65') // 租金 15 + 押金 50
  await shot(buyer, 'order-rental')
  await visible(buyer, '.cta', '付款租号').click()
  await expect(buyer.locator('.uni-modal:visible')).toContainText('模拟支付')
  await modalConfirm(buyer).click()
  await expect(buyer).toHaveURL(/orders\/detail\?id=\d+/)

  // ---------- 付款即发货：看账号、提前归还 ----------
  await expect(buyer.getByText('租用中').first()).toBeVisible()
  await visible(buyer, '.btn', '查看账号密码').click()
  await expect(buyer.getByText('wx_demo_rental')).toBeVisible()
  await shot(buyer, 'detail-rental-account')
  await visible(buyer, '.btn', '提前归还').click()
  await modalConfirm(buyer).click()
  await expect(buyer.getByText('待验号').first()).toBeVisible()
  await expect(buyer.getByText('wx_demo_rental')).toHaveCount(0)

  // ---------- 店主验号通过，退押金 ----------
  const ownerCtx = await consoleAs(browser, USERS.owner, PASSWORD)
  const owner = await ownerCtx.newPage()
  await owner.goto(`${CONSOLE}/t/1/orders`)
  const row = owner.getByRole('row', { name: /王者荣耀租号/ }).first()
  await expect(row).toContainText('待验号')
  await row.getByRole('button', { name: '详情' }).click()
  const drawer = owner.locator('.ant-drawer')
  await expect(drawer).toContainText('请尽快登录检查账号并修改密码')
  await expect(drawer).toContainText('¥15 / ¥50')
  await shot(owner, 'console-rental-check')
  // 改了密码后存回来，下一位租客看到新密码
  await drawer.getByRole('button', { name: '保存新密码' }).click()
  const pw = owner.locator('.ant-modal', { hasText: '保存改过的密码' })
  await pw.getByLabel('新密码').fill('demo-pass-new')
  await shot(owner, 'console-rental-password')
  await pw.getByRole('button', { name: /保\s*存/ }).click()
  await expect(owner.locator('.ant-message')).toContainText('新密码已保存')
  await drawer.getByRole('button', { name: '验号通过，退押金' }).click()
  await owner.locator('.ant-modal-confirm').getByRole('button', { name: '退还押金' }).click()
  await expect(owner.locator('.ant-message')).toContainText('押金已退还')

  // ---------- 买家看到完成、押金退回 ----------
  await buyer.reload()
  await expect(buyer.getByText('已完成').first()).toBeVisible()
  await expect(buyer.getByText('押金 ¥50 已原路退回')).toBeVisible()

  for (const c of [buyerCtx, ownerCtx]) await c.close()
})
