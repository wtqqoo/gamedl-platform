// visitorId 是本机随机生成、长期不变的访客 ID，只用于店铺访客统计（后端只存哈希）。
const KEY = 'visitor.id'

export function visitorId(): string {
  try {
    const v = uni.getStorageSync(KEY)
    if (typeof v === 'string' && v.length >= 16) return v
  } catch {
    /* 读不到就重新生成 */
  }
  let id = ''
  for (let i = 0; i < 4; i++) id += Math.floor(Math.random() * 0x100000000).toString(16).padStart(8, '0')
  try {
    uni.setStorageSync(KEY, id)
  } catch {
    /* 存不了也照样用这次的 */
  }
  return id
}
