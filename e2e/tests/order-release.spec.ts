import { expect, test } from '@playwright/test'
import { API, BUYER_WEB, PASSWORD, USERS, apiLogin, buyerAppAs, modalConfirm } from './helpers'

// 打手退单：接了单打不了，在任务页退单写原因，订单回到“待接单”。最后买家取消收尾。

async function call(token: string, method: string, path: string, body?: unknown) {
  const r = await fetch(API + path, {
    method,
    headers: { Authorization: 'Bearer ' + token, 'Content-Type': 'application/json' },
    body: body === undefined ? undefined : JSON.stringify(body),
  })
  expect(r.status, `${method} ${path}`).toBeLessThan(300)
  return r.status === 204 ? null : r.json()
}

test('打手退单，订单回到待接单', async ({ browser }) => {
  const buyerToken = (await apiLogin(USERS.buyer, PASSWORD)).access_token
  const boosterToken = (await apiLogin(USERS.booster, PASSWORD)).access_token
  const items = (await call(buyerToken, 'GET', '/market/shops/xingyao/boost-items')).items as { id: number; kind: string }[]
  const item = items.find((it) => it.kind === 'boost')!
  const o = await call(buyerToken, 'POST', '/market/boost/orders', {
    item_id: item.id, server: '微信区', from_rank: '钻石', to_rank: '星耀', account: { account: 'wx_rel', password: 'rel-pass' },
  })
  await call(buyerToken, 'POST', `/pay/orders/${o.order_no}/pay`, { channel: 'mock' })
  await call(buyerToken, 'POST', `/pay/mock/${o.order_no}/confirm`)
  await call(boosterToken, 'POST', `/booster/orders/${o.id}/accept`)

  const ctx = await buyerAppAs(browser, USERS.booster)
  const page = await ctx.newPage()
  await page.goto(`${BUYER_WEB}/pages/booster/task?id=${o.id}`)
  await page.getByText('退单', { exact: true }).click()
  await page.locator('.uni-modal:visible textarea').fill('今晚临时加班，打不了了')
  if (process.env.SHOTS) {
    await page.waitForTimeout(400) // 等弹窗动画
    await page.screenshot({ path: `${process.env.SHOTS}/booster-release.png` })
  }
  await modalConfirm(page).click()
  await expect(page).toHaveURL(/pages\/booster\/index/)

  const d = await call(buyerToken, 'GET', `/me/boost-orders/${o.id}`)
  expect(d.status).toBe('waiting')
  expect(d.events.at(-1).type).toBe('released')
  expect(d.events.at(-1).note).toContain('临时加班')

  await call(buyerToken, 'POST', `/me/boost-orders/${o.id}/cancel`, {})
  await ctx.close()
})
