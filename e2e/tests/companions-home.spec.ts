import { test, expect, type Page } from '@playwright/test'
import { BUYER_WEB, mobile, visible } from './helpers'

// 首页陪玩分栏：跨店铺列出公开了主页的陪玩师，点 Ta 直接进下单页并选好人。
// 按名字排在 companion-pick 之后，那时阿强已经公开了主页。

async function shot(page: Page, name: string) {
  if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/${name}.png` })
}

test('首页跨店铺找陪玩师', async ({ browser }) => {
  const ctx = await browser.newContext(mobile)
  const page = await ctx.newPage()
  await page.goto(`${BUYER_WEB}/pages/index/index?game=wzry&biz=companion`)
  const card = visible(page, '.companion', '阿强')
  await expect(card).toContainText('星耀代练 · ¥30/小时')
  await expect(card).toContainText('点 Ta')
  await expect(visible(page, '.item', '王者荣耀陪玩开黑')).toBeVisible() // 下面照常列陪玩商品
  await page.waitForTimeout(300)
  await shot(page, 'companions-home')

  // 搜索时只看商品
  await page.locator('.search:visible input').fill('开黑')
  await expect(page.locator('.companion:visible')).toHaveCount(0)
  await page.locator('.search:visible input').fill('')
  await expect(card).toBeVisible()

  await card.click()
  await expect(page).toHaveURL(/order\/companion\?slug=xingyao&item=\d+&booster=\d+/)
  await expect(visible(page, '.companion.on', '阿强')).toBeVisible()

  // 桌面版
  const desk = await browser.newContext({ viewport: { width: 1440, height: 900 } })
  const dp = await desk.newPage()
  await dp.goto(`${BUYER_WEB}/pages/index/index?game=wzry&biz=companion`)
  await expect(visible(dp, '.companion', '阿强')).toBeVisible()
  await dp.waitForTimeout(500)
  await shot(dp, 'companions-home-desktop')

  for (const c of [ctx, desk]) await c.close()
})
