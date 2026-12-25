import { test, expect, type Page } from '@playwright/test'
import { BUYER_WEB, USERS, buyerAppAs, mobile, visible } from './helpers'

// 陪玩师在线状态：打手在工作台点“开始接单”，买家在店铺页看到 Ta 在线、排在前面；停止后不再显示。
// 按名字排在 companion-pick 之后，那时阿强已经公开了主页。

async function shot(page: Page, name: string) {
  if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/${name}.png` })
}

test('陪玩师开始接单后显示在线', async ({ browser }) => {
  const boosterCtx = await buyerAppAs(browser, USERS.booster)
  const booster = await boosterCtx.newPage()
  await booster.goto(`${BUYER_WEB}/pages/booster/index`)
  const card = visible(booster, '.profile', '休息中')
  await expect(card).toBeVisible()
  await card.locator('uni-switch').click()
  await expect(visible(booster, '.profile', '接单中')).toContainText('自动下线')
  await expect(booster.locator('.uni-toast:visible')).toHaveCount(0, { timeout: 5000 })
  await shot(booster, 'companion-online-workbench')

  const buyerCtx = await browser.newContext(mobile)
  const buyer = await buyerCtx.newPage()
  await buyer.goto(`${BUYER_WEB}/pages/shop/shop?slug=xingyao`)
  const companion = visible(buyer, '.companion', '阿强')
  await expect(companion.locator('.online')).toHaveText('在线')
  await expect(companion.locator('.online-dot')).toBeVisible()
  await companion.scrollIntoViewIfNeeded()
  await shot(buyer, 'companion-online-shop')

  // 停止接单
  await visible(booster, '.profile', '接单中').locator('uni-switch').click()
  await expect(visible(booster, '.profile', '休息中')).toBeVisible()
  await buyer.reload()
  await expect(visible(buyer, '.companion', '阿强').locator('.online')).toHaveCount(0)

  for (const c of [boosterCtx, buyerCtx]) await c.close()
})
