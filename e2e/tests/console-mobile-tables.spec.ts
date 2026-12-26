import { test, expect } from '@playwright/test'
import { CONSOLE, PASSWORD, USERS, apiLogin, mobile } from './helpers'

// 商家用手机看后台：表格不挤成一字一行，放不下就在表格里左右滑，整页不出横向滚动；钱包余额卡片一行一个。

test('手机上看后台订单表格', async ({ browser }) => {
  const t = await apiLogin(USERS.owner, PASSWORD)
  const ctx = await browser.newContext(mobile)
  await ctx.addInitScript((t) => localStorage.setItem('console.auth', JSON.stringify({ access: t.access_token, refresh: t.refresh_token })), t)
  const page = await ctx.newPage()
  await page.goto(`${CONSOLE}/t/1/orders`)
  const firstCell = page.locator('.ant-table-tbody tr.ant-table-row').first().locator('td').first()
  await expect(firstCell).toBeVisible()
  // 订单号一列不会被挤成一字一行（改之前有 500 多像素高）
  expect((await firstCell.boundingBox())!.height).toBeLessThan(120)
  const scroll = await page.locator('.ant-table-content').first().evaluate((el) => el.scrollWidth - el.clientWidth)
  expect(scroll).toBeGreaterThan(0)
  expect(await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)).toBeLessThanOrEqual(0)
  await page.waitForTimeout(300)
  if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/console-orders-mobile.png` })

  // 钱包的三个余额卡片在手机上一行一个，不挤在一起
  await page.goto(`${CONSOLE}/t/1/wallet`)
  const cards = page.locator('.ant-statistic')
  await expect(cards).toHaveCount(3)
  const [a, b] = [await cards.nth(0).boundingBox(), await cards.nth(1).boundingBox()]
  expect(b!.y).toBeGreaterThan(a!.y + a!.height)
  await ctx.close()
})
