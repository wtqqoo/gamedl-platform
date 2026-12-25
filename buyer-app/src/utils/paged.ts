import { ref, type Ref } from 'vue'
import { toastError } from './request'

// 倒序翻页的列表：reload 取第一页，more 带上最后一条的 id 取下一页（页面滑到底时调用）。

export interface Page<T> {
  items: T[] | null
  has_more: boolean
  counts?: Record<string, number> | null
}

export function usePaged<T extends { id: number }>(fetchPage: (beforeId?: number) => Promise<Page<T>>) {
  const items = ref([]) as Ref<T[]>
  const hasMore = ref(false)
  const counts = ref<Record<string, number>>({})
  const loading = ref(true)
  const loadingMore = ref(false)
  // 切换筛选时只认最后一次请求的结果
  let seq = 0

  async function reload() {
    const n = ++seq
    try {
      const p = await fetchPage()
      if (n !== seq) return
      items.value = p.items || []
      hasMore.value = p.has_more
      counts.value = p.counts || {}
    } catch (e) {
      if (n === seq) toastError(e)
    } finally {
      if (n === seq) loading.value = false
    }
  }

  async function more() {
    const last = items.value[items.value.length - 1]
    if (!hasMore.value || loadingMore.value || !last) return
    const n = seq
    loadingMore.value = true
    try {
      const p = await fetchPage(last.id)
      if (n !== seq) return
      const seen = new Set(items.value.map((x) => x.id))
      items.value = [...items.value, ...(p.items || []).filter((x) => !seen.has(x.id))]
      hasMore.value = p.has_more
    } catch (e) {
      toastError(e)
    } finally {
      loadingMore.value = false
    }
  }

  return { items, hasMore, counts, loading, loadingMore, reload, more }
}

// 订单列表的查询参数
export function orderQuery(status?: readonly string[], beforeId?: number, keyword?: string) {
  const q: string[] = []
  if (status?.length) q.push('status=' + status.join(','))
  if (keyword?.trim()) q.push('keyword=' + encodeURIComponent(keyword.trim()))
  if (beforeId) q.push('before_id=' + beforeId)
  return q.length ? '?' + q.join('&') : ''
}
