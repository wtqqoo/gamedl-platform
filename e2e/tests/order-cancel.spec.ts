import { test, expect } from '@playwright/test'
import { API, BUYER_WEB, PASSWORD, USERS, apiLogin, buyerAppAs, modalConfirm, uniInput, visible } from './helpers'

// 接单前取消：买家选取消原因 → 全额退款 → 商家在订单记录里看到原因。

test('买家选原因取消订单', async ({ browser }) => {
  const ctx = await buyerAppAs(browser, USERS.buyer)
  const buyer = await ctx.newPage()
  await buyer.goto(`${BUYER_WEB}/pages/shop/shop?slug=xingyao`)
  await visible(buyer, '.item', '王者荣耀排位代练').click()
  const rankRow = (label: string) => buyer.locator('.pickrow:visible', { hasText: label })
  await rankRow('当前段位').locator('.chip', { hasText: '白银' }).click()
  await rankRow('目标段位').locator('.chip', { hasText: '黄金' }).click()
  await uniInput(buyer, '微信号或 QQ 号').fill('wx_cancel_test')
  await uniInput(buyer, '游戏登录密码').fill('game-pass-123')
  await visible(buyer, '.cta', '提交订单并付款').click()
  await modalConfirm(buyer).click()
  await expect(buyer).toHaveURL(/orders\/detail\?id=\d+/)
  const orderId = Number(new URL(buyer.url()).searchParams.get('id'))
  await expect(buyer.getByText('待接单').first()).toBeVisible()

  await visible(buyer, '.btn', '取消订单').click()
  await expect(buyer.locator('.uni-actionsheet')).toContainText('为什么取消？')
  await buyer.waitForTimeout(500)
  if (process.env.SHOTS) await buyer.screenshot({ path: `${process.env.SHOTS}/buyer-cancel-reason.png` })
  await buyer.locator('.uni-actionsheet__cell', { hasText: '等太久没人接' }).click()
  await expect(buyer.locator('.uni-modal:visible')).toContainText('取消后全额退款')
  await modalConfirm(buyer).click()
  await expect(buyer.getByText('已退款').first()).toBeVisible()

  // 商家看订单记录
  const owner = await apiLogin(USERS.owner, PASSWORD)
  const r = await fetch(`${API}/console/tenants/1/boost-orders/${orderId}`, { headers: { authorization: `Bearer ${owner.access_token}` } })
  const d = (await r.json()) as { events: { type: string; note: string }[] }
  expect(d.events.find((e) => e.type === 'refund_requested')?.note).toContain('买家在接单前取消：等太久没人接')
  await ctx.close()
})
