import { test, expect, type Page } from '@playwright/test'
import { API, CONSOLE, PASSWORD, PNG, USERS, apiLogin, consoleAs } from './helpers'

// 商家后台上传图片：店铺图标，以及租号申请扣押金时附截图。后台和图片上传地址不在同一个源，顺便验证跨域上传。
// 这个文件按名字排在最后：它会让演示租号进入申诉，前面的租号流程要先跑完。

async function shot(page: Page, name: string) {
  if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/${name}.png` })
}

async function call(token: string, method: string, path: string, body?: unknown) {
  const r = await fetch(API + path, {
    method,
    headers: { Authorization: 'Bearer ' + token, 'Content-Type': 'application/json' },
    body: body === undefined ? undefined : JSON.stringify(body),
  })
  expect(r.status, `${method} ${path}`).toBeLessThan(300)
  return r.status === 204 ? null : r.json()
}

test('后台上传店铺图标和扣押金截图', async ({ browser }) => {
  const ownerCtx = await consoleAs(browser, USERS.owner, PASSWORD)
  const owner = await ownerCtx.newPage()

  // ---------- 店铺图标 ----------
  await owner.goto(`${CONSOLE}/t/1/shops`)
  await owner.getByRole('button', { name: '编辑店铺' }).first().click()
  const modal = owner.locator('.ant-modal', { hasText: '编辑店铺' })
  await modal.locator('input[type=file]').setInputFiles({ name: 'logo.png', mimeType: 'image/png', buffer: PNG })
  await expect(modal.locator('.ant-upload-list-item img')).toHaveAttribute('src', /\/storage\/files\/u\/\d+\/shop\//)
  await shot(owner, 'console-shop-logo')
  await modal.getByRole('button', { name: /确\s*定|OK/ }).click()
  await expect(owner.locator('.ant-message')).toContainText('已保存')
  await expect(owner.locator('.ant-avatar img').first()).toHaveAttribute('src', /\/storage\/files\//)

  // ---------- 买家租号、提前归还（接口直接调） ----------
  const buyer = (await apiLogin(USERS.buyer, PASSWORD)).access_token
  const items = (await call(buyer, 'GET', '/market/shops/xingyao/boost-items')).items as { id: number; kind: string }[]
  const rental = items.find((it) => it.kind === 'rental')!
  const o = await call(buyer, 'POST', '/market/boost/orders', { item_id: rental.id, hours: 1 })
  await call(buyer, 'POST', `/pay/orders/${o.order_no}/pay`, { channel: 'mock' })
  await call(buyer, 'POST', `/pay/mock/${o.order_no}/confirm`)
  await call(buyer, 'POST', `/me/boost-orders/${o.id}/return`)

  // ---------- 店主申请扣押金，附截图 ----------
  await owner.goto(`${CONSOLE}/t/1/orders`)
  const row = owner.getByRole('row', { name: new RegExp(o.order_no) })
  await expect(row).toContainText('待验号')
  await row.getByRole('button', { name: '详情' }).click()
  await owner.locator('.ant-drawer').getByRole('button', { name: '申请扣押金' }).click()
  const claim = owner.locator('.ant-modal', { hasText: '申请扣押金' })
  await claim.getByLabel('要扣的金额（元）').fill('20')
  await claim.getByLabel('原因（买家和平台都能看到）').fill('传说皮肤被分解')
  await claim.locator('input[type=file]').setInputFiles([
    { name: 'a.png', mimeType: 'image/png', buffer: PNG },
    { name: 'b.png', mimeType: 'image/png', buffer: PNG },
  ])
  await expect(claim.locator('.ant-upload-list-item img:visible')).toHaveCount(2)
  await owner.waitForTimeout(500)
  await shot(owner, 'console-claim-images')
  await claim.getByRole('button', { name: '提交给平台' }).click()
  await expect(owner.locator('.ant-message')).toContainText('等平台裁定')

  // 订单记录里能看到截图
  const drawer = owner.locator('.ant-drawer')
  await expect(drawer.locator('.ant-timeline .ant-image img')).toHaveCount(2)
  await owner.waitForTimeout(500)
  await shot(owner, 'console-claim-timeline')

  await ownerCtx.close()
})
