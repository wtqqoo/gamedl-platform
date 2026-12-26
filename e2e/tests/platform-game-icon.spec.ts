import { expect, test } from '@playwright/test'
import { BUYER_WEB, CONSOLE, PNG, USERS, adminConsole, buyerAppAs } from './helpers'

// 游戏图标：平台在游戏目录里给王者荣耀上传图标 → 列表里能看到图标 → 买家首页游戏名前出现图标。
// 用主流程记下的平台管理员登录，所以排在 main-flow 之后。

test('平台上传游戏图标，买家首页显示', async ({ browser }) => {
  const adminCtx = await adminConsole(browser)
  const admin = await adminCtx.newPage()
  await admin.goto(`${CONSOLE}/admin/games`)
  const row = admin.getByRole('row', { name: /王者荣耀/ })
  await row.getByRole('button', { name: '编辑' }).click()
  const drawer = admin.locator('.ant-drawer', { hasText: '编辑游戏' })
  await drawer.locator('input[type=file]').setInputFiles({ name: 'wzry.png', mimeType: 'image/png', buffer: PNG })
  await expect(drawer.locator('.ant-upload-list-item-done, .ant-upload-list-item img').first()).toBeVisible()
  await drawer.getByRole('button', { name: '保 存' }).click()
  await expect(admin.getByText('已保存')).toBeVisible()
  await expect(admin.locator('.ant-drawer-section', { hasText: '编辑游戏' })).toBeHidden()
  await expect(row.locator('.ant-avatar img')).toHaveAttribute('src', /\/storage\//)
  if (process.env.SHOTS) await admin.screenshot({ path: `${process.env.SHOTS}/console-game-icon.png` })

  const buyerCtx = await buyerAppAs(browser, USERS.buyer)
  const page = await buyerCtx.newPage()
  await page.goto(`${BUYER_WEB}/pages/index/index`)
  const pill = page.locator('.games:visible .pill', { hasText: '王者荣耀' })
  await expect(pill.locator('.gicon')).toBeVisible()
  if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/buyer-game-icon.png` })
  await buyerCtx.close()
  await adminCtx.close()
})
