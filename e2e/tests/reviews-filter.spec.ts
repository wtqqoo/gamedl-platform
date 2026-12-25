import { test, expect, type Page } from '@playwright/test'
import { CONSOLE, PASSWORD, USERS, consoleAs } from './helpers'

// 商家后台评价筛选：全部、差评、未回复。排在评价流程之后，那里留了一条 5 星好评并已回复。

async function shot(page: Page, name: string) {
  if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/${name}.png` })
}

test('评价筛选', async ({ browser }) => {
  const ctx = await consoleAs(browser, USERS.owner, PASSWORD)
  const owner = await ctx.newPage()
  await owner.goto(`${CONSOLE}/t/1/reviews`)
  const rows = owner.locator('.ant-table-tbody tr.ant-table-row')
  await expect(rows.first()).toContainText('店铺回复')
  await owner.waitForTimeout(300)
  await shot(owner, 'console-reviews-filter')

  await owner.locator('.ant-segmented-item', { hasText: '差评' }).click()
  await expect(owner.getByText('没有差评')).toBeVisible()

  await owner.locator('.ant-segmented-item', { hasText: '未回复' }).click()
  await expect(owner.locator('.ant-table')).not.toContainText('店铺回复')

  await owner.locator('.ant-segmented-item', { hasText: '全部' }).click()
  await expect(rows.first()).toContainText('店铺回复')
  await ctx.close()
})
