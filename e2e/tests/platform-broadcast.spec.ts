import { expect, test, type Page } from '@playwright/test'
import { BUYER_WEB, CONSOLE, USERS, adminConsole, buyerAppAs } from './helpers'

// 平台群发通知：平台在后台给全部打手发一条通知 → 打手在 App 消息里看到（正文里的“30 分钟”不会被当成金额）。
// 排在主流程之后（要复用平台管理员的登录）。

async function shot(page: Page, name: string) {
  if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/${name}.png` })
}

test('平台给打手群发通知', async ({ browser }) => {
  const actx = await adminConsole(browser)
  const admin = await actx.newPage()
  await admin.goto(`${CONSOLE}/admin/broadcasts`)
  await admin.getByText(/全部打手（\d+ 人）/).click()
  await admin.getByLabel('标题').fill('新版接单规则')
  await admin.getByLabel('内容').fill('从下周一起，接单后 30 分钟内要在订单消息里联系买家，超时未联系的订单商家可以改派。')
  await admin.getByRole('button', { name: /发\s?送/ }).click()
  await admin.locator('.ant-modal-confirm').getByRole('button', { name: '确认发送' }).click()
  await expect(admin.locator('.ant-message')).toContainText(/已发给 \d+ 人/)
  await expect(admin.getByRole('row', { name: /新版接单规则/ })).toContainText('全部打手')
  await expect(admin.locator('.ant-modal-confirm')).toBeHidden()
  await shot(admin, 'console-broadcast')

  const bctx = await buyerAppAs(browser, USERS.booster)
  const booster = await bctx.newPage()
  await booster.goto(`${BUYER_WEB}/pages/messages/list`)
  const item = booster.locator('.msg', { hasText: '新版接单规则' }).first()
  await expect(item).toContainText('30 分钟内')
  await shot(booster, 'booster-broadcast')
  await actx.close()
  await bctx.close()
})
