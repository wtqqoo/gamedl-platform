import { test, expect, type Page } from '@playwright/test'
import { CONSOLE, PASSWORD, USERS, consoleAs } from './helpers'

// 订单消息的快捷回复：点常用语填进输入框，可以自己加；发出去和手打的一样。

async function shot(page: Page, name: string) {
  if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/${name}.png` })
}

test('订单消息快捷回复', async ({ browser }) => {
  const ctx = await consoleAs(browser, USERS.owner, PASSWORD)
  const owner = await ctx.newPage()
  await owner.goto(`${CONSOLE}/t/1/orders`)
  await owner.getByRole('row', { name: /王者荣耀代练/ }).first().getByRole('button', { name: '详情' }).click()
  const drawer = owner.locator('.ant-drawer', { hasText: '订单消息' })
  const input = drawer.getByPlaceholder('以店铺身份回复')
  const chips = drawer.locator('.quick-replies .ant-tag')
  await expect(chips).toHaveCount(4)

  await chips.filter({ hasText: '请问现在方便登录账号吗？' }).click()
  await expect(input).toHaveValue('请问现在方便登录账号吗？')

  // 自己加一条
  await drawer.getByRole('button', { name: '管理快捷回复' }).click()
  const dlg = owner.locator('.ant-modal', { hasText: '最多 20 条' })
  await dlg.getByPlaceholder('新的常用语，回车添加').fill('稍等，打手正在上号')
  await dlg.getByPlaceholder('新的常用语，回车添加').press('Enter')
  await expect(dlg.locator('.ant-list-item')).toHaveCount(5)
  await dlg.locator('.ant-modal-close').click()
  await expect(chips).toHaveCount(5)

  await chips.filter({ hasText: '稍等，打手正在上号' }).click()
  await expect(input).toHaveValue('请问现在方便登录账号吗？\n稍等，打手正在上号')
  await owner.waitForTimeout(300)
  await shot(owner, 'console-quick-replies')
  await drawer.getByRole('button', { name: '发 送' }).click()
  await expect(drawer.locator('.order-msg').last()).toContainText('稍等，打手正在上号')
  await expect(input).toHaveValue('')

  // 刷新后还在（存在浏览器里）
  await owner.reload()
  await owner.getByRole('row', { name: /王者荣耀代练/ }).first().getByRole('button', { name: '详情' }).click()
  await expect(drawer.locator('.quick-replies .ant-tag')).toHaveCount(5)
  await ctx.close()
})
