import { test, expect, type Page } from '@playwright/test'
import { BUYER_WEB, CONSOLE, PASSWORD, USERS, adminConsole, buyerAppAs, consoleAs, modalConfirm } from './helpers'

// 公告和横幅：平台发布首页横幅、买家公告、商家公告 → 买家首页看到横幅和公告条，点横幅进店
// → 商家后台顶部看到公告 → 平台下线商家公告（后面的测试不受影响）。
// 排在主流程之后：平台管理员沿用主流程的登录。

async function shot(page: Page, name: string) {
  if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/${name}.png` })
}

const BANNER = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAlgAAAEYCAIAAAAPtB96AAAMnUlEQVR42u3V5XaeRRgAwECAAi20SIBCksbq7p66t7hrcXd3d7fi7u5Q3P2m2PfsPvn2Evgx58w9TFtnz0BnT3/WFborY0JP75C+3tAX+of09Q2EsS2948L4rL93QmVimNTSMzkZaEwJUyvTwvRkbDImmRFmhlmV2eOKOUV3MjfMGzK+e35YEBYWXcmibELX4sqSsDQMNjoHJzaWheWVFWFlMqmxqnFQtjqsqaydXKwL6xsHZhvCxiktm8LmltFbsqmjDw6HVA4Nh2XTkgMOD0eEIytHJdMbR7fsf0w4NhyXzCiODycU+yUnhpNmFidXTglbi46tszpODadVTg9nZLM7zmzsm50Vzq6ck8xpnBvOa+yTnR8uSOYWF4aLwsWNvbNL5hWXVi4Ll4cr5id7ZVeGqypXh2sWDBl1bbguXD9k4agbwo0tI28KN2eLRt5SuTXcVuyZ3J4sbtwR7qzcFe5OliR7JPeEe8N9lfuXFg8UI5IHw0NDBkc8HB4JjxbDk8eyZcMfrzwRngzbGrtvW954KjxdeSY8m6xoPNfYLXs+vFB5cWXxUni5sWv2Snh1Vctr4fWWYW9kq4e9Gd6qvB3eydYku7wb3gvvVz5I1jY+LHZOPgofh0+SdcWn4bNip+Tz8MX64svKV2F70b59Q/vX4ZvKt+G7bGP798WOyQ/hx8pPyabGz+GXxg7Zr+G3ZHPxe/gj/Nloy/7aUvxd+Sf8G9pEKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIRilCEIhShCEUoQhGKUIQiFKEIRShCEYpQhCIUoQhFKEIR/l8j/A88R2YJvmWPuQAAAABJRU5ErkJggg==', 'base64')

test('公告和首页横幅', async ({ browser }) => {
  // ---------- 平台发布 ----------
  const adminCtx = await adminConsole(browser)
  const admin = await adminCtx.newPage()
  await admin.goto(`${CONSOLE}/admin/announcements`)
  await expect(admin.getByText('还没有公告和横幅')).toBeVisible()
  const drawer = admin.locator('.ant-drawer', { hasText: '发布公告或横幅' })
  const publish = async (fill: () => Promise<void>) => {
    await admin.getByRole('button', { name: /发\s*布/ }).click()
    await fill()
    await drawer.getByRole('button', { name: /保\s*存/ }).click()
    await expect(admin.locator('.ant-message')).toContainText('已保存')
    await expect(drawer.getByRole('button', { name: /保\s*存/ })).toBeHidden()
  }
  await publish(async () => {
    await drawer.getByLabel('首页横幅').check()
    await drawer.locator('input[type=file]').setInputFiles({ name: 'banner.png', mimeType: 'image/png', buffer: BANNER })
    await expect(drawer.locator('.ant-upload-list-item-done, .ant-upload-list-item img').first()).toBeVisible()
    await drawer.getByLabel('标题').fill('交易由平台托管，验收后才结算')
    await drawer.getByLabel('链接（选填）').fill('/pages/shop/shop?slug=xingyao')
  })
  await publish(async () => {
    await drawer.getByLabel('标题').fill('春节期间客服时间调整')
    await drawer.getByLabel('内容（选填）').fill('除夕到初三，客服在线时间为 10:00 到 18:00，订单托管和自动退款照常。')
  })
  await publish(async () => {
    await drawer.getByLabel(/商家（后台顶部）/).check()
    await drawer.getByLabel('标题').fill('提现到账时间说明')
    await drawer.getByLabel('内容（选填）').fill('工作日 16 点前申请的提现当天处理，节假日顺延。')
  })
  await expect(admin.getByRole('row', { name: /显示中/ })).toHaveCount(3)
  await expect(admin.locator('.ant-message-notice')).toHaveCount(0, { timeout: 8000 }) // 等提示消失再截图
  await admin.mouse.move(600, 600) // 鼠标移开，免得右上角菜单弹出来
  await admin.waitForTimeout(300)
  await shot(admin, 'notice-admin')

  // ---------- 买家首页 ----------
  const buyerCtx = await buyerAppAs(browser, USERS.buyer)
  const buyer = await buyerCtx.newPage()
  await buyer.goto(`${BUYER_WEB}/pages/index/index`)
  await expect(buyer.locator('.banner:visible')).toContainText('交易由平台托管')
  const bar = buyer.locator('.notice:visible')
  await expect(bar).toContainText('春节期间客服时间调整')
  await expect(bar).not.toContainText('提现到账') // 商家公告不给买家看
  await shot(buyer, 'notice-home')
  await bar.click()
  await expect(buyer.locator('.uni-modal:visible')).toContainText('客服在线时间为 10:00 到 18:00')
  await modalConfirm(buyer).click()
  await buyer.locator('.banner:visible').click()
  await expect(buyer).toHaveURL(/shop\/shop\?slug=xingyao/)

  // ---------- 商家后台 ----------
  const ownerCtx = await consoleAs(browser, USERS.owner, PASSWORD)
  const owner = await ownerCtx.newPage()
  await owner.goto(`${CONSOLE}/t/1/dashboard`)
  const alert = owner.locator('.ant-alert', { hasText: '平台公告：提现到账时间说明' })
  await expect(alert).toContainText('节假日顺延')
  await expect(owner.locator('.ant-alert', { hasText: '春节期间' })).toHaveCount(0)
  await owner.waitForTimeout(400)
  await shot(owner, 'notice-tenant')
  await alert.locator('.ant-alert-close-icon').click()
  await expect(alert).toBeHidden()
  await owner.reload()
  await expect(owner.getByText('经营看板').first()).toBeVisible()
  await expect(owner.locator('.ant-alert', { hasText: '提现到账时间说明' })).toHaveCount(0) // 关掉的不再显示

  // ---------- 平台下线商家公告 ----------
  const row = admin.getByRole('row', { name: /提现到账时间说明/ })
  await row.getByRole('switch').click()
  await expect(row).toContainText('已下线')

  for (const c of [adminCtx, buyerCtx, ownerCtx]) await c.close()
})
