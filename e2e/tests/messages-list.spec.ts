import { test, expect, type Page } from '@playwright/test'
import { BUYER_WEB, USERS, buyerAppAs } from './helpers'

// 消息列表：一页 20 条，点“加载更多”或滑到底带上最后一条的 id 接着取；“未读”只列没读过的，旁边是未读总数。
// 演示数据里买家的通知不到一页，这里用假的通知接口（45 条，其中 id 为 3 的倍数的未读），只测页面怎么翻页和筛选。

async function shot(page: Page, name: string) {
  if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/${name}.png` })
}

const TOTAL = 45
const isUnread = (id: number) => id % 3 === 0
const notice = (id: number) => ({
  id,
  kind: 'boost.message',
  title: isUnread(id) ? '店铺发来新消息' : '订单已完成',
  body: `王者荣耀 代练 星耀→王者：第 ${id} 条通知`,
  ref_type: 'boost_order',
  ref_id: 1,
  read_at: isUnread(id) ? null : '2026-12-20T10:00:00Z',
  created_at: new Date(Date.UTC(2026, 11, 1) + id * 3600_000).toISOString(),
})

test('消息列表翻页和只看未读', async ({ browser }) => {
  const ctx = await buyerAppAs(browser, USERS.buyer)
  const page = await ctx.newPage()
  const asked: string[] = []
  await page.route('**/api/v1/me/notifications?*', async (route) => {
    const u = new URL(route.request().url())
    asked.push(u.search)
    const before = Number(u.searchParams.get('before_id') || TOTAL + 1)
    const limit = Number(u.searchParams.get('limit'))
    const items = []
    for (let id = before - 1; id > 0 && items.length < limit; id--) if (u.searchParams.get('unread') !== '1' || isUnread(id)) items.push(notice(id))
    await route.fulfill({ json: { items } })
  })
  await page.route('**/api/v1/me/notifications/unread-count', (route) => route.fulfill({ json: { count: 15 } }))

  await page.goto(`${BUYER_WEB}/pages/messages/list`)
  const rows = page.locator('.msg')
  await expect(rows).toHaveCount(20)
  await expect(rows.first()).toContainText('第 45 条通知')
  await page.locator('.more', { hasText: '加载更多' }).click()
  await expect(rows).toHaveCount(40)
  await page.locator('.more', { hasText: '加载更多' }).click()
  await expect(rows).toHaveCount(TOTAL)
  await expect(page.locator('.more')).toHaveCount(0)
  expect(asked.slice(0, 3)).toEqual(['?limit=20', '?limit=20&before_id=26', '?limit=20&before_id=6'])

  const tab = page.locator('.pill', { hasText: '未读' })
  await expect(tab).toContainText('15')
  await tab.click()
  await expect(rows).toHaveCount(15)
  await expect(page.locator('.msg .msg-dot:not(.on)')).toHaveCount(0)
  expect(asked).toContain('?limit=20&unread=1')
  await page.waitForTimeout(500)
  await shot(page, 'buyer-messages-unread')
  await ctx.close()
})
