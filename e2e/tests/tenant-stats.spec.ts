import { test, expect, type Page } from '@playwright/test'
import { CONSOLE, adminConsole } from './helpers'

// 平台后台“商家”列表上的经营概况：排在主流程之后（用它记下的平台登录），演示商家已经有成交、评价。

async function shot(page: Page, name: string) {
  if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/${name}.png` })
}

test('商家经营概况', async ({ browser }) => {
  const ctx = await adminConsole(browser)
  const admin = await ctx.newPage()
  await admin.goto(`${CONSOLE}/admin/tenants`)
  const row = admin.getByRole('row', { name: /星耀代练工作室/ })
  await expect(row.locator('.tenant-gmv')).toContainText(/¥[\d,.]+/)
  await expect(row.locator('.tenant-gmv')).toContainText(/[1-9]\d* 单/)
  await expect(row).toContainText('★')
  await admin.mouse.move(0, 0)
  await admin.waitForTimeout(500) // 等表格加载的淡入动画
  await shot(admin, 'admin-tenant-stats')

  // 切到近 7 天，数据照样在（都是今天的单）
  await admin.locator('.ant-segmented-item', { hasText: '近 7 天' }).click()
  await expect(admin.getByRole('columnheader', { name: '近 7 天成交' })).toBeVisible()
  await expect(row.locator('.tenant-gmv')).toContainText(/[1-9]\d* 单/)
  await ctx.close()
})
