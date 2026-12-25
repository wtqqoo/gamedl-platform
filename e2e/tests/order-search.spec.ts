import { test, expect, type Page } from '@playwright/test'
import { BUYER_WEB, USERS, buyerAppAs } from './helpers'

// 买家搜订单：按订单号、店铺名或订单标题（含游戏名）找。排在陪玩和代练流程之后，买家已经有这两种订单。

async function shot(page: Page, name: string) {
  if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/${name}.png` })
}

test('买家搜订单', async ({ browser }) => {
  const ctx = await buyerAppAs(browser, USERS.buyer)
  const buyer = await ctx.newPage()
  await buyer.goto(`${BUYER_WEB}/pages/orders/list`)
  const cards = buyer.locator('.ocard:visible')
  await expect(cards.first()).toBeVisible()
  const total = await cards.count()
  const input = buyer.locator('.osearch input')

  await input.fill('陪玩')
  await input.press('Enter')
  await expect(async () => {
    const n = await cards.count()
    expect(n).toBeGreaterThan(0)
    expect(n).toBeLessThan(total)
  }).toPass()
  for (const text of await cards.allInnerTexts()) expect(text).toContain('陪玩')
  await shot(buyer, 'order-search')

  await input.fill('没有这种订单')
  await input.press('Enter')
  await expect(buyer.getByText('没有找到“没有这种订单”相关的订单')).toBeVisible()

  await buyer.locator('.osearch .clear').click()
  await expect(cards).toHaveCount(total)
  await ctx.close()
})
