import { expect, test, type Page } from '@playwright/test'
import { BUYER_WEB, USERS, buyerAppAs } from './helpers'

// 找不到东西时的页面给一个下一步按钮，不让人卡在空白页上。只读，不改数据。

async function shot(page: Page, name: string) {
  if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/${name}.png` })
}

test('找不到订单、商品时有下一步按钮', async ({ browser }) => {
  const ctx = await buyerAppAs(browser, USERS.buyer)
  const page = await ctx.newPage()

  await page.goto(`${BUYER_WEB}/pages/order/sale?slug=xingyao&item=999999`)
  await expect(page.getByText('这个账号已经卖出或下架了')).toBeVisible()
  await shot(page, 'empty-item')
  await page.getByText('回店铺看看别的', { exact: true }).click()
  await expect(page).toHaveURL(/pages\/shop\/shop\?slug=xingyao/)

  await page.goto(`${BUYER_WEB}/pages/orders/detail?id=999999`)
  await page.getByText('回我的订单', { exact: true }).click()
  await expect(page).toHaveURL(/pages\/orders\/list/)
  await ctx.close()
})
