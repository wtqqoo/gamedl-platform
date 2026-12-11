import { api } from '@/api'
import { ApiError } from './request'
import { yuan } from './format'
// #ifdef H5
import QRCode from 'qrcode'
// #endif

// 付款结果：paid 已付款；cancelled 用户放弃；pending 已拉起支付但还没确认到账；
// redirect 已跳转到支付页面（手机网页、电脑网页支付），付完会回到订单详情
export type PayResult = 'paid' | 'cancelled' | 'pending' | 'redirect'

const CHANNEL_NAMES: Record<string, string> = { wechat: '微信支付', alipay: '支付宝' }

function modal(title: string, content: string, confirmText = '确认', showCancel = true) {
  return new Promise<boolean>((resolve) => {
    uni.showModal({
      title, content, confirmText, showCancel, cancelText: '取消', confirmColor: '#CC4E00',
      success: (r) => resolve(!!r.confirm), fail: () => resolve(false),
    })
  })
}

function pickChannel(list: string[]) {
  if (list.length <= 1) return Promise.resolve(list[0] || '')
  return new Promise<string>((resolve) => {
    uni.showActionSheet({
      itemList: list.map((c) => CHANNEL_NAMES[c] || c),
      success: (r) => resolve(list[r.tapIndex]),
      fail: () => resolve(''),
    })
  })
}

const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms))

// waitPaid 向后端确认是否到账（带 sync=1，后端会向渠道查单，不只等支付通知）
export async function waitPaid(no: string, times = 5) {
  for (let i = 0; i < times; i++) {
    const o = await api.payOrder(no, true)
    if (o.status === 'paid') return true
    if (o.status !== 'pending') return false
    await sleep(1500)
  }
  return false
}

// 付完回到的页面：订单详情，带 from=pay 让详情页主动确认到账
export function payReturnPath(orderId: number) {
  return `/pages/orders/detail?id=${orderId}&from=pay`
}

// 每个端的拉起方式不同：
// App：微信、支付宝 App 支付（uni.requestPayment）
// 手机浏览器：微信 H5 支付、支付宝手机网站支付，跳到支付页，付完回到订单详情
// 电脑浏览器：微信弹二维码扫码，支付宝跳到电脑网站支付
// 微信里打开的网页：公众号网页支付（JSAPI），第一次先跳公众号授权拿 OpenID，授权完回到订单详情自动接着付；
// 没配公众号时提示用浏览器打开
export async function payOrder(no: string, amountCents: number, orderId: number): Promise<PayResult> {
  const { channels } = await api.channels()

  if (channels.includes('mock')) {
    const ok = await modal('模拟支付', `开发环境，不会真实扣款。确认支付 ¥${yuan(amountCents)}？`, '确认支付')
    if (!ok) return 'cancelled'
    await api.pay(no, 'mock')
    await api.mockConfirm(no)
    return 'paid'
  }
  const real = channels.filter((c) => c === 'wechat' || c === 'alipay')
  if (!real.length) throw new ApiError(0, '暂时无法付款，请稍后再试')

  // #ifdef APP-PLUS
  const ch = await pickChannel(real)
  if (!ch) return 'cancelled'
  const { prepay } = await api.pay(no, ch, 'app')
  const ok = await new Promise<boolean>((resolve) => {
    uni.requestPayment({
      provider: ch === 'wechat' ? 'wxpay' : 'alipay',
      orderInfo: prepay.params.order_info,
      success: () => resolve(true),
      fail: () => resolve(false),
    } as any)
  })
  if (!ok) return 'cancelled'
  return (await waitPaid(no)) ? 'paid' : 'pending'
  // #endif

  // #ifdef H5
  return payInBrowser(no, amountCents, orderId, real)
  // #endif
}

// #ifdef H5
function inWechat() {
  return /MicroMessenger/i.test(navigator.userAgent)
}

function isDesktop() {
  return window.innerWidth >= 1024 && !/Mobi|Android|iPhone|iPad/i.test(navigator.userAgent)
}

// 微信授权完回到的页面：带 from=wxauth，详情页看到 wx_oauth=ok 就自动接着付款
export function wechatAuthReturnPath(orderId: number) {
  return `/pages/orders/detail?id=${orderId}&from=wxauth`
}

async function openInBrowserHint() {
  await modal('请在浏览器中付款', '微信里暂时不能付款。请点右上角的“...”，选择“在浏览器打开”后再付款。', '知道了', false)
  return 'cancelled' as PayResult
}

