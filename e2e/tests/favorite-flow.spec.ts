import { test, expect, type Page } from '@playwright/test'
import { API, BUYER_WEB, PASSWORD, USERS, apiLogin, buyerAppAs, visible } from './helpers'

// 回头客：买家收藏店铺，在“我的收藏”里找回；已完成的订单点“再来一单”回到同一个商品的下单页。
// 排在“陪玩下单到完成”之后，用那一单做再来一单。

async function shot(page: Page, name: string) {
  if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/${name}.png` })
}

test('收藏店铺和再来一单', async ({ browser }) => {
  const ctx = await buyerAppAs(browser, USERS.buyer)
  const buyer = await ctx.newPage()

  // ---------- 收藏店铺 ----------
  await buyer.goto(`${BUYER_WEB}/pages/shop/shop?slug=xingyao`)
  const fav = buyer.locator('.fav:visible')
  await expect(fav).toHaveText(/^收藏$/)
  await fav.click()
  await expect(buyer.getByText('已收藏，可以在“我的收藏”里找到')).toBeVisible()
  await expect(fav).toContainText('已收藏')
  await expect(fav).toContainText('1')
  await buyer.reload()
  await expect(buyer.locator('.fav:visible')).toContainText('已收藏') // 刷新后还在
  await shot(buyer, 'fav-shop')

  // ---------- 我的收藏 ----------
  await buyer.goto(`${BUYER_WEB}/pages/me/me`)
  await visible(buyer, '.menu', '我的收藏').click()
  await expect(buyer).toHaveURL(/me\/favorites/)
  const card = visible(buyer, '.shop', '星耀代练')
  await expect(card).toContainText('专业王者代练')
  await shot(buyer, 'fav-list')
  await card.click()
  await expect(buyer).toHaveURL(/shop\/shop\?slug=xingyao/)

  // ---------- 再来一单 ----------
  const t = await apiLogin(USERS.buyer, PASSWORD)
  const r = await fetch(`${API}/me/boost-orders?status=completed`, { headers: { authorization: `Bearer ${t.access_token}` } })
  const done = ((await r.json()) as { items: { id: number; kind: string; item_id: number }[] }).items.find((o) => o.kind === 'companion')!
  expect(done, '陪玩测试留下的已完成订单').toBeTruthy()
  await buyer.goto(`${BUYER_WEB}/pages/orders/detail?id=${done.id}`)
  await expect(buyer.getByText('已完成').first()).toBeVisible()
  const again = visible(buyer, '.btn', '再来一单')
  await expect(again).toBeVisible()
  await shot(buyer, 'fav-again')
  await again.click()
  await expect(buyer).toHaveURL(new RegExp(`order/companion\\?slug=xingyao&item=${done.item_id}`))
  await expect(buyer.locator('.journey')).toContainText('陪玩')

  // 取消收藏
  await buyer.goto(`${BUYER_WEB}/pages/me/favorites`)
  await visible(buyer, '.unfav', '取消收藏').click()
  await expect(buyer.getByText('还没有收藏的店铺')).toBeVisible()

  await ctx.close()
})
