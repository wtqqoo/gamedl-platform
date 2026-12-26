import { api, type BoostItem, type ItemKind } from '@/api'
import { go } from './nav'
import { kindName } from './format'
import { toastError } from './request'

function ask(title: string, content: string, confirmText: string) {
  return new Promise<boolean>((resolve) => {
    uni.showModal({ title, content, confirmText, confirmColor: '#CC4E00', success: (r) => resolve(!!r.confirm), fail: () => resolve(false) })
  })
}

export async function confirmOrder(id: number, kind: ItemKind = 'boost') {
  const ok =
    kind === 'sale'
      ? await ask('确认收货', '确认已经改好密码、换绑了手机和实名？确认后货款会打给卖家，不能再申诉。', '确认收货')
      : await ask('确认完成', `确认${kindName(kind)}已经完成？确认后款项会结算给商家，不能再申诉。`, '确认完成')
  if (!ok) return false
  try {
    await api.confirm(id)
    uni.showToast({ title: kind === 'sale' ? '交易完成' : '订单已完成', icon: 'success' })
    return true
  } catch (e) {
    toastError(e)
    return false
  }
}

export async function returnRental(id: number) {
  if (!(await ask('提前归还', '归还后就看不到账号了，没用完的时间不退租金。商家验号后退还押金。', '归还'))) return false
  try {
    await api.returnRental(id)
    uni.showToast({ title: '已归还，等商家验号', icon: 'none' })
    return true
  } catch (e) {
    toastError(e)
    return false
  }
}

// 取消原因写进订单记录，商家能看到，用来改进
const CANCEL_REASONS = ['等太久没人接', '信息填错了，要重新下', '不想要了', '找到别家了']

function pickReason() {
  return new Promise<string | null>((resolve) => {
    uni.showActionSheet({
      title: '为什么取消？',
      itemList: [...CANCEL_REASONS, '其他原因'],
      success: (r) => resolve(CANCEL_REASONS[r.tapIndex] ?? ''),
      fail: () => resolve(null), // 点了取消：不取消订单
    })
  })
}

export async function cancelOrder(id: number) {
  const reason = await pickReason()
  if (reason === null) return false
  if (!(await ask('取消订单', '还没有打手接单，取消后全额退款。', '取消订单'))) return false
  try {
    await api.cancel(id, reason)
    uni.showToast({ title: '已取消，退款已原路退回', icon: 'none' })
    return true
  } catch (e) {
    toastError(e)
    return false
  }
}

// openItem 打开商品的下单页；租号出租中、卖号交易中只提示。
export function openItem(it: BoostItem, shopSlug: string) {
  if (it.kind === 'rental' && it.rented) return uni.showToast({ title: '这个号正在出租中，晚点再来', icon: 'none' })
  if (it.kind === 'sale' && it.sold) return uni.showToast({ title: '这个号有人在买了', icon: 'none' })
  const page = { boost: 'create', companion: 'companion', rental: 'rental', sale: 'sale' }[it.kind]
  go(`/pages/order/${page}?slug=${encodeURIComponent(shopSlug)}&item=${it.id}`)
}
