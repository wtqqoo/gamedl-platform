import { useCallback, useEffect, useRef, useState } from 'react'
import { App, Button, Flex } from 'antd'
import { errMsg } from './format'

// 倒序翻页的列表：第一页随 fetchPage 变化（筛选条件变了）重新加载，“加载更多”带上最后一条的 id 取下一页。

export interface Page<T> {
  items: T[]
  hasMore: boolean
  counts?: Record<string, number>
}

export function usePaged<T extends { id: number }>(fetchPage: (beforeId?: number) => Promise<Page<T>>) {
  const { message } = App.useApp()
  const [items, setItems] = useState<T[]>([])
  const [hasMore, setHasMore] = useState(false)
  const [counts, setCounts] = useState<Record<string, number>>({})
  const [loading, setLoading] = useState(true)
  const [loadingMore, setLoadingMore] = useState(false)
  // 筛选条件连着变时，只认最后一次请求的结果
  const seq = useRef(0)

  const reload = useCallback(async () => {
    const n = ++seq.current
    setLoading(true)
    try {
      const p = await fetchPage()
      if (n !== seq.current) return
      setItems(p.items)
      setHasMore(p.hasMore)
      setCounts(p.counts || {})
    } catch (e) {
      if (n === seq.current) message.error(errMsg(e))
    } finally {
      if (n === seq.current) setLoading(false)
    }
  }, [fetchPage, message])

  useEffect(() => {
    reload()
  }, [reload])

  const more = async () => {
    const last = items[items.length - 1]
    if (!last) return
    const n = seq.current
    setLoadingMore(true)
    try {
      const p = await fetchPage(last.id)
      if (n !== seq.current) return
      setItems((cur) => [...cur, ...p.items.filter((x) => !cur.some((c) => c.id === x.id))])
      setHasMore(p.hasMore)
    } catch (e) {
      message.error(errMsg(e))
    } finally {
      setLoadingMore(false)
    }
  }

  return { items, hasMore, counts, loading, loadingMore, reload, more }
}

// LoadMore 放在表格下面，还有更多时显示
export function LoadMore({ list }: { list: { hasMore: boolean; loadingMore: boolean; more: () => void; items: unknown[] } }) {
  if (!list.hasMore) {
    return null
  }
  return (
    <Flex justify="center" style={{ marginTop: 16 }}>
      <Button onClick={list.more} loading={list.loadingMore}>
        加载更多
      </Button>
    </Flex>
  )
}
