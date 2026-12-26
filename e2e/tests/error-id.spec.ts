import { expect, test } from '@playwright/test'
import { API, BUYER_WEB, CONSOLE, PASSWORD, USERS, buyerAppAs, consoleAs } from './helpers'

// 服务器出错时，前端的提示后面带上请求编号（响应头 X-Request-Id），用户截图反馈后能在日志里找到这次请求。
test('服务器出错的提示带编号', async ({ browser, request }) => {
  // 真实后端每个响应都带编号
  const res = await request.get(`${API}/market/games`)
  expect(res.headers()['x-request-id']).toMatch(/^[0-9a-f]{8}$/)

  const fail = { status: 500, headers: { 'Content-Type': 'application/json', 'X-Request-Id': 'a1b2c3d4' }, body: JSON.stringify({ error: '服务器内部错误' }) }

  // 买家端：订单列表加载失败，toast 里有编号
  const bctx = await buyerAppAs(browser, USERS.buyer)
  const buyer = await bctx.newPage()
  await buyer.route(/\/api\/v1\/me\/boost-orders(\?|$)/, (r) => r.fulfill(fail))
  await buyer.goto(`${BUYER_WEB}/pages/orders/list`)
  await expect(buyer.getByText('服务器内部错误（编号 a1b2c3d4）')).toBeVisible()
  await bctx.close()

  // 后台：经营看板加载失败，提示里有编号
  const octx = await consoleAs(browser, USERS.owner, PASSWORD)
  const owner = await octx.newPage()
  await owner.route('**/api/v1/console/tenants/1/dashboard*', (r) => r.fulfill(fail))
  await owner.goto(`${CONSOLE}/t/1/dashboard`)
  await expect(owner.locator('.ant-message')).toContainText('服务器内部错误（编号 a1b2c3d4）')
  await octx.close()
})
