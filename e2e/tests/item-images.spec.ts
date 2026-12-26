import { expect, test, type Page } from '@playwright/test'
import { BUYER_WEB, CONSOLE, PASSWORD, USERS, buyerAppAs, consoleAs, visible } from './helpers'

// 商品图片：店主在后台给卖号商品传 3 张截图 → 买家在店铺卡片上看到缩略图，下单页能翻看大图。

async function shot(page: Page, name: string) {
  if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/${name}.png` })
}

// 画几张带字的彩色图，截图里看得出是不同的图
async function pictures(page: Page) {
  const urls = await page.evaluate(() =>
    [
      ['#3b5bdb', '王者 50 星'],
      ['#c2255c', '全英雄'],
      ['#e8590c', '120 皮肤'],
    ].map(([bg, text]) => {
      const c = document.createElement('canvas')
      c.width = c.height = 240
      const g = c.getContext('2d')!
      g.fillStyle = bg
      g.fillRect(0, 0, 240, 240)
      g.fillStyle = '#fff'
      g.font = 'bold 30px sans-serif'
      g.textAlign = 'center'
      g.fillText(text, 120, 130)
      return c.toDataURL('image/png')
    }),
  )
  return urls.map((u, i) => ({ name: `p${i}.png`, mimeType: 'image/png', buffer: Buffer.from(u.split(',')[1], 'base64') }))
}

test('商品图片：后台上传，买家看缩略图和大图', async ({ browser }) => {
  const octx = await consoleAs(browser, USERS.owner, PASSWORD)
  const owner = await octx.newPage()
  await owner.goto(`${CONSOLE}/t/1/items`)
  await owner.getByRole('row', { name: /王者荣耀王者 50 星账号/ }).getByRole('button', { name: '编辑价格' }).click()
  const drawer = owner.locator('.ant-drawer', { hasText: '编辑卖号商品' })
  await drawer.locator('input[type=file]').setInputFiles(await pictures(owner))
  await expect(drawer.locator('.ant-upload-list-item img:visible')).toHaveCount(3)
  await owner.waitForTimeout(300)
  await shot(owner, 'console-item-images')
  await drawer.getByRole('button', { name: /保\s?存/ }).click()
  await expect(owner.locator('.ant-message')).toContainText('已保存')

  const bctx = await buyerAppAs(browser, USERS.buyer)
  const buyer = await bctx.newPage()
  await buyer.goto(`${BUYER_WEB}/pages/shop/shop?slug=xingyao`)
  await visible(buyer, '.pill', '买号').click()
  const card = visible(buyer, '.item', '王者荣耀王者 50 星账号')
  await expect(card.locator('.thumb')).toHaveCount(3)
  await card.click()
  await expect(buyer).toHaveURL(/order\/sale/)
  const gallery = buyer.locator('.gallery')
  await expect(gallery).toContainText('账号截图')
  await expect(gallery.locator('.pic')).toHaveCount(3)
  await buyer.waitForTimeout(300)
  await shot(buyer, 'buyer-item-images')
  await octx.close()
  await bctx.close()
})
