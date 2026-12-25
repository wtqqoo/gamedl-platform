import { test, expect } from '@playwright/test'
import { API, BUYER_WEB, PASSWORD, USERS, apiLogin, buyerAppAs, visible } from './helpers'

// 买家催单：演示数据里有一笔陪玩师已接、还没开始的陪玩单（server/cmd/server/seed.go）。
test('买家催单', async ({ browser }) => {
  const t = await apiLogin(USERS.buyer, PASSWORD)
  const r = await fetch(`${API}/me/boost-orders?status=in_progress`, { headers: { authorization: `Bearer ${t.access_token}` } })
  const { items } = (await r.json()) as { items: { id: number; kind: string }[] }
  const order = items.find((o) => o.kind === 'companion')!

  const ctx = await buyerAppAs(browser, USERS.buyer)
  const buyer = await ctx.newPage()
  await buyer.goto(`${BUYER_WEB}/pages/orders/detail?id=${order.id}`)
  await visible(buyer, '.btn', '催一下').click()
  await expect(buyer.getByText('已提醒打手和商家')).toBeVisible()
  await expect(buyer.getByText('催单', { exact: true }).first()).toBeVisible() // 进度里多了一条

  // 一小时内再催会提示还要等多久
  await buyer.waitForTimeout(2200)
  await visible(buyer, '.btn', '催一下').click()
  await expect(buyer.getByText(/分钟后可以再催/)).toBeVisible()
})
