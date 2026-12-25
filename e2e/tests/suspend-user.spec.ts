import { test, expect, type Page } from '@playwright/test'
import { API, BUYER_WEB, CONSOLE, PASSWORD, USERS, adminConsole, apiLogin, buyerAppAs } from './helpers'

// 平台停用账号：平台在“用户”里找到买家、写原因停用 → 买家马上用不了，提示账号已被停用 → 平台恢复。
// 排在主流程之后（用它记下的平台登录）。停用会吊销刷新令牌，但后面的测试只用访问令牌，恢复后照常能用。

async function shot(page: Page, name: string) {
  if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/${name}.png` })
}

test('平台停用和恢复账号', async ({ browser }) => {
  const buyerCtx = await buyerAppAs(browser, USERS.buyer)
  const buyer = await buyerCtx.newPage()
  await buyer.goto(`${BUYER_WEB}/pages/orders/list`)
  await expect(buyer.locator('.olist')).toBeVisible()

  const adminCtx = await adminConsole(browser)
  const admin = await adminCtx.newPage()
  await admin.goto(`${CONSOLE}/admin/users`)
  await admin.getByPlaceholder('手机号或昵称').fill(USERS.buyer)
  await admin.getByPlaceholder('手机号或昵称').press('Enter')
  const row = admin.getByRole('row', { name: new RegExp(USERS.buyer) })
  await expect(row).toContainText('正常')
  await row.getByRole('button', { name: '停用' }).click()
  const dlg = admin.locator('.ant-modal', { hasText: '停用原因' })
  await dlg.getByRole('textbox').fill('多次恶意申诉，骗取退款')
  await dlg.getByRole('button', { name: /停\s*用/ }).click()
  await expect(row).toContainText('已停用')

  // 买家马上用不了：手上的令牌返回“账号已停用”，App 退出登录
  const { access_token } = await apiLogin(USERS.buyer, PASSWORD)
  const r = await fetch(`${API}/me/boost-orders`, { headers: { authorization: `Bearer ${access_token}` } })
  expect(r.status).toBe(401)
  expect(((await r.json()) as { code: string }).code).toBe('account_disabled')
  await buyer.reload()
  await expect(buyer.getByText('登录后查看你的订单')).toBeVisible()

  // 列表全部用户：截图里能看到商家成员和打手身份
  await admin.getByPlaceholder('手机号或昵称').fill('')
  await admin.getByPlaceholder('手机号或昵称').press('Enter')
  await expect(admin.getByRole('row', { name: /店主小王/ })).toContainText('店主')
  await admin.mouse.move(0, 0)
  await shot(admin, 'admin-users')

  await admin.getByRole('row', { name: new RegExp(USERS.buyer) }).getByRole('button', { name: '恢复' }).click()
  await admin.locator('.ant-modal-confirm').getByRole('button', { name: /恢\s*复/ }).click()
  await expect(admin.getByRole('row', { name: new RegExp(USERS.buyer) })).toContainText('正常')

  for (const c of [adminCtx, buyerCtx]) await c.close()
})
