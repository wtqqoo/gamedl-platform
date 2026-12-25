import { test, expect, type Page } from '@playwright/test'
import { CONSOLE, PASSWORD, USERS, consoleAs } from './helpers'

// 店主复制商品：价格、介绍带过来，账号密码重新填，默认不上架。
// 按名字排在 sale-flow 之后，复制的是已经卖出的演示账号（卖出的也能复制，用来上架同款新号）。

async function shot(page: Page, name: string) {
  if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/${name}.png` })
}

test('复制商品', async ({ browser }) => {
  const ctx = await consoleAs(browser, USERS.owner, PASSWORD)
  const page = await ctx.newPage()
  await page.goto(`${CONSOLE}/t/1/items`)
  const row = page.getByRole('row', { name: /王者荣耀王者 50 星账号/ })
  await expect(row).toContainText('已售出')
  await expect(row.getByRole('button', { name: '编辑价格' })).toHaveCount(0)
  await row.getByRole('button', { name: '复制' }).click()

  const drawer = page.locator('.ant-drawer', { hasText: '复制卖号商品' })
  await expect(drawer.getByLabel('标题')).toHaveValue('王者荣耀王者 50 星账号（副本）')
  await expect(drawer.getByRole('spinbutton', { name: '一口价' })).toHaveValue(/1288/)
  await drawer.getByLabel('标题').fill('王者荣耀王者 30 星账号')
  await drawer.getByLabel('账号', { exact: true }).fill('qq10086')
  await drawer.getByLabel('密码', { exact: true }).fill('secret-pass')
  await page.waitForTimeout(300)
  await shot(page, 'item-copy')
  await drawer.getByRole('button', { name: /^保\s*存$/ }).click()
  await expect(page.locator('.ant-message')).toContainText('已保存')

  const copy = page.getByRole('row', { name: /王者荣耀王者 30 星账号/ })
  await expect(copy).toContainText('在售')
  await expect(copy.getByRole('switch')).not.toBeChecked() // 复制出来默认不上架
  await ctx.close()
})
