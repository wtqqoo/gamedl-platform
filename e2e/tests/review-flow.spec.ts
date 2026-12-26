import { test, expect, type Page } from '@playwright/test'
import { BUYER_WEB, CONSOLE, PASSWORD, PNG, USERS, buyerAppAs, consoleAs, visible } from './helpers'

// 评价：买家在订单列表点“去评价”→ 打星写评价、晒一张图 → 店铺页显示评分和评价 → 店主在后台回复 → 店铺页显示回复。
// 按名字排在陪玩、主流程、租号之后，用租号流程留下的已完成订单（列表里最新的已完成订单）。

async function shot(page: Page, name: string) {
  if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/${name}.png` })
}

test('买家评价和店铺回复', async ({ browser }) => {
  const buyerCtx = await buyerAppAs(browser, USERS.buyer)
  const buyer = await buyerCtx.newPage()
  await buyer.goto(`${BUYER_WEB}/pages/orders/list`)
  await visible(buyer, '.btn', '去评价').click()
  await expect(buyer).toHaveURL(/orders\/detail\?id=\d+&review=1/)
  const sheet = buyer.locator('.sheet:visible')
  await expect(sheet).toContainText('评价这笔订单')
  await sheet.locator('.star').nth(4).click()
  await expect(sheet).toContainText('非常满意')
  await sheet.locator('textarea').fill('账号和描述一样，押金退得很快')
  const chooser = buyer.waitForEvent('filechooser')
  await sheet.locator('.pic.add').click()
  await (await chooser).setFiles({ name: 'review.png', mimeType: 'image/png', buffer: PNG })
  await expect(sheet.locator('.pic-img')).toHaveCount(1)
  await shot(buyer, 'review-sheet')
  await sheet.locator('.btn', { hasText: '提交评价' }).click()
  await expect(buyer.getByText('我的评价')).toBeVisible()
  await expect(buyer.getByText('账号和描述一样，押金退得很快')).toBeVisible()
  await expect(buyer.locator('.rv-pic:visible')).toHaveCount(1)
  await expect(visible(buyer, '.btn', '评价')).toHaveCount(0)

  // 店铺页：评分汇总和评价
  await buyer.goto(`${BUYER_WEB}/pages/shop/shop?slug=xingyao`)
  await expect(buyer.locator('.rating:visible')).toContainText('1 条评价 · 好评 100%')
  await expect(buyer.locator('#reviews')).toContainText('押金退得很快')
  await expect(buyer.locator('#reviews .rv-pic')).toHaveCount(1)

  // 店主回复
  const ownerCtx = await consoleAs(browser, USERS.owner, PASSWORD)
  const owner = await ownerCtx.newPage()
  await owner.goto(`${CONSOLE}/t/1/reviews`)
  const row = owner.getByRole('row', { name: /押金退得很快/ })
  await row.getByRole('button', { name: '回复' }).click()
  const modal = owner.locator('.ant-modal', { hasText: '回复评价' })
  await modal.locator('textarea').fill('谢谢支持，欢迎再来租号')
  await modal.getByRole('button', { name: '回 复' }).click()
  await expect(owner.locator('.ant-message')).toContainText('已回复')
  await expect(row).toContainText('店铺回复：谢谢支持')
  await expect(row.locator('.ant-image')).toHaveCount(1)
  await owner.waitForTimeout(500)
  await shot(owner, 'console-reviews')

  await buyer.reload()
  await expect(buyer.locator('#reviews')).toContainText('店铺回复：谢谢支持，欢迎再来租号')
  await buyer.locator('#reviews').scrollIntoViewIfNeeded()
  await shot(buyer, 'shop-reviews')

  for (const c of [buyerCtx, ownerCtx]) await c.close()
})
