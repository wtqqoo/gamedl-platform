import { test, expect, type Page } from '@playwright/test'
import { BUYER_WEB, mobile, visible } from './helpers'

// 首页按业务逛：代练按店铺逛，陪玩、租号、买号跨店铺直接列商品，点商品进下单页。
// 用的是演示数据（server/cmd/server/seed.go），这个文件按名字排在最前，跑的时候买号商品还没卖出。

async function shot(page: Page, name: string) {
  if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/${name}.png` })
}

test('首页跨店铺逛租号和买号', async ({ browser }) => {
  const ctx = await browser.newContext(mobile)
  const page = await ctx.newPage()
  await page.goto(`${BUYER_WEB}/pages/index/index`)
  await visible(page, '.pill', '王者荣耀').click()
  await expect(visible(page, '.shop', '星耀代练')).toBeVisible() // 默认是代练：按店铺逛

  await visible(page, '.biz-tab', '租号').click()
  const rental = visible(page, '.item', '王者荣耀星耀号出租')
  await expect(rental).toContainText('星耀代练')
  await expect(rental).toContainText('押金 ¥50')
  await expect(page.locator('.shop:visible')).toHaveCount(0)
  await shot(page, 'home-rental')

  await visible(page, '.biz-tab', '买号').click()
  const sale = visible(page, '.item', '王者荣耀王者 50 星账号')
  await expect(sale).toContainText('¥1288')
  await page.locator('.search:visible input').fill('没有这个号')
  await expect(page.getByText('没有找到相关商品')).toBeVisible()
  await page.locator('.search:visible input').fill('王者 50')
  await expect(sale).toBeVisible()
  await shot(page, 'home-sale')
  await sale.click()
  await expect(page).toHaveURL(/order\/sale\?slug=xingyao&item=\d+/)
  await expect(page.locator('.journey')).toContainText('¥1288')

  // 桌面版
  const desk = await browser.newContext({ viewport: { width: 1440, height: 900 } })
  const dp = await desk.newPage()
  await dp.goto(`${BUYER_WEB}/pages/index/index?game=wzry&biz=companion`)
  await expect(visible(dp, '.item', '王者荣耀陪玩开黑')).toContainText('星耀代练')
  await dp.waitForTimeout(500)
  await shot(dp, 'home-companion-desktop')

  for (const c of [ctx, desk]) await c.close()
})
