import { expect, test, type Page } from '@playwright/test'
import { API, BUYER_WEB, CONSOLE, PASSWORD, USERS, adminConsole, apiLogin, buyerAppAs } from './helpers'

// 平台客服在订单里发消息：平台在后台订单详情里发 → 买家在订单详情的消息里看到“平台客服”。最后买家取消收尾。
// 排在主流程之后（要复用平台管理员的登录）。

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

test('平台客服在订单里发消息', async ({ browser }) => {
  const buyerToken = (await apiLogin(USERS.buyer, PASSWORD)).access_token
  const items = (await call(buyerToken, 'GET', '/market/shops/xingyao/boost-items')).items as { id: number; kind: string }[]
  const item = items.find((it) => it.kind === 'boost')!
  const o = await call(buyerToken, 'POST', '/market/boost/orders', {
    item_id: item.id, server: '微信区', from_rank: '钻石', to_rank: '星耀', account: { account: 'wx_plat', password: 'plat-pass' },
  })
  await call(buyerToken, 'POST', `/pay/orders/${o.order_no}/pay`, { channel: 'mock' })
  await call(buyerToken, 'POST', `/pay/mock/${o.order_no}/confirm`)

  const actx = await adminConsole(browser)
  const admin = await actx.newPage()
  await admin.goto(`${CONSOLE}/admin/orders`)
  await admin.getByPlaceholder('搜订单号或店铺').fill(o.order_no)
  await admin.getByPlaceholder('搜订单号或店铺').press('Enter')
  await admin.getByRole('row', { name: new RegExp(o.order_no) }).getByRole('button', { name: '详情' }).click()
  const drawer = admin.locator('.ant-drawer')
  await drawer.getByPlaceholder(/以“平台客服”身份/).fill('您好，这里是平台客服。订单已付款，商家会尽快安排打手，有问题可以在这里留言。')
  await drawer.getByRole('button', { name: /发\s?送/ }).click()
  await expect(drawer.locator('.order-msg').last()).toContainText('平台客服')
  await shot(admin, 'console-platform-chat')

  const bctx = await buyerAppAs(browser, USERS.buyer)
  const buyer = await bctx.newPage()
  await buyer.goto(`${BUYER_WEB}/pages/orders/detail?id=${o.id}`)
  const bubble = buyer.locator('.bubble-row.platform').last()
  await expect(bubble).toContainText('平台客服')
  await expect(bubble).toContainText('商家会尽快安排打手')
  await bubble.scrollIntoViewIfNeeded()
  await shot(buyer, 'buyer-platform-chat')

  await call(buyerToken, 'POST', `/me/boost-orders/${o.id}/cancel`, {})
  await actx.close()
  await bctx.close()
})
