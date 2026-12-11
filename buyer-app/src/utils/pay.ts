import { api } from '@/api'
import { ApiError } from './request'
import { yuan } from './format'

// 付款结果：paid 已付款；cancelled 用户放弃；pending 已拉起支付但还没确认到账
export type PayResult = 'paid' | 'cancelled' | 'pending'

function modal(title: string, content: string, confirmText = '确认') {
  return new Promise<boolean>((resolve) => {
    uni.showModal({ title, content, confirmText, confirmColor: '#CC4E00', success: (r) => resolve(!!r.confirm), fail: () => resolve(false) })
  })
}

function pickChannel(list: string[]) {
  const names: Record<string, string> = { wechat: '微信支付', alipay: '支付宝' }
  if (list.length <= 1) return Promise.resolve(list[0] || '')
  return new Promise<string>((resolve) => {
    uni.showActionSheet({
      itemList: list.map((c) => names[c] || c),
      success: (r) => resolve(list[r.tapIndex]),
      fail: () => resolve(''),
    })
  })
}

async function waitPaid(no: string) {
  for (let i = 0; i < 5; i++) {
    const o = await api.payOrder(no, true)
    if (o.status === 'paid') return true
    await new Promise((r) => setTimeout(r, 1500))
  }
  return false
}

// 每个端用的支付方式不同：App 用微信、支付宝的 App 支付；网页端以后接微信 JSAPI、H5 支付或扫码。
// 目前后端只有开发用的模拟渠道，真实渠道接入后在这里补拉起方式。
export async function payOrder(no: string, amountCents: number): Promise<PayResult> {
  const { channels } = await api.channels()

  if (channels.includes('mock')) {
    const ok = await modal('模拟支付', `开发环境，不会真实扣款。确认支付 ¥${yuan(amountCents)}？`, '确认支付')
    if (!ok) return 'cancelled'
    await api.pay(no, 'mock')
    await api.mockConfirm(no)
    return 'paid'
  }

  // #ifdef APP-PLUS
  const appChannels = channels.filter((c) => c === 'wechat' || c === 'alipay')
  const ch = await pickChannel(appChannels)
  if (!ch) return 'cancelled'
  const { prepay } = await api.pay(no, ch)
  const ok = await new Promise<boolean>((resolve) => {
    uni.requestPayment({
      provider: ch === 'wechat' ? 'wxpay' : 'alipay',
      orderInfo: prepay.params.order_info ?? prepay.params,
      success: () => resolve(true),
      fail: () => resolve(false),
    } as any)
  })
  if (!ok) return 'cancelled'
  return (await waitPaid(no)) ? 'paid' : 'pending'
  // #endif

  // #ifndef APP-PLUS
  throw new ApiError(0, '网页端付款即将开放，请先在 App 里付款')
  // #endif
}
