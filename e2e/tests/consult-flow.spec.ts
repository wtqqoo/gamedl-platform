import { expect, test, type Page } from '@playwright/test'
import { BUYER_WEB, CONSOLE, PASSWORD, USERS, buyerAppAs, consoleAs, uniInput } from './helpers'

// 售前咨询：买家在店铺页点“咨询商家”提问 → 店主在后台“咨询”页看到未读、回复 → 买家看到回复，消息里有入口。

async function shot(page: Page, name: string) {
  if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/${name}.png` })
}

test('买家咨询商家，店铺回复', async ({ browser }) => {
  const bctx = await buyerAppAs(browser, USERS.buyer)
  const buyer = await bctx.newPage()
  await buyer.goto(`${BUYER_WEB}/pages/shop/shop?slug=xingyao`)
  await buyer.getByText('咨询商家', { exact: true }).click()
  await expect(uniInput(buyer, '输入要咨询的问题')).toBeVisible()
  await uniInput(buyer, '输入要咨询的问题').fill('星耀上王者大概几天？加我 QQ 12345678')
  await buyer.getByText('发送', { exact: true }).click()
  await expect(uniInput(buyer, '输入要咨询的问题')).toHaveValue('')
  await expect(buyer.locator('.bubble-row.mine').last()).toContainText('星耀上王者大概几天')
  await expect(buyer.locator('.bubble-row.mine').last()).toContainText('[联系方式已隐藏]')

  // 店主：菜单“咨询”，列表里有未读，点开回复
  const octx = await consoleAs(browser, USERS.owner, PASSWORD)
  const owner = await octx.newPage()
  await owner.goto(`${CONSOLE}/t/1/consults`)
  const row = owner.locator('.consult-item').first()
  await expect(row).toContainText('星耀上王者大概几天')
  await expect(row.locator('.ant-badge-count')).toHaveText('1')
  await row.click()
  await expect(owner.getByText('星耀上王者大概几天？加我 [联系方式已隐藏]', { exact: true }).last()).toBeVisible()
  await owner.getByLabel('回复内容').fill('一般 2 到 3 天，直接下单就行')
  await owner.getByRole('button', { name: /发\s?送/ }).click()
  await expect(owner.getByText('一般 2 到 3 天，直接下单就行', { exact: true }).last()).toBeVisible() // 列表预览刷新后也会出现一次
  await expect(row.locator('.ant-badge-count')).toHaveCount(0) // 打开后未读清零
  await shot(owner, 'console-consults')

  // 买家：对话里出现店铺回复（轮询），消息页的“店铺咨询”里能找到这家店
  await expect(buyer.locator('.bubble-row:not(.mine)').last()).toContainText('一般 2 到 3 天', { timeout: 10000 })
  await shot(buyer, 'buyer-consult')
  await buyer.goto(`${BUYER_WEB}/pages/messages/list`)
  await buyer.getByText('店铺咨询', { exact: true }).click()
  await expect(buyer.locator('.consult-row').first()).toContainText('一般 2 到 3 天')

  await bctx.close()
  await octx.close()
})
