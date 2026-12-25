import { test, expect, type Page } from '@playwright/test'
import { BUYER_WEB, USERS, buyerAppAs, modalConfirm, visible } from './helpers'

// 最近浏览：打开过的商品记在本机，“我的 → 最近浏览”按今天、昨天、更早列出，新看的在前，点进去回到下单页，可以清空。

async function shot(page: Page, name: string) {
  if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/${name}.png` })
}

test('最近浏览', async ({ browser }) => {
  const ctx = await buyerAppAs(browser, USERS.buyer)
  const buyer = await ctx.newPage()
  await buyer.goto(`${BUYER_WEB}/pages/me/history`)
  await expect(buyer.getByText('还没有浏览过商品')).toBeVisible()

  // 先看陪玩，再看代练
  await buyer.goto(`${BUYER_WEB}/pages/shop/shop?slug=xingyao`)
  await visible(buyer, '.pill', '陪玩').click()
  await visible(buyer, '.item', '王者荣耀陪玩开黑').click()
  await expect(buyer).toHaveURL(/order\/companion/)
  await expect(buyer.getByText('王者荣耀陪玩开黑').first()).toBeVisible() // 等下单页加载完（加载完才记下）
  await buyer.goto(`${BUYER_WEB}/pages/shop/shop?slug=xingyao`)
  await visible(buyer, '.item', '王者荣耀排位代练').click()
  await expect(buyer).toHaveURL(/order\/create/)
  await expect(buyer.getByText('王者荣耀排位代练').first()).toBeVisible()

  // 从“我的”进最近浏览
  await buyer.goto(`${BUYER_WEB}/pages/me/me`)
  await visible(buyer, '.menu', '最近浏览').click()
  await expect(buyer).toHaveURL(/me\/history/)
  const cards = buyer.locator('.item:visible')
  await expect(cards).toHaveCount(2)
  await expect(cards.first()).toContainText('王者荣耀排位代练')
  await expect(cards.nth(1)).toContainText('王者荣耀陪玩开黑')
  await expect(buyer.getByText('今天', { exact: true })).toBeVisible()
  await shot(buyer, 'view-history')

  await cards.nth(1).click()
  await expect(buyer).toHaveURL(/order\/companion/)
  await expect(buyer.getByText('王者荣耀陪玩开黑').first()).toBeVisible()
  await buyer.goBack()
  // 再看一次陪玩，它排到最前面
  await expect(buyer.locator('.item:visible').first()).toContainText('王者荣耀陪玩开黑')

  await visible(buyer, '.btn', '清空').click()
  await modalConfirm(buyer).click()
  await expect(buyer.getByText('还没有浏览过商品')).toBeVisible()
  await ctx.close()
})
