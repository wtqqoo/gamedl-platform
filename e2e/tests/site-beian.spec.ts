import { test, expect } from '@playwright/test'
import { BUYER_WEB, CONSOLE, mobile, visible } from './helpers'

// 备案号：后端配了 ICP_NO、POLICE_NO（见 scripts/backend.sh 里的假号码），买家网页底部和后台登录页显示，链接到备案查询网站。

test('网页底部显示备案号', async ({ browser }) => {
  const ctx = await browser.newContext(mobile)
  const page = await ctx.newPage()
  await page.goto(`${BUYER_WEB}/pages/index/index`)
  const icp = page.locator('.beian a', { hasText: '京ICP备00000000号-1' })
  await expect(icp).toHaveAttribute('href', 'https://beian.miit.gov.cn/')
  await expect(page.locator('.beian a', { hasText: '京公网安备11010502000001号' })).toHaveAttribute(
    'href',
    'https://beian.mps.gov.cn/#/query/webSearch?code=11010502000001',
  )
  // 店铺页这类不在底部导航里的页面不显示
  await page.goto(`${BUYER_WEB}/pages/shop/shop?slug=xingyao`)
  await expect(visible(page, '.item', '王者荣耀排位代练')).toBeVisible()
  await expect(page.locator('.beian')).toHaveCount(0)
  await page.goto(`${BUYER_WEB}/pages/me/me`)
  await icp.scrollIntoViewIfNeeded()
  if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/buyer-beian.png` })
  await ctx.close()

  const admin = await browser.newContext({ viewport: { width: 1280, height: 800 } })
  const login = await admin.newPage()
  await login.goto(`${CONSOLE}/login`)
  await expect(login.locator('.beian a', { hasText: '京ICP备00000000号-1' })).toHaveAttribute('href', 'https://beian.miit.gov.cn/')
  if (process.env.SHOTS) await login.screenshot({ path: `${process.env.SHOTS}/console-beian.png` })
  await admin.close()
})
