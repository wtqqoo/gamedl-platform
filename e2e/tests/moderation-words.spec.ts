import { test, expect, type Page } from '@playwright/test'
import { CONSOLE, PASSWORD, USERS, adminConsole, consoleAs } from './helpers'

// 违禁词：平台加词 → 店主改商品介绍时被拦下，提示是哪个词 → 平台删掉词。
// 排在主流程之后（用它记下的平台登录），最后把词删掉，不影响后面的流程。

async function shot(page: Page, name: string) {
  if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/${name}.png` })
}

test('违禁词拦截', async ({ browser }) => {
  const adminCtx = await adminConsole(browser)
  const admin = await adminCtx.newPage()
  await admin.goto(`${CONSOLE}/admin/banned-words`)
  await expect(admin.getByText('还没有违禁词')).toBeVisible()
  await admin.getByPlaceholder(/一行一个/).fill('外挂、代打包赢\n脚本')
  await admin.getByRole('button', { name: /添\s*加/ }).click()
  await expect(admin.locator('.ant-message')).toContainText('加了 3 个词')
  await expect(admin.locator('.banned-words .ant-tag')).toHaveCount(3)
  await admin.mouse.move(0, 0)
  await shot(admin, 'admin-banned-words')

  // 店主改商品介绍，换了写法也被拦下
  const ownerCtx = await consoleAs(browser, USERS.owner, PASSWORD)
  const owner = await ownerCtx.newPage()
  await owner.goto(`${CONSOLE}/t/1/items`)
  await owner.getByRole('row', { name: /王者荣耀排位代练/ }).getByRole('button', { name: '编辑价格' }).click()
  const drawer = owner.locator('.ant-drawer')
  await drawer.getByLabel('介绍').fill('上星耀、冲王者，外 挂辅助稳上分')
  await drawer.getByRole('button', { name: /^保\s*存$/ }).click()
  await expect(owner.locator('.ant-message')).toContainText('平台不允许的词“外挂”')
  await owner.waitForTimeout(500) // 等提示的淡入动画
  await shot(owner, 'tenant-banned-word')
  await owner.keyboard.press('Escape')

  // 平台删掉全部词
  for (const w of ['外挂', '代打包赢', '脚本']) {
    await admin.locator('.banned-words .ant-tag', { hasText: w }).click()
    await admin.locator('.ant-popover').getByRole('button', { name: /删\s*除/ }).click()
    await expect(admin.locator('.banned-words .ant-tag', { hasText: w })).toHaveCount(0)
  }
  await expect(admin.getByText('还没有违禁词')).toBeVisible()

  for (const c of [adminCtx, ownerCtx]) await c.close()
})
