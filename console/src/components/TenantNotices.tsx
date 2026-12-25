import { useEffect, useState } from 'react'
import { Alert, Flex } from 'antd'
import { tenantApi, type Announcement } from '../api'

// 商家后台顶部的平台公告。关掉的记在本机，不再显示同一条。
const KEY = 'console.dismissedNotices'

function dismissed(): number[] {
  try {
    return JSON.parse(localStorage.getItem(KEY) || '[]')
  } catch {
    return []
  }
}

export default function TenantNotices({ tid }: { tid: number }) {
  const [list, setList] = useState<Announcement[]>([])
  useEffect(() => {
    tenantApi(tid)
      .announcements()
      .then((items) => {
        const hide = dismissed()
        setList(items.filter((a) => !hide.includes(a.id)))
      })
      .catch(() => setList([]))
  }, [tid])

  if (!list.length) return null
  const close = (id: number) => {
    localStorage.setItem(KEY, JSON.stringify([...dismissed(), id].slice(-100)))
    setList((l) => l.filter((a) => a.id !== id))
  }
  return (
    <Flex vertical gap={8} style={{ marginBottom: 16 }}>
      {list.map((a) => (
        <Alert
          key={a.id}
          type="info"
          showIcon
          title={`平台公告：${a.title}`}
          description={
            a.body || a.link ? (
              <>
                {a.body}
                {a.link.startsWith('https://') && (
                  <>
                    {' '}
                    <a href={a.link} target="_blank" rel="noreferrer">
                      查看详情
                    </a>
                  </>
                )}
              </>
            ) : undefined
          }
          closable={{ onClose: () => close(a.id) }}
        />
      ))}
    </Flex>
  )
}
