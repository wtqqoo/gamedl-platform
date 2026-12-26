import { test, expect, type Page } from '@playwright/test'
import { API, BUYER_WEB, CONSOLE, PASSWORD, USERS, apiLogin, buyerAppAs, consoleAs, forgetLogin, uniInput } from './helpers'

// 账号与安全：换绑手机号要先验证原手机号；买家在 App 里改密码 → 所有登录失效、回到登录页 → 新密码能登录。最后把密码改回来，免得影响后面的测试。
// 后台右上角的账号菜单能打开“修改密码”，两次输入不一样时提示。

async function shot(page: Page, name: string) {
  if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/${name}.png` })
}

const NEW_PASSWORD = 'newpass789'

async function changePassword(token: string, oldPassword: string, newPassword: string) {
  const r = await fetch(`${API}/auth/password`, {
    method: 'POST',
    headers: { 'content-type': 'application/json', authorization: `Bearer ${token}` },
    body: JSON.stringify({ old_password: oldPassword, new_password: newPassword }),
  })
  return r.status
}

test('买家在 App 里修改登录密码', async ({ browser }) => {
  const old = await apiLogin(USERS.buyer, PASSWORD)
  const ctx = await buyerAppAs(browser, USERS.buyer)
  const page = await ctx.newPage()
  await page.goto(`${BUYER_WEB}/pages/me/me`)
  await page.getByText('账号与安全').click()
  await expect(page).toHaveURL(/account\/security/)
  await expect(page.locator('.menu', { hasText: '手机号' })).toContainText('138****0003')
  await expect(page.locator('.menu', { hasText: '登录密码' })).toContainText('已设置')

  // 换绑手机号要先验证原手机号
  await page.locator('.menu', { hasText: '手机号' }).click()
  await expect(uniInput(page, '原手机号验证码')).toBeVisible()
  await expect(page.getByText('发到 138****0003')).toBeVisible()
  await expect(uniInput(page, '新手机号验证码')).toBeVisible()
  await page.waitForTimeout(300)
  await shot(page, 'buyer-security-phone')
  await page.locator('.menu', { hasText: '手机号' }).click()

  await page.locator('.menu', { hasText: '登录密码' }).click()
  await uniInput(page, '原密码').fill(PASSWORD)
  await uniInput(page, '新密码，至少 8 位').fill(NEW_PASSWORD)
  await uniInput(page, '再输一次新密码').fill(NEW_PASSWORD + 'x')
  await expect(page.getByText('两次输入的新密码不一样')).toBeVisible()
  await uniInput(page, '再输一次新密码').fill(NEW_PASSWORD)
  await expect(page.getByText('两次输入的新密码不一样')).toHaveCount(0)
  await page.waitForTimeout(300)
  await shot(page, 'buyer-security')

  await page.locator('.cta', { hasText: '保存密码' }).click()
  await expect(page).toHaveURL(/login\/login/)
  forgetLogin(USERS.buyer)
  await ctx.close()

  // 原来的登录已经失效：刷新令牌不能再换新令牌
  const refreshed = await fetch(`${API}/auth/refresh`, {
    method: 'POST',
    headers: { 'content-type': 'application/json' },
    body: JSON.stringify({ refresh_token: old.refresh_token }),
  })
  expect(refreshed.status).toBe(401)

  // 新密码能登录；再改回原密码
  const fresh = await apiLogin(USERS.buyer, NEW_PASSWORD)
  expect(await changePassword(fresh.access_token, NEW_PASSWORD, PASSWORD)).toBe(204)
  forgetLogin(USERS.buyer)
  await apiLogin(USERS.buyer, PASSWORD)
})

test('后台账号菜单里修改密码', async ({ browser }) => {
  const ctx = await consoleAs(browser, USERS.owner, PASSWORD)
  const page = await ctx.newPage()
  await page.goto(`${CONSOLE}/`)
  await page.locator('.shell-header').getByText('店主小王').hover()
  await page.getByRole('menuitem', { name: '退出所有设备' }).waitFor()
  await page.getByRole('menuitem', { name: '修改密码' }).click()
  const dialog = page.getByRole('dialog', { name: '修改密码' })
  await dialog.getByLabel('原密码').fill(PASSWORD)
  await dialog.getByLabel('新密码').fill(NEW_PASSWORD)
  await dialog.getByLabel('再输一次').fill('different1')
  await dialog.getByRole('button', { name: /保\s*存/ }).click()
  await expect(dialog.getByText('两次输入不一样')).toBeVisible()
  await page.waitForTimeout(500)
  await shot(page, 'console-password')
  await dialog.getByRole('button', { name: /取\s*消/ }).click()
  await expect(dialog).toBeHidden()
  await ctx.close()
})
