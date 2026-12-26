import { expect, test } from '@playwright/test'
import { CONSOLE, PASSWORD, USERS, consoleAs } from './helpers'

// 商家同时做代练、陪玩、租号时，订单页可以只看某一个业务。
// 排在 companion-flow 和 main-flow 之后：那时店里已经有代练单和陪玩单。
test('订单按业务筛选', async ({ browser }) => {
  const ctx = await consoleAs(browser, USERS.owner, PASSWORD)
  const page = await ctx.newPage()
  await page.goto(`${CONSOLE}/t/1/orders`)
  const rows = page.locator('.ant-table-tbody tr.ant-table-row')
  await expect(rows.first()).toBeVisible()
  await expect(rows.filter({ hasText: '代练' }).first()).toBeVisible()
  await expect(rows.filter({ hasText: '陪玩' }).first()).toBeVisible()

  await page.getByLabel('业务').click()
  await page.locator('.ant-select-item-option', { hasText: '陪玩' }).click()
  await expect(rows.filter({ hasText: '代练' })).toHaveCount(0)
  await expect(rows.first()).toContainText('陪玩')
  if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/order-kind-filter.png` })

  await page.getByLabel('业务').click()
  await page.locator('.ant-select-item-option', { hasText: '全部业务' }).click()
  await expect(rows.filter({ hasText: '代练' }).first()).toBeVisible()
  await ctx.close()
})
