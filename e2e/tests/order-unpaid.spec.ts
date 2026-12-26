import { test, expect } from '@playwright/test'
import { API, BUYER_WEB, PASSWORD, USERS, apiLogin, buyerAppAs, modalConfirm, visible } from './helpers'

// 买家下了单没付款，可以在订单详情里取消，订单变成已关闭（不用等 30 分钟超时）。
test('取消没付款的订单', async ({ browser }) => {
  const t = await apiLogin(USERS.buyer, PASSWORD)
  const r = await fetch(`${API}/market/boost/orders`, {
    method: 'POST',
    headers: { authorization: `Bearer ${t.access_token}`, 'content-type': 'application/json' },
    body: JSON.stringify({ item_id: 2, hours: 1, server: '微信区', note: '昵称 小明，晚上 8 点后' }), // 演示店的陪玩
  })
  expect(r.status).toBe(201)
  const o = (await r.json()) as { id: number }

  const ctx = await buyerAppAs(browser, USERS.buyer)
  const page = await ctx.newPage()
  await page.goto(`${BUYER_WEB}/pages/orders/detail?id=${o.id}`)
  await expect(page.getByText('30 分钟内未付会自动关闭，也可以取消')).toBeVisible()
  await visible(page, '.btn', '取消订单').click()
  await modalConfirm(page).click()
  await expect(page.getByText('订单已取消')).toBeVisible()
  await expect(page.getByText('已关闭').first()).toBeVisible()
  await expect(page.locator('.btn:visible', { hasText: '去付款' })).toHaveCount(0)
  if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/order-unpaid-cancelled.png` })
  await ctx.close()
})
