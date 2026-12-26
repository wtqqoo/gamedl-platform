import { expect, test } from '@playwright/test'
import { API, BUYER_WEB, PASSWORD, USERS, apiLogin, buyerAppAs } from './helpers'

// 买家下单后发现密码填错，在订单详情里重新填写账号密码，不用取消重下。
// 最后取消这笔订单（待接单全额退款），不影响后面的结算和评价流程。

async function call(token: string, method: string, path: string, body?: unknown) {
  const r = await fetch(API + path, {
    method,
    headers: { Authorization: 'Bearer ' + token, 'Content-Type': 'application/json' },
    body: body === undefined ? undefined : JSON.stringify(body),
  })
  expect(r.status, `${method} ${path}`).toBeLessThan(300)
  return r.status === 204 ? null : r.json()
}

test('买家修改代练账号密码', async ({ browser }) => {
  const token = (await apiLogin(USERS.buyer, PASSWORD)).access_token
  const items = (await call(token, 'GET', '/market/shops/xingyao/boost-items')).items as { id: number; kind: string }[]
  const item = items.find((it) => it.kind === 'boost')!
  const o = await call(token, 'POST', '/market/boost/orders', {
    item_id: item.id, server: '微信区', from_rank: '黄金', to_rank: '铂金', account: { account: 'wx_old', password: 'typo-pass' },
  })
  await call(token, 'POST', `/pay/orders/${o.order_no}/pay`, { channel: 'mock' })
  await call(token, 'POST', `/pay/mock/${o.order_no}/confirm`)

  const ctx = await buyerAppAs(browser, USERS.buyer)
  const page = await ctx.newPage()
  await page.goto(`${BUYER_WEB}/pages/orders/detail?id=${o.id}`)
  await page.getByText('修改账号密码').click()
  const sheet = page.locator('.sheet', { hasText: '修改游戏账号' })
  await sheet.locator('uni-input', { hasText: '微信号或 QQ 号' }).locator('input').fill('wx_new')
  await sheet.locator('uni-input', { hasText: '新的游戏登录密码' }).locator('input').fill('right-pass')
  if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/order-account-sheet.png` })
  await sheet.getByText('保存', { exact: true }).click()
  await expect(sheet).toBeHidden()
  await expect(page.getByText('更新了游戏账号', { exact: true })).toBeVisible()
  if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/order-account-done.png` })

  // 收尾：取消订单
  await call(token, 'POST', `/me/boost-orders/${o.id}/cancel`)
  await ctx.close()
})
