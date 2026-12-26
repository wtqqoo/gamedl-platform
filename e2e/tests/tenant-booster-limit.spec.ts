import { test, expect, type Page } from '@playwright/test'
import { CONSOLE, PASSWORD, USERS, consoleAs } from './helpers'

// 打手接单上限：店主在打手页设置每人同时最多几单，最后改回不限，不影响后面的测试。

async function shot(page: Page, name: string) {
  if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/${name}.png` })
}

test('打手接单上限', async ({ browser }) => {
  const ownerCtx = await consoleAs(browser, USERS.owner, PASSWORD)
  const owner = await ownerCtx.newPage()
  await owner.goto(`${CONSOLE}/t/1/boosters`)
  await expect(owner.getByText('接单上限：')).toBeVisible()
  await expect(owner.getByText('不限', { exact: true })).toBeVisible()

  await owner.getByRole('button', { name: '修改' }).click()
  await owner.getByRole('spinbutton').fill('3')
  await owner.getByRole('button', { name: /保\s*存/ }).click()
  await expect(owner.getByText('已设置：每人同时最多 3 单')).toBeVisible()
  await expect(owner.getByText('每人同时最多 3 单', { exact: true })).toBeVisible()
  await owner.waitForTimeout(500)
  await shot(owner, 'console-booster-limit')

  await owner.reload()
  await expect(owner.getByText('每人同时最多 3 单', { exact: true })).toBeVisible()
  await owner.getByRole('button', { name: '修改' }).click()
  await owner.getByRole('spinbutton').fill('0')
  await owner.getByRole('button', { name: /保\s*存/ }).click()
  await expect(owner.getByText('已取消接单上限')).toBeVisible()
})
