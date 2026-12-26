import { expect, test, type Page } from '@playwright/test'
import { API, BUYER_WEB, PASSWORD, USERS, apiLogin, buyerAppAs } from './helpers'

// 延长完成时间：打手在任务页申请延期 → 买家在订单详情里同意，截止时间往后延。
// 最后店主全额退款收尾，不影响后面的结算流程。

async function call(token: string, method: string, path: string, body?: unknown) {
  const r = await fetch(API + path, {
    method,
    headers: { Authorization: 'Bearer ' + token, 'Content-Type': 'application/json' },
    body: body === undefined ? undefined : JSON.stringify(body),
  })
  expect(r.status, `${method} ${path}`).toBeLessThan(300)
  return r.status === 204 ? null : r.json()
}

async function shot(page: Page, name: string) {
  if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/${name}.png` })
}

test('打手申请延期，买家同意', async ({ browser }) => {
  const buyerToken = (await apiLogin(USERS.buyer, PASSWORD)).access_token
  const boosterToken = (await apiLogin(USERS.booster, PASSWORD)).access_token
  const ownerToken = (await apiLogin(USERS.owner, PASSWORD)).access_token
  const items = (await call(buyerToken, 'GET', '/market/shops/xingyao/boost-items')).items as { id: number; kind: string }[]
  const item = items.find((it) => it.kind === 'boost')!
  const o = await call(buyerToken, 'POST', '/market/boost/orders', {
    item_id: item.id, server: '微信区', from_rank: '钻石', to_rank: '星耀', account: { account: 'wx_ext', password: 'ext-pass' },
  })
  await call(buyerToken, 'POST', `/pay/orders/${o.order_no}/pay`, { channel: 'mock' })
  await call(buyerToken, 'POST', `/pay/mock/${o.order_no}/confirm`)
  const accepted = await call(boosterToken, 'POST', `/booster/orders/${o.id}/accept`)
  const before = new Date(accepted.deadline_at).getTime()

  // 打手：任务页申请延长 24 小时
  const kctx = await buyerAppAs(browser, USERS.booster)
  const booster = await kctx.newPage()
  await booster.goto(`${BUYER_WEB}/pages/booster/task?id=${o.id}`)
  await booster.getByText('申请延期', { exact: true }).click()
  const sheet = booster.locator('.sheet', { hasText: '申请延长完成时间' })
  await sheet.getByText('24 小时', { exact: true }).click()
  await sheet.locator('textarea').fill('最近对手太强，掉了两颗星，需要多打一天')
  await shot(booster, 'booster-extend-sheet')
  await sheet.getByText('提交申请', { exact: true }).click()
  await expect(booster.getByText('已申请延长 24 小时，等买家同意')).toBeVisible()

  // 买家：订单详情里看到申请，同意
  const bctx = await buyerAppAs(browser, USERS.buyer)
  const buyer = await bctx.newPage()
  await buyer.goto(`${BUYER_WEB}/pages/orders/detail?id=${o.id}`)
  const card = buyer.locator('.extend-card')
  await expect(card).toContainText('打手申请延长 24 小时')
  await expect(card).toContainText('掉了两颗星')
  await shot(buyer, 'buyer-extend-card')
  await card.getByText('同意延期', { exact: true }).click()
  await expect(card).toBeHidden()
  await expect(buyer.getByText('同意延期', { exact: true })).toBeVisible() // 进度里多了一条
  const after = await call(buyerToken, 'GET', `/me/boost-orders/${o.id}`)
  expect(new Date(after.deadline_at).getTime() - before).toBe(24 * 3600 * 1000)

  // 收尾：店主全额退款
  await call(ownerToken, 'POST', `/console/tenants/1/boost-orders/${o.id}/refund`, { amount_cents: 0, note: '测试收尾' })
  await kctx.close()
  await bctx.close()
})
