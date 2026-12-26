import { test, expect } from '@playwright/test'
import { CONSOLE, mobile } from './helpers'

// 商家常用手机登录后台：手机上登录页只显示表单，不出横向滚动条。

test('手机上打开后台登录页', async ({ browser }) => {
  const ctx = await browser.newContext(mobile)
  const page = await ctx.newPage()
  await page.goto(`${CONSOLE}/login`)
  await expect(page.getByPlaceholder('手机号')).toBeVisible()
  await expect(page.locator('.login-hero')).toBeHidden()
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)
  expect(overflow).toBeLessThanOrEqual(0)
  const box = await page.getByPlaceholder('手机号').boundingBox()
  expect(box && box.x >= 16 && box.x + box.width <= 390 - 16).toBeTruthy()
  if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/console-login-mobile.png` })
  await ctx.close()
})
