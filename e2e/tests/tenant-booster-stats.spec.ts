import { test, expect, type Page } from '@playwright/test'
import { CONSOLE, PASSWORD, USERS, consoleAs } from './helpers'

// 商家后台打手页的接单表现。按名字排在主流程和陪玩之后，用它们留下的两笔阿强完成的订单。

async function shot(page: Page, name: string) {
  if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/${name}.png` })
}

test('打手接单表现', async ({ browser }) => {
  const ownerCtx = await consoleAs(browser, USERS.owner, PASSWORD)
  const owner = await ownerCtx.newPage()
  await owner.goto(`${CONSOLE}/t/1/boosters`)
  await expect(owner.getByRole('columnheader', { name: '完成', exact: true })).toBeVisible()
  const row = owner.getByRole('row', { name: /阿强/ })
  // 昵称、陪玩师主页、分成、手上、完成、准时率……
  await expect(row.getByRole('cell').nth(4)).toHaveText('2')
  await expect(row.getByRole('cell').nth(5)).toHaveText('100%')
  await owner.waitForTimeout(500)
  await shot(owner, 'console-booster-stats')

  await owner.locator('.ant-segmented-item', { hasText: '近 7 天' }).click()
  await expect(owner.locator('.ant-segmented-item-selected')).toHaveText('近 7 天')
  await expect(row.getByRole('cell').nth(4)).toHaveText('2')
})