// payInWechat 微信内置浏览器里付款：只能用微信支付。
async function payInWechat(no: string, orderId: number, channels: string[]): Promise<PayResult> {
  if (!channels.includes('wechat')) return openInBrowserHint()
  let params: any
  try {
    params = (await api.pay(no, 'wechat', 'jsapi')).prepay.params
  } catch (e) {
    if (e instanceof ApiError && e.code === 'wechat_oauth_required') {
      const { url } = await api.wechatOAuthURL(wechatAuthReturnPath(orderId))
      window.location.href = url
      return 'redirect'
    }
    // 400：没配公众号或渠道不支持 JSAPI
    if (e instanceof ApiError && e.status === 400) return openInBrowserHint()
    throw e
  }
  const ok = await invokeWechatPay(params.order_info)
  if (!ok) return 'cancelled'
  return (await waitPaid(no)) ? 'paid' : 'pending'
}

// invokeWechatPay 调起微信支付。WeixinJSBridge 在页面刚打开时可能还没准备好，要等 WeixinJSBridgeReady。
function invokeWechatPay(orderInfo: Record<string, string>) {
  return new Promise<boolean>((resolve) => {
    const call = () => {
      const bridge = (window as any).WeixinJSBridge
      bridge.invoke('getBrandWCPayRequest', orderInfo, (res: { err_msg?: string }) => {
        resolve(res?.err_msg === 'get_brand_wcpay_request:ok')
      })
    }
    if ((window as any).WeixinJSBridge) call()
    else document.addEventListener('WeixinJSBridgeReady', call, { once: true } as any)
  })
}

async function payInBrowser(no: string, amountCents: number, orderId: number, channels: string[]): Promise<PayResult> {
  if (inWechat()) return payInWechat(no, orderId, channels)
  const desktop = isDesktop()
  const ch = await pickChannel(channels)
  if (!ch) return 'cancelled'
  const { prepay } = await api.pay(no, ch, desktop ? 'pc' : 'h5', payReturnPath(orderId))
  const p = prepay.params
  if (p.pay_url) {
    window.location.href = p.pay_url
    return 'redirect'
  }
  if (p.code_url) return scanToPay(no, amountCents, p.code_url)
  throw new ApiError(0, '支付参数异常，请换一种支付方式')
}

// scanToPay 电脑端微信支付：弹出二维码，每 2 秒确认一次是否到账。
async function scanToPay(no: string, amountCents: number, codeUrl: string): Promise<PayResult> {
  const img = await QRCode.toDataURL(codeUrl, { width: 400, margin: 1 })
  return new Promise<PayResult>((resolve) => {
    const mask = document.createElement('div')
    mask.setAttribute('style', 'position:fixed;inset:0;z-index:999;background:rgba(0,0,0,.45);display:flex;align-items:center;justify-content:center')
    mask.innerHTML = `
      <div style="width:360px;padding:28px 24px 20px;border-radius:16px;background:#fff;display:flex;flex-direction:column;align-items:center;gap:12px;color:#1C2024;font-family:-apple-system,BlinkMacSystemFont,'PingFang SC','Helvetica Neue','Microsoft YaHei',sans-serif">
        <div style="font-size:20px;font-weight:600">微信扫码支付</div>
        <div style="font-size:32px;font-weight:600;color:#CC4E00">¥${yuan(amountCents)}</div>
        <img src="${img}" alt="支付二维码" style="width:220px;height:220px" />
        <div data-tip style="font-size:14px;color:#60646C">请用微信扫一扫完成付款</div>
        <div style="display:flex;gap:8px;width:100%;margin-top:8px">
          <button data-cancel style="font-family:inherit;flex:1;height:44px;border-radius:10px;border:0;background:#F0F0F3;font-size:14px;cursor:pointer">取消</button>
          <button data-done style="font-family:inherit;flex:1;height:44px;border-radius:10px;border:0;background:#CC4E00;color:#fff;font-size:14px;font-weight:600;cursor:pointer">我已付款</button>
        </div>
      </div>`
    document.body.appendChild(mask)
    const tip = mask.querySelector('[data-tip]') as HTMLElement
    let closed = false
    const close = (r: PayResult) => {
      if (closed) return
      closed = true
      clearInterval(timer)
      mask.remove()
      resolve(r)
    }
    const check = async () => {
      try {
        const o = await api.payOrder(no, true)
        if (o.status === 'paid') close('paid')
        else if (o.status !== 'pending') close('cancelled')
        return o.status === 'paid'
      } catch {
        return false
      }
    }
    const timer = setInterval(check, 2000)
    ;(mask.querySelector('[data-cancel]') as HTMLElement).onclick = () => close('cancelled')
    ;(mask.querySelector('[data-done]') as HTMLElement).onclick = async () => {
      tip.textContent = '正在确认'
      if (!(await check())) tip.textContent = '还没有收到付款，付完稍等几秒'
    }
  })
}
// #endif
