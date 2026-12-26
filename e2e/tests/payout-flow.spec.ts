import { test, expect, type Page } from '@playwright/test'
import { BUYER_WEB, CONSOLE, PASSWORD, USERS, buyerAppAs, consoleAs, visible } from './helpers'

// 打手结算：打手在工作台看到待结算收入 → 店主在后台“打手结算”里看到每单收入，线下打款后登记结算 → 打手看到已结算。
// 按名字排在陪玩和主流程之后，用它们留下的两笔打手阿强完成的订单。

async function shot(page: Page, name: string) {
  if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/${name}.png` })
}

test('打手收入和店铺结算', async ({ browser }) => {
  const boosterCtx = await buyerAppAs(browser, USERS.booster)
  const booster = await boosterCtx.newPage()
  await booster.goto(`${BUYER_WEB}/pages/booster/index`)
  const card = booster.locator('.earn:visible')
  await expect(card).toContainText('待结算收入')
  await expect(card).toContainText('2 单 · 分成 70%')
  await card.click()
  await expect(booster).toHaveURL(/booster\/earnings/)
  await expect(booster.getByText('2 单待结算')).toBeVisible()
  await expect(booster.locator('.badge:visible', { hasText: '待结算' })).toHaveCount(2)
  // 按月收入：两单都是本月完成的，最近 6 个月都列出来
  const months = booster.locator('.months:visible')
  await expect(months.locator('.bar')).toHaveCount(6)
  await expect(months).toContainText(/本月\s*2 单 · ¥/)
  await expect(months).toContainText('上月')
  await shot(booster, 'booster-earnings')

  // 店主登记结算
  const ownerCtx = await consoleAs(browser, USERS.owner, PASSWORD)
  const owner = await ownerCtx.newPage()
  await owner.goto(`${CONSOLE}/t/1/payouts`)
  // 只在上面的汇总表里找：结算后下面的结算记录里也会出现阿强
  const row = owner.locator('.ant-card', { hasText: '待结算合计' }).getByRole('row', { name: /阿强/ })
  await expect(row).toContainText('70%')
  await expect(row).toContainText('2 单')
  await owner.waitForTimeout(500)
  await shot(owner, 'console-payouts')
  await row.getByRole('button', { name: '结 算' }).click()
  const drawer = owner.locator('.ant-drawer', { hasText: '给 阿强 结算' })
  await expect(drawer.locator('.ant-table-row')).toHaveCount(2)
  await expect(drawer).toContainText('合计 2 单')
  await drawer.getByPlaceholder('备注').fill('微信转账')
  await owner.waitForTimeout(300)
  await shot(owner, 'console-settle')
  await drawer.getByRole('button', { name: /登记结算/ }).click()
  await owner.locator('.ant-modal-confirm').getByRole('button', { name: '已打款，登记' }).click()
  await expect(owner.locator('.ant-message')).toContainText('已登记结算')
  await expect(row).toContainText('—')
  const history = owner.locator('.ant-card', { hasText: '结算记录' })
  await expect(history).toContainText('微信转账')
  await expect(history).toContainText('2 单')

  // 打手看到已结算
  await booster.reload()
  await expect(booster.getByText('0 单待结算')).toBeVisible()
  await expect(booster.locator('.badge:visible', { hasText: '已结算' })).toHaveCount(2)
  await expect(booster.getByText('微信转账')).toBeVisible()
  await shot(booster, 'booster-earnings-settled')

  for (const c of [boosterCtx, ownerCtx]) await c.close()
})
