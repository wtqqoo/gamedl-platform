import { test, expect, type Page } from '@playwright/test'
import { API, CONSOLE, PASSWORD, USERS, adminConsole, consoleAs } from './helpers'

// 平台下架违规商品：平台在“商品巡查”里下架并写原因 → 买家看不到 → 商家看到原因、不能自己上架 →
// 平台恢复 → 商家重新上架。排在主流程之后（用它记下的平台登录），最后商品恢复上架，不影响后面的流程。

async function shot(page: Page, name: string) {
  if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/${name}.png` })
}

const TITLE = '王者荣耀排位代练'
const onShop = async () => {
  const r = await fetch(`${API}/market/shops/xingyao/boost-items?game=wzry`)
  const { items } = (await r.json()) as { items: { title: string }[] }
  return items.some((it) => it.title === TITLE)
}

test('平台下架和恢复商品', async ({ browser }) => {
  expect(await onShop()).toBe(true)

  const adminCtx = await adminConsole(browser)
  const admin = await adminCtx.newPage()
  await admin.goto(`${CONSOLE}/admin/items`)
  await admin.getByPlaceholder('搜商品标题').fill('排位')
  await admin.getByPlaceholder('搜商品标题').press('Enter')
  const row = admin.getByRole('row', { name: new RegExp(TITLE) })
  await expect(row).toContainText('星耀代练工作室')
  await expect(row).toContainText('上架中')
  await row.getByRole('button', { name: '下架' }).click()
  const dlg = admin.locator('.ant-modal', { hasText: '下架原因' })
  await dlg.getByRole('textbox').fill('标题夸大宣传，请删去“包上王者”后联系平台恢复')
  await dlg.getByRole('button', { name: /下\s*架/ }).click()
  await expect(row).toContainText('已下架')
  await admin.mouse.move(0, 0)
  await shot(admin, 'admin-items')
  expect(await onShop()).toBe(false)

  // 商家：看到原因，开关不能打开，编辑里也有提示
  const ownerCtx = await consoleAs(browser, USERS.owner, PASSWORD)
  const owner = await ownerCtx.newPage()
  await owner.goto(`${CONSOLE}/t/1/items`)
  const mine = owner.getByRole('row', { name: new RegExp(TITLE) })
  await expect(mine).toContainText('平台已下架')
  await expect(mine.getByRole('switch')).toBeDisabled()
  await mine.getByRole('button', { name: '编辑价格' }).click()
  await expect(owner.locator('.ant-drawer')).toContainText('标题夸大宣传')
  await owner.waitForTimeout(300)
  await shot(owner, 'tenant-item-blocked')
  await owner.keyboard.press('Escape')

  // 平台恢复，商家自己重新上架
  await admin.locator('.ant-segmented-item', { hasText: '已下架' }).click()
  await expect(row).toBeVisible()
  await row.getByRole('button', { name: '恢复' }).click()
  await admin.locator('.ant-modal-confirm').getByRole('button', { name: /恢\s*复/ }).click()
  await expect(admin.locator('.ant-message')).toContainText('已恢复')
  await expect(row).toHaveCount(0) // 已下架列表里没了

  await owner.reload()
  await expect(mine).not.toContainText('平台已下架')
  await mine.getByRole('switch').click()
  await expect(mine.getByRole('switch')).toBeChecked()
  await expect.poll(onShop).toBe(true)

  for (const c of [adminCtx, ownerCtx]) await c.close()
})
