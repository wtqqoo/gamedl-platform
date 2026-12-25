import { test, expect, type Page } from '@playwright/test'
import { BUYER_WEB, USERS, buyerAppAs, visible } from './helpers'

// 商品卡片上的“已成交 N 单”：排在代练和陪玩流程之后，这两个演示商品都已经有完成的订单。

async function shot(page: Page, name: string) {
  if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/${name}.png` })
}

test('商品显示成交单数', async ({ browser }) => {
  const ctx = await buyerAppAs(browser, USERS.buyer)
  const buyer = await ctx.newPage()
  await buyer.goto(`${BUYER_WEB}/pages/shop/shop?slug=xingyao`)
  await expect(visible(buyer, '.item', '王者荣耀排位代练')).toContainText(/已成交 \d+ 单/)
  await expect(visible(buyer, '.item', '王者荣耀陪玩开黑')).toContainText(/已成交 \d+ 单/)
  await shot(buyer, 'shop-sold-count')

  // 首页陪玩列表也有
  await buyer.goto(`${BUYER_WEB}/pages/index/index`)
  await visible(buyer, '.pill', '王者荣耀').click()
  await visible(buyer, '.biz-tab', '陪玩').click()
  await expect(visible(buyer, '.item', '王者荣耀陪玩开黑')).toContainText(/已成交 \d+ 单/)
  await ctx.close()
})
