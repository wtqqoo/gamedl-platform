import { test, expect } from '@playwright/test'
import { BUYER_WEB, CONSOLE, PASSWORD, USERS, consoleAs, mobile } from './helpers'

// 商家在后台把陪玩商品置顶，店铺页第一个就是它；取消置顶后恢复按发布先后排。
test('商品置顶', async ({ browser }) => {
  const ownerCtx = await consoleAs(browser, USERS.owner, PASSWORD)
  const owner = await ownerCtx.newPage()
  await owner.goto(`${CONSOLE}/t/1/items`)
  const row = owner.getByRole('row', { name: /王者荣耀陪玩开黑/ })
  await row.getByRole('button', { name: '置顶' }).click()
  await expect(owner.locator('.ant-message')).toContainText('已置顶')
  // 后台列表也排到最前，带“置顶”标记
  const first = owner.locator('.ant-table-tbody tr.ant-table-row').first()
  await expect(first).toContainText('王者荣耀陪玩开黑')
  await expect(first.locator('.ant-tag', { hasText: '置顶' })).toBeVisible()
  if (process.env.SHOTS) await owner.screenshot({ path: `${process.env.SHOTS}/console-item-pinned.png` })

  const buyerCtx = await browser.newContext(mobile)
  const buyer = await buyerCtx.newPage()
  await buyer.goto(`${BUYER_WEB}/pages/shop/shop?slug=xingyao`)
  await expect(buyer.locator('.item:visible').first()).toContainText('王者荣耀陪玩开黑')

  // 取消置顶，后面的测试按原来的顺序
  await owner.getByRole('row', { name: /王者荣耀陪玩开黑/ }).getByRole('button', { name: '取消置顶' }).click()
  await expect(owner.locator('.ant-message')).toContainText('已取消置顶')
  await buyer.reload()
  await expect(buyer.locator('.item:visible').first()).toContainText('王者荣耀排位代练')
  for (const c of [ownerCtx, buyerCtx]) await c.close()
})
