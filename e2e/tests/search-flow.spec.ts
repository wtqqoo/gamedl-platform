import { test, expect, type Page } from '@playwright/test'
import { BUYER_WEB, mobile, visible } from './helpers'

// 全站搜索：首页搜索框回车进搜索页，一次搜游戏、店铺和商品；商品按业务筛，点进下单页；
// 搜索历史记在本机；首页当前游戏里搜不到时可以一键去全站搜。
// 按名字排在 sale-flow 之后，演示的买号已经卖出，不会出现在结果里。

async function shot(page: Page, name: string) {
  if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/${name}.png` })
}

test('全站搜索游戏、店铺和商品', async ({ browser }) => {
  const ctx = await browser.newContext(mobile)
  const page = await ctx.newPage()
  await page.goto(`${BUYER_WEB}/pages/index/index?game=wzry`)
  await expect(visible(page, '.shop', '星耀代练')).toBeVisible()

  // 首页搜索框回车
  const homeInput = page.locator('.search:visible input')
  await homeInput.fill('王者')
  await homeInput.press('Enter')
  await expect(page).toHaveURL(/pages\/search\/search\?q=/)
  await expect(visible(page, '.chip.game', '王者荣耀')).toBeVisible()
  const shop = visible(page, '.shop', '星耀代练')
  await expect(shop).toContainText('王者荣耀') // 开通的游戏
  await expect(visible(page, '.item', '王者荣耀排位代练')).toContainText('星耀代练 · 王者荣耀')
  await expect(visible(page, '.item', '王者荣耀陪玩开黑')).toBeVisible()
  await expect(visible(page, '.item', '王者荣耀星耀号出租')).toBeVisible()
  await expect(page.locator('.item:visible', { hasText: '王者 50 星账号' })).toHaveCount(0) // 已卖出
  await page.waitForTimeout(300)
  await shot(page, 'search-results')

  // 按业务筛，点商品进下单页
  await visible(page, '.sort', '租号').click()
  await expect(page.locator('.item:visible')).toHaveCount(1)
  await visible(page, '.item', '王者荣耀星耀号出租').click()
  await expect(page).toHaveURL(/order\/rental\?slug=xingyao&item=\d+/)
  await page.goBack()
  await expect(page).toHaveURL(/pages\/search\/search/)

  // 换个搜不到的词
  const input = page.locator('.head .search input')
  await input.fill('没有这个东西')
  await visible(page, '.go', '搜索').click()
  await expect(page.getByText('没有找到和“没有这个东西”相关的游戏、店铺或商品')).toBeVisible()

  // 不带词进来：显示搜索历史和全部游戏，点历史再搜
  await page.goto(`${BUYER_WEB}/pages/search/search`)
  await expect(visible(page, '.chip', '没有这个东西')).toBeVisible()
  await expect(visible(page, '.chip', '英雄联盟手游')).toBeVisible()
  await shot(page, 'search-start')
  await visible(page, '.chip', '王者').click()
  await expect(visible(page, '.item', '王者荣耀陪玩开黑')).toBeVisible()
  await expect(input).toHaveValue('王者')
  await visible(page, '.chip.game', '王者荣耀').click()
  await expect(page).toHaveURL(/\?game=wzry/) // 首页是首个页面，地址里不带路径
  await expect(visible(page, '.pill.on', '王者荣耀')).toBeVisible()

  // 首页当前游戏里搜不到：一键去全站搜
  await visible(page, '.biz-tab', '陪玩').click()
  await homeInput.fill('星耀号')
  await expect(page.getByText('没有找到相关商品')).toBeVisible()
  await visible(page, '.search-all', '在全部游戏里搜“星耀号”').click()
  await expect(page).toHaveURL(/pages\/search\/search\?q=/)
  await expect(visible(page, '.item', '王者荣耀星耀号出租')).toBeVisible()

  // 桌面版
  const desk = await browser.newContext({ viewport: { width: 1440, height: 900 } })
  const dp = await desk.newPage()
  await dp.goto(`${BUYER_WEB}/pages/search/search?q=${encodeURIComponent('王者')}`)
  await expect(visible(dp, '.item', '王者荣耀陪玩开黑')).toBeVisible()
  await dp.waitForTimeout(500)
  await shot(dp, 'search-desktop')

  for (const c of [ctx, desk]) await c.close()
})
