import { test, expect, type Page } from '@playwright/test'
import { BUYER_WEB, CONSOLE, USERS, adminConsole, buyerAppAs, visible } from './helpers'

// 意见反馈：买家在“我的 → 意见反馈”提交 → 平台后台回复 → 买家看到回复。
// 按名字排在主流程之后，用它记下的平台管理员登录。

async function shot(page: Page, name: string) {
  if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/${name}.png` })
}

test('意见反馈', async ({ browser }) => {
  const buyerCtx = await buyerAppAs(browser, USERS.buyer)
  const buyer = await buyerCtx.newPage()
  await buyer.goto(`${BUYER_WEB}/pages/me/me`)
  await visible(buyer, '.menu', '意见反馈').click()
  await expect(buyer).toHaveURL(/pages\/me\/feedback/)
  await visible(buyer, '.chip', '建议').click()
  await buyer.locator('textarea:visible').fill('希望商品列表可以按价格从低到高排序')
  await visible(buyer, '.cta', '提交').click()
  await expect(buyer.getByText('已提交，感谢反馈')).toBeVisible()
  const card = visible(buyer, '.fb', '按价格从低到高')
  await expect(card).toContainText('处理中')

  const adminCtx = await adminConsole(browser)
  const admin = await adminCtx.newPage()
  await admin.goto(`${CONSOLE}/admin/feedback`)
  const row = admin.getByRole('row', { name: /按价格从低到高/ })
  await expect(row).toContainText(USERS.buyer)
  await row.getByRole('button', { name: /回\s*复/ }).click()
  const drawer = admin.locator('.ant-drawer')
  await drawer.locator('textarea').fill('收到，下个版本加上价格排序，谢谢建议！')
  await admin.waitForTimeout(300)
  await shot(admin, 'console-feedback')
  await drawer.getByRole('button', { name: '发送回复' }).click()
  await expect(admin.getByText('已回复，用户会在消息通知里看到')).toBeVisible()
  await expect(admin.getByText('没有待回复的反馈')).toBeVisible()

  await buyer.reload()
  await expect(card).toContainText('已回复')
  await expect(card).toContainText('下个版本加上价格排序')
  await buyer.waitForTimeout(300)
  await shot(buyer, 'buyer-feedback')
})
