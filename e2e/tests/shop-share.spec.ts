import { test, expect, type Page } from '@playwright/test'
import { BUYER_WEB, CONSOLE, PASSWORD, USERS, consoleAs, mobile } from './helpers'

// 店主在后台拿店铺链接和二维码，复制、下载；买家打开链接直接进店。

async function shot(page: Page, name: string) {
  if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/${name}.png` })
}

test('分享店铺链接和二维码', async ({ browser }) => {
  const ctx = await consoleAs(browser, USERS.owner, PASSWORD)
  await ctx.grantPermissions(['clipboard-read', 'clipboard-write'], { origin: CONSOLE })
  const page = await ctx.newPage()
  await page.goto(`${CONSOLE}/t/1/shops`)
  await page.getByRole('button', { name: '分享店铺' }).first().click()
  const modal = page.locator('.ant-modal', { hasText: '分享店铺：星耀代练' })
  const link = `${BUYER_WEB}/pages/shop/shop?slug=xingyao`
  await expect(modal.locator('input')).toHaveValue(link)
  await expect(modal.locator('canvas')).toBeVisible()

  await modal.getByRole('button', { name: '复制链接' }).click()
  await expect(page.getByText('链接已复制')).toBeVisible()
  expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(link)

  const [download] = await Promise.all([page.waitForEvent('download'), modal.getByRole('button', { name: '下载二维码图片' }).click()])
  expect(download.suggestedFilename()).toBe('shop-xingyao-qrcode.png')
  expect((await import('node:fs')).readFileSync((await download.path())!).subarray(1, 4).toString()).toBe('PNG')
  await expect(page.locator('.ant-message-notice')).toHaveCount(0, { timeout: 5000 })
  await shot(page, 'shop-share')

  // 买家打开链接
  const buyer = await browser.newContext(mobile)
  const bp = await buyer.newPage()
  await bp.goto(link)
  await expect(bp.getByText('星耀代练').first()).toBeVisible()
  await expect(bp.locator('.item:visible', { hasText: '王者荣耀排位代练' })).toBeVisible()

  for (const c of [ctx, buyer]) await c.close()
})
