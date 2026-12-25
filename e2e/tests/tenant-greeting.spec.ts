import { test, expect, type Page } from '@playwright/test'
import { API, BUYER_WEB, CONSOLE, PASSWORD, USERS, apiLogin, buyerAppAs, consoleAs } from './helpers'

// 下单欢迎语：店主在“消息提醒”里设置 → 买家付款后订单消息里自动有一条店铺消息。
// 用完取消这笔订单（全额退款），不影响后面的测试。

async function shot(page: Page, name: string) {
  if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/${name}.png` })
}

async function call(token: string, method: string, path: string, body?: unknown) {
  const r = await fetch(API + path, {
    method,
    headers: { Authorization: 'Bearer ' + token, 'Content-Type': 'application/json' },
    body: body === undefined ? undefined : JSON.stringify(body),
  })
  expect(r.status, `${method} ${path}`).toBeLessThan(300)
  return r.status === 204 ? null : r.json()
}

test('下单欢迎语', async ({ browser }) => {
  const ownerCtx = await consoleAs(browser, USERS.owner, PASSWORD)
  const owner = await ownerCtx.newPage()
  await owner.goto(`${CONSOLE}/t/1/notify`)
  const card = owner.locator('.ant-card', { hasText: '下单欢迎语' })
  await card.getByRole('button', { name: '用示例' }).click()
  await expect(card.locator('textarea')).toHaveValue(/感谢下单/)
  await card.getByRole('button', { name: /保\s*存/ }).click()
  await expect(owner.getByText('已保存，之后付款的订单会自动发')).toBeVisible()
  await expect(card.getByRole('button', { name: /关\s*闭/ })).toBeVisible()
  await owner.waitForTimeout(500)
  await shot(owner, 'console-greeting')

  // 买家下单付款（接口直接调），打开订单页看到店铺发来的欢迎语
  const buyerToken = (await apiLogin(USERS.buyer, PASSWORD)).access_token
  const items = (await call(buyerToken, 'GET', '/market/shops/xingyao/boost-items')).items as { id: number; kind: string }[]
  const item = items.find((it) => it.kind === 'companion')!
  const o = await call(buyerToken, 'POST', '/market/boost/orders', { item_id: item.id, server: '微信区', hours: 1, note: '晚上 8 点' })
  await call(buyerToken, 'POST', `/pay/orders/${o.order_no}/pay`, { channel: 'mock' })
  await call(buyerToken, 'POST', `/pay/mock/${o.order_no}/confirm`)

  const buyerCtx = await buyerAppAs(browser, USERS.buyer)
  const buyer = await buyerCtx.newPage()
  await buyer.goto(`${BUYER_WEB}/pages/orders/detail?id=${o.id}`)
  await expect(buyer.getByText(/感谢下单！接单后我们会在这里联系你/).first()).toBeVisible()
  await buyer.waitForTimeout(300)
  await shot(buyer, 'buyer-greeting')

  await call(buyerToken, 'POST', `/me/boost-orders/${o.id}/cancel`)
})
