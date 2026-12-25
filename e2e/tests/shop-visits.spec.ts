import { test, expect, type Page } from '@playwright/test'
import { BUYER_WEB, CONSOLE, PASSWORD, USERS, consoleAs, mobile } from './helpers'

// 店铺访客统计：买家打开店铺页记一次，店主在经营看板里看到访客数和下单转化。

async function shot(page: Page, name: string) {
  if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/${name}.png` })
}

test('店铺访客统计', async ({ browser }) => {
  const ownerCtx = await consoleAs(browser, USERS.owner, PASSWORD)
  const owner = await ownerCtx.newPage()
  await owner.goto(`${CONSOLE}/t/1/dashboard`)
  const kpi = owner.locator('.ant-card', { hasText: '店铺访客' }).first()
  const value = async () => Number((await kpi.locator('.ant-statistic-content-value').innerText()).replace(/,/g, ''))
  await expect(kpi.locator('.ant-statistic-content-value')).toBeVisible()
  const before = await value()

  // 两位新访客，其中一位刷新了一次：访客 +2
  for (let i = 0; i < 2; i++) {
    const ctx = await browser.newContext(mobile)
    const p = await ctx.newPage()
    const visited = p.waitForResponse((r) => r.url().includes('/market/shops/xingyao/visit') && r.status() === 204)
    await p.goto(`${BUYER_WEB}/pages/shop/shop?slug=xingyao`)
    await visited
    if (i === 0) {
      const again = p.waitForResponse((r) => r.url().includes('/visit') && r.status() === 204)
      await p.reload()
      await again
    }
    await ctx.close()
  }

  await owner.reload()
  await expect.poll(value).toBe(before + 2)
  await expect(kpi).toContainText('转化')
  await owner.locator('.ant-segmented-item', { hasText: '店铺访客' }).click()
  await owner.waitForTimeout(500)
  await shot(owner, 'shop-visits')
  await ownerCtx.close()
})
