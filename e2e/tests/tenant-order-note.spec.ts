import { test, expect, type Page } from '@playwright/test'
import { CONSOLE, PASSWORD, USERS, consoleAs } from './helpers'

// 订单内部备注：店主在订单详情里写备注，关掉再打开还在。

async function shot(page: Page, name: string) {
  if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/${name}.png` })
}

test('订单内部备注', async ({ browser }) => {
  const ownerCtx = await consoleAs(browser, USERS.owner, PASSWORD)
  const owner = await ownerCtx.newPage()
  await owner.goto(`${CONSOLE}/t/1/orders?tab=done`)
  const row = owner.getByRole('row', { name: /王者荣耀代练/ }).first()
  await row.getByRole('button', { name: '详情' }).click()
  const drawer = owner.locator('.ant-drawer')
  await expect(drawer).toContainText('只有本店成员看得到')
  await drawer.getByPlaceholder(/买家要求晚上 10 点后上号/).fill('买家是老客户，下次优先安排阿强')
  await drawer.getByRole('button', { name: '保存备注' }).click()
  await expect(owner.getByText('备注已保存')).toBeVisible()
  await expect(drawer).toContainText('店主小王')
  await owner.waitForTimeout(500)
  await shot(owner, 'console-order-note')

  await drawer.locator('.ant-drawer-close').click()
  await expect(owner.locator('.ant-drawer-open')).toHaveCount(0)
  await row.getByRole('button', { name: '详情' }).click()
  await expect(drawer.locator('textarea').first()).toHaveValue('买家是老客户，下次优先安排阿强')
})
