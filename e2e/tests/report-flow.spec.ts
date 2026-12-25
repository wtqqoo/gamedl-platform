import { test, expect, type Page } from '@playwright/test'
import { BUYER_WEB, CONSOLE, PASSWORD, USERS, adminConsole, buyerAppAs, consoleAs, visible } from './helpers'

// 举报：买家举报商品和店铺 → 平台在后台下架商品、驳回店铺举报 → 买家收到处理结果
// → 店主收到下架通知，改好后重新上架（后面的测试还要用这个商品）。

async function shot(page: Page, name: string) {
  if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/${name}.png` })
}

test('举报商品和店铺到平台处理', async ({ browser }) => {
  // ---------- 买家举报 ----------
  const buyerCtx = await buyerAppAs(browser, USERS.buyer)
  const buyer = await buyerCtx.newPage()
  await buyer.goto(`${BUYER_WEB}/pages/shop/shop?slug=xingyao`)
  await visible(buyer, '.item', '王者荣耀排位代练').click()
  await expect(buyer).toHaveURL(/order\/create/)
  await visible(buyer, '.report-link', '举报这个商品').click()
  const sheet = buyer.locator('.sheet:visible')
  await expect(sheet).toContainText('王者荣耀排位代练')
  await sheet.locator('.chip', { hasText: '引导私下交易' }).click()
  await sheet.locator('textarea').fill('商品描述里让买家加私聊，说私下转账便宜')
  await shot(buyer, 'report-sheet')
  await sheet.locator('.btn', { hasText: '提交举报' }).click()
  await expect(buyer.getByText('已提交，平台会尽快核实')).toBeVisible()
  // 处理完之前不能重复举报
  await visible(buyer, '.report-link', '举报这个商品').click()
  await buyer.locator('.sheet:visible .chip', { hasText: '虚假宣传' }).click()
  await buyer.locator('.sheet:visible .btn', { hasText: '提交举报' }).click()
  await expect(buyer.getByText('你已经举报过了，平台正在处理')).toBeVisible()
  await buyer.locator('.sheet:visible .btn', { hasText: '取消' }).click()

  await buyer.goto(`${BUYER_WEB}/pages/shop/shop?slug=xingyao`)
  await visible(buyer, '.report-link', '举报这家店').click()
  await buyer.locator('.sheet:visible .chip', { hasText: '虚假宣传或货不对板' }).click()
  await buyer.locator('.sheet:visible .btn', { hasText: '提交举报' }).click()
  await expect(buyer.getByText('已提交，平台会尽快核实')).toBeVisible()

  // ---------- 平台处理 ----------
  const adminCtx = await adminConsole(browser)
  const admin = await adminCtx.newPage()
  await admin.goto(`${CONSOLE}/admin/dashboard`)
  await expect(admin.locator('.ant-card', { hasText: '举报待处理' }).last()).toContainText('2')
  await admin.goto(`${CONSOLE}/admin/reports`)
  const itemRow = admin.getByRole('row', { name: /王者荣耀排位代练/ })
  await expect(itemRow).toContainText('引导私下交易')
  await expect(itemRow).toContainText(USERS.buyer)
  await itemRow.getByRole('button', { name: /^处\s*理$/ }).click()
  const drawer = admin.locator('.ant-drawer', { hasText: '举报商品：王者荣耀排位代练' })
  await expect(drawer).toContainText('说私下转账便宜')
  await admin.waitForTimeout(500)
  await shot(admin, 'report-console')
  await drawer.getByRole('button', { name: /^处\s*理$/ }).click()
  const modal = admin.locator('.ant-modal', { hasText: '处理举报' })
  await expect(modal.getByLabel('下架这个商品')).toBeChecked() // 默认选下架
  await modal.locator('textarea').fill('商品描述引导站外交易')
  await modal.getByRole('button', { name: '确认处理' }).click()
  await expect(admin.locator('.ant-message')).toContainText('已处理，已通知举报人')

  const shopRow = admin.getByRole('row', { name: /星耀代练/ }).filter({ hasText: '虚假宣传' })
  await shopRow.getByRole('button', { name: /^处\s*理$/ }).click()
  await admin.locator('.ant-drawer', { hasText: '举报店铺' }).getByRole('button', { name: /^驳\s*回$/ }).click()
  const reject = admin.locator('.ant-modal', { hasText: '驳回举报' })
  await reject.getByRole('button', { name: /^驳\s*回$/ }).click()
  await expect(reject).toContainText('请写驳回原因')
  await reject.locator('textarea').fill('店铺资料和商品描述一致')
  await reject.getByRole('button', { name: /^驳\s*回$/ }).click()
  await expect(admin.getByText('没有待处理的举报')).toBeVisible()

  // ---------- 买家收到结果；商品已下架 ----------
  await buyer.goto(`${BUYER_WEB}/pages/messages/list`)
  await expect(buyer.getByText('举报已处理').first()).toBeVisible()
  await expect(buyer.getByText('平台已下架该商品').first()).toBeVisible()
  await expect(buyer.getByText('举报未成立').first()).toBeVisible()
  await shot(buyer, 'report-notices')
  await buyer.goto(`${BUYER_WEB}/pages/shop/shop?slug=xingyao`)
  await expect(visible(buyer, '.item', '王者荣耀陪玩开黑')).toBeVisible()
  await expect(buyer.locator('.item', { hasText: '王者荣耀排位代练' })).toHaveCount(0)

  // ---------- 店主收到通知，重新上架 ----------
  const ownerCtx = await consoleAs(browser, USERS.owner, PASSWORD)
  const owner = await ownerCtx.newPage()
  await owner.goto(`${CONSOLE}/t/1/items`)
  const row = owner.getByRole('row', { name: /王者荣耀排位代练/ })
  await row.getByRole('switch').click()
  await expect(row.getByRole('switch')).toBeChecked()

  for (const c of [buyerCtx, adminCtx, ownerCtx]) await c.close()
})
