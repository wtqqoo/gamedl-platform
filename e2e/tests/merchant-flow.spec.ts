import { test, expect, type Page } from '@playwright/test'
import { API, BUYER_WEB, CONSOLE, USERS, adminConsole, buyerAppAs, uniInput, visible } from './helpers'

// 商家入驻：用户在“我的”里点商家入驻，填申请 → 平台在后台审核通过、开通商家 → 用户看到已开通，店铺已经建好。
// 申请人用演示买家；排在主流程之后、打手结算之前，开通的新店铺不影响后面的流程。

async function shot(page: Page, name: string) {
  if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/${name}.png` })
}

test('商家入驻申请到开通', async ({ browser }) => {
  const userCtx = await buyerAppAs(browser, USERS.buyer)
  const user = await userCtx.newPage()
  await user.goto(`${BUYER_WEB}/pages/me/me`)
  await visible(user, '.menu', '商家入驻').click()
  await expect(user).toHaveURL(/merchant\/apply/)
  await uniInput(user, '例如 星耀代练工作室').fill('小李陪玩')
  await uniInput(user, '真实姓名').fill('李雷')
  await visible(user, '.chip', '王者荣耀').click()
  await visible(user, '.chip', '陪玩').click()
  await visible(user, '.chip', '代练').click()
  await user.locator('textarea:visible').fill('三个陪玩师，晚上 7 点到凌晨 2 点在线')
  await shot(user, 'apply-form')
  await visible(user, '.cta', '提交申请').click()
  await expect(user.getByText('审核中')).toBeVisible()
  await expect(user.getByText('平台正在审核')).toBeVisible()

  // 平台审核通过
  const adminCtx = await adminConsole(browser)
  const admin = await adminCtx.newPage()
  await admin.goto(`${CONSOLE}/admin/applications`)
  const row = admin.getByRole('row', { name: /小李陪玩/ })
  await expect(row).toContainText('李雷')
  await expect(row).toContainText('王者荣耀')
  await row.getByRole('button', { name: '审 核' }).click()
  const drawer = admin.locator('.ant-drawer', { hasText: '入驻申请：小李陪玩' })
  await expect(drawer).toContainText('三个陪玩师')
  await admin.waitForTimeout(500)
  await shot(admin, 'console-application')
  await drawer.getByRole('button', { name: '通过并开通' }).click()
  const modal = admin.locator('.ant-modal', { hasText: '通过并开通商家' })
  await modal.getByPlaceholder('例如 xiaoli').fill('xiaoli')
  await modal.getByRole('button', { name: '开 通' }).click()
  await expect(admin.locator('.ant-message')).toContainText('已开通商家')
  await expect(admin.getByRole('row', { name: /小李陪玩/ })).toHaveCount(0) // 不在待审核里了

  // 申请人看到已开通；店铺已经按申请建好
  await user.reload()
  await expect(user.getByText('已开通')).toBeVisible()
  await expect(user.getByText('用这个手机号登录商家后台')).toBeVisible()
  await shot(user, 'apply-approved')
  const shop = await (await fetch(`${API}/market/shops/xiaoli`)).json()
  expect(shop.shop.name).toBe('小李陪玩')
  expect(shop.games[0].companion_enabled).toBe(true)

  for (const c of [userCtx, adminCtx]) await c.close()
})
