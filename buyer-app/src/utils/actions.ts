import { api } from '@/api'
import { toastError } from './request'

function ask(title: string, content: string, confirmText: string) {
  return new Promise<boolean>((resolve) => {
    uni.showModal({ title, content, confirmText, confirmColor: '#CC4E00', success: (r) => resolve(!!r.confirm), fail: () => resolve(false) })
  })
}

export async function confirmOrder(id: number) {
  if (!(await ask('确认完成', '确认代练已经完成？确认后款项会结算给商家，不能再申诉。', '确认完成'))) return false
  try {
    await api.confirm(id)
    uni.showToast({ title: '订单已完成', icon: 'success' })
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

export async function cancelOrder(id: number) {
  if (!(await ask('取消订单', '还没有打手接单，取消后全额退款。', '取消订单'))) return false
  try {
    await api.cancel(id)
    uni.showToast({ title: '已取消，退款已原路退回', icon: 'none' })
    return true
  } catch (e) {
    toastError(e)
    return false
  }
}
