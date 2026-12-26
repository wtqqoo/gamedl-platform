import { expect, test, type Page } from '@playwright/test'
import { BUYER_WEB, CONSOLE, PASSWORD, USERS, buyerAppAs, consoleAs } from './helpers'

// 打手邀请码：店主在后台“添加打手”里看到邀请码 → 新人在 App“我的 → 加入店铺当打手”输入 → 成为打手，进打手工作台。
// 用演示数据里没有任何身份的“新人小陈”，不影响其他用例的打手和买家。

async function shot(page: Page, name: string) {
  if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/${name}.png` })
}

test('打手用邀请码加入店铺', async ({ browser }) => {
  const octx = await consoleAs(browser, USERS.owner, PASSWORD)
  const owner = await octx.newPage()
  await owner.goto(`${CONSOLE}/t/1/boosters`)
  await owner.getByRole('button', { name: '添加打手' }).click()
  const modal = owner.locator('.ant-modal', { hasText: '邀请码' })
  const codeEl = modal.locator('.invite-code')
  await expect(codeEl).toHaveText(/^[2-9A-Z]{8}$/)
  const code = (await codeEl.textContent())!.trim()
  await owner.waitForTimeout(400) // 等弹窗动画
  await shot(owner, 'console-booster-invite')

  const nctx = await buyerAppAs(browser, USERS.newbie)
  const app = await nctx.newPage()
  await app.goto(`${BUYER_WEB}/pages/me/me`)
  await app.getByText('加入店铺当打手', { exact: true }).click()
  await expect(app).toHaveURL(/booster\/join/)
  await app.locator('input').first().fill(code.toLowerCase())
  await app.getByText('查找商家', { exact: true }).click()
  await expect(app.getByText('星耀代练工作室')).toBeVisible()
  await app.locator('input').nth(1).fill('小陈')
  await shot(app, 'booster-join')
  await app.getByText('加入', { exact: true }).click()
  await expect(app).toHaveURL(/booster\/index/)

  // 店主的打手列表里多了小陈
  await owner.keyboard.press('Escape')
  await owner.reload()
  await expect(owner.getByRole('row', { name: /小陈/ })).toContainText('接单中')
  await octx.close()
  await nctx.close()
})
