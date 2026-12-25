import type { BoostItem } from '@/api'

// 最近浏览：打开商品下单页时记下商品和店铺，存在本机，最多 30 条，同一个商品只留最新一次。
// 不登录也能用，换手机不同步。

const KEY = 'view.history'
const MAX = 30

export interface Viewed {
  item: BoostItem
  shop_slug: string
  shop_name: string
  at: number // 毫秒时间戳
}

export function viewHistory(): Viewed[] {
  try {
    const v = uni.getStorageSync(KEY)
    return Array.isArray(v) ? (v as Viewed[]).filter((x) => x && x.item && x.shop_slug) : []
  } catch {
    return []
  }
}

export function rememberItem(item: BoostItem, shop: { slug: string; name: string }) {
  const list = [{ item, shop_slug: shop.slug, shop_name: shop.name, at: Date.now() }, ...viewHistory().filter((v) => v.item.id !== item.id)].slice(0, MAX)
  try {
    uni.setStorageSync(KEY, list)
  } catch {
    // 存不下就算了
  }
}

export function clearHistory() {
  uni.removeStorageSync(KEY)
}
