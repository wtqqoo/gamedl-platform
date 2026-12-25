import { test, expect, type Page } from '@playwright/test'
import { API, CONSOLE, PASSWORD, USERS, apiLogin, consoleAs } from './helpers'

// 店主在订单详情里拉黑买家 → 买家不能再在这家店下单 → 店主在成员页取消拉黑。
// 按名字排在各业务流程之后，用它们留下的买家小李的订单。最后取消拉黑，不影响后面的测试。

async function shot(page: Page, name: string) {
  if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/${name}.png` })
}

// 用买家的身份给星耀的陪玩商品下单，返回状态码和错误信息（被拉黑时在报价之后就拦下，不会真建单）
async function tryOrder() {
  const t = await apiLogin(USERS.buyer, PASSWORD)
  const items = (await (await fetch(`${API}/market/shops/xingyao/boost-items`)).json()) as { items: { id: number; kind: string }[] }
  const item = items.items.find((i) => i.kind === 'companion')!
  const r = await fetch(`${API}/market/boost/orders`, {
    method: 'POST',
    headers: { 'content-type': 'application/json', authorization: `Bearer ${t.access_token}` },
    body: JSON.stringify({ item_id: item.id, server: '微信区', hours: 1, note: '晚上' }),
  })
  return { status: r.status, body: (await r.json()) as { error?: string } }
}

test('拉黑买家', async ({ browser }) => {
  const ownerCtx = await consoleAs(browser, USERS.owner, PASSWORD)
  const owner = await ownerCtx.newPage()
  await owner.goto(`${CONSOLE}/t/1/orders?tab=done`)
  await owner.getByRole('row', { name: /王者荣耀代练/ }).first().getByRole('button', { name: '详情' }).click()
  const drawer = owner.locator('.ant-drawer')
  await drawer.getByRole('button', { name: '拉黑买家' }).click()
  const modal = owner.locator('.ant-modal', { hasText: '拉黑这位买家' })
  await modal.locator('textarea').fill('多次恶意申诉')
  await owner.waitForTimeout(300)
  await shot(owner, 'console-block-buyer')
  await modal.getByRole('button', { name: '拉 黑' }).click()
  await expect(owner.getByText('已拉黑，对方不能再在本店下单')).toBeVisible()
  await expect(drawer.getByText('买家已拉黑')).toBeVisible()

  const r = await tryOrder()
  expect(r.status).toBe(400)
  expect(r.body.error).toContain('这家店暂时不接你的订单')

  // 成员页看到拉黑名单，取消拉黑
  await owner.goto(`${CONSOLE}/t/1/members`)
  const card = owner.locator('.ant-card', { hasText: '拉黑的买家' })
  const row = card.getByRole('row', { name: /多次恶意申诉/ })
  await expect(row).toContainText('代练')
  await owner.waitForTimeout(500)
  await shot(owner, 'console-blocked-buyers')
  await row.getByRole('button', { name: '取消拉黑' }).click()
  await owner.locator('.ant-popconfirm').getByRole('button', { name: /确\s*定|OK/ }).click()
  await expect(card).toContainText('没有拉黑的买家')
})
