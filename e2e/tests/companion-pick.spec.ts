import { test, expect, type Page } from '@playwright/test'
import { BUYER_WEB, CONSOLE, PASSWORD, USERS, buyerAppAs, consoleAs, modalConfirm, uniInput, visible } from './helpers'

// 陪玩点单：陪玩师在工作台上传头像、写介绍、公开主页 → 买家在店铺页看到陪玩师，点 Ta 下单付款
// → 只有被点的陪玩师能接 → 店主在后台打手列表里看到公开的主页。
// 排在“陪玩下单到完成”之后；这里接的单不验收，不影响后面打手结算的金额（只算已完成的单）。

async function shot(page: Page, name: string) {
  if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/${name}.png` })
}

// 96x96 的头像图
const AVATAR = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAGAAAABgCAIAAABt+uBvAAACv0lEQVR42u3QW1ITURSF4TUyJ+OARFEURVEURVFMIOQGgZCEcL+Db1Y5ifWsD4cHKMp90p3eu+lmV30DWOvH7i86AXau6AQYXtEJMLykE2D7kk7ggWKBBhd0AvQv6ATon9MJ0DunE3igWKCtMzoBumd0AnRP6QTYPKUTeKBYoI0TOgE6J3QCdI7pBFg/phN4oFigtSM6AdpHdAK0D5mvv38GsnznoXXIXES73JXLThSlTl6N0DygpdRpbrIcjMYBzWRSJzDbjMY+bWRY57qRyWzU92kg8zqBwXIPFAu0ukdtSnUC7fGo7VGVap1AdT9qu1RlEUhzP1Z2qcogkOp+FL2OdiMs71CPWSC9C6juUI9ZIL0LqA6pxy6Q2gVUhtRjFkjvggeKBfq5TT1mgfQuYGmbeswC6V3A0oB67AKpXcCPAfWYBdK74IFigb73qcqgjup+LPapyiCQ6n4s9qjKIpDmfnzrUZtqHe3xFoH0Ghksx9ctGlAKZLAcC1u0kXkdm9lY6NJMlnWsNuNLl5YyqWM52DrQmJnsp+LzJnORok4uOzG/yXxFu+Q7D/MbdAJ82qATeKBYoI8dOgHmOnQCzK3TCfBhnU7ggWKB3q/RCTC7RifAbJtOgHdt2nv0+Hc69lNRiC45lsLbFrVl2OUu7fGYaVGPapqb9C5gpkkNZmluZVI4gjdNZiuXNDdlewdlSqORCa8bzMS9qhNk8gvTDY7vHtYJxr+G6TrHcW/T3Mo0xkG8qjO1QtQJUn/EQ6gzTiO8XGUKhasTpHiKqVUmVdA6QdKzmKoxkULXuW6U5C9e1JhICQIl+ouHVidpIzxf4YhKUycY8TUmVziKktUJRjmOyWWOopyBRjiOZ8uMKmWdIPrdA8UCPa1SVuI6gXwfE1XKSh9Ivo+JCgWlr3Pd6P8F8KRCwQMJJBSA15Eb/QOkSSqlHPRRDwAAAABJRU5ErkJggg==', 'base64')

test('买家点名陪玩师下单', async ({ browser }) => {
  // ---------- 陪玩师设置主页 ----------
  const boosterCtx = await buyerAppAs(browser, USERS.booster)
  const booster = await boosterCtx.newPage()
  await booster.goto(`${BUYER_WEB}/pages/booster/index`)
  await expect(visible(booster, '.profile', '陪玩师主页')).toContainText('还没公开')
  await visible(booster, '.profile', '陪玩师主页').click()
  await expect(booster).toHaveURL(/booster\/profile/)
  const chooser = booster.waitForEvent('filechooser')
  await visible(booster, '.face-box', '上传头像').click()
  await (await chooser).setFiles({ name: 'me.png', mimeType: 'image/png', buffer: AVATAR })
  await expect(booster.locator('.face-box:visible image, .face-box:visible img').first()).toBeVisible()
  // 介绍里留联系方式会被拒
  await booster.locator('textarea:visible').fill('国服李白，加微信 abc12345 带你飞')
  await visible(booster, '.cta', '保存').click()
  await expect(booster.getByText('不能留手机号、微信、QQ')).toBeVisible()
  await booster.locator('textarea:visible').fill('国服李白、澜，打野位，声音偏低，晚上 8 点到 1 点在线')
  await expect(booster.getByText('不能留手机号、微信、QQ')).toBeHidden() // 等提示消失再截图
  await shot(booster, 'pick-profile')
  await visible(booster, '.cta', '保存').click()
  await expect(booster).toHaveURL(/booster\/index/)
  await expect(visible(booster, '.profile', '陪玩师主页')).toContainText('已公开')

  // ---------- 买家在店铺页点 Ta 下单 ----------
  const buyerCtx = await buyerAppAs(browser, USERS.buyer)
  const buyer = await buyerCtx.newPage()
  await buyer.goto(`${BUYER_WEB}/pages/shop/shop?slug=xingyao`)
  const card = visible(buyer, '.companion', '阿强')
  await expect(card).toContainText('国服李白、澜')
  await expect(card).toContainText('完成 1 单') // 上一个测试陪完的那单
  await card.scrollIntoViewIfNeeded()
  await shot(buyer, 'pick-shop')
  await card.click()
  await expect(buyer).toHaveURL(/order\/companion.*booster=\d+/)
  await expect(buyer.getByText('只有 阿强 能接这单')).toBeVisible()
  await expect(buyer.locator('.companion.on:visible')).toContainText('阿强')
  await uniInput(buyer, '游戏昵称或 ID').fill('小李，周末下午')
  await shot(buyer, 'pick-order')
  await visible(buyer, '.cta', '提交订单并付款').click()
  await expect(buyer.locator('.uni-modal:visible')).toContainText('模拟支付')
  await modalConfirm(buyer).click()
  await expect(buyer).toHaveURL(/orders\/detail\?id=\d+/)
  const orderId = Number(new URL(buyer.url()).searchParams.get('id'))
  await expect(buyer.getByText('等待你点名的 阿强 接单')).toBeVisible()
  await expect(buyer.getByText('点名陪玩师')).toBeVisible()

  // ---------- 陪玩师接单 ----------
  await booster.reload()
  const task = visible(booster, '.task', '小李，周末下午')
  await expect(task).toContainText('买家点名要你')
  await shot(booster, 'pick-pool')
  await task.locator('.btn', { hasText: '接单' }).click()
  await modalConfirm(booster).click()
  await expect(booster).toHaveURL(new RegExp(`booster/task\\?id=${orderId}`))

  // ---------- 店主在后台看到 ----------
  const ownerCtx = await consoleAs(browser, USERS.owner, PASSWORD)
  const owner = await ownerCtx.newPage()
  await owner.goto(`${CONSOLE}/t/1/boosters`)
  const row = owner.getByRole('row', { name: /阿强/ })
  await expect(row).toContainText('已公开，可点名')
  await expect(row).toContainText('国服李白')
  await expect(row.getByRole('button', { name: '撤下主页' })).toBeVisible()
  await owner.waitForTimeout(500) // 等表格淡入
  await shot(owner, 'pick-console-boosters')

  for (const c of [boosterCtx, buyerCtx, ownerCtx]) await c.close()
})
