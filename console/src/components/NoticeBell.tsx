import { useCallback, useEffect, useRef, useState } from 'react'
import { useNavigate } from 'react-router'
import { App, Badge, Button, Empty, Flex, Popover, Spin, Typography } from 'antd'
import { BellOutlined } from '@ant-design/icons'
import { api, type Notice } from '../api'
import { time } from '../format'

// 后台开着时的新消息提醒：顶栏铃铛显示未读数，来了新消息弹出提示、响一声、标签页标题前面加未读数。
// 声音开关存在浏览器里，在“消息提醒”页设置。

const SOUND_KEY = 'console.sound'
const POLL_MS = 20_000

export function soundEnabled() {
  try {
    return localStorage.getItem(SOUND_KEY) !== 'off'
  } catch {
    return true
  }
}

export function setSoundEnabled(on: boolean) {
  try {
    localStorage.setItem(SOUND_KEY, on ? 'on' : 'off')
  } catch {
    // 浏览器不让存就算了，本次有效
  }
}

// 浏览器要求用户在页面上点过一次才能出声，所以第一次点击时创建 AudioContext
let audio: AudioContext | null = null
if (typeof window !== 'undefined') {
  const unlock = () => {
    try {
      audio ??= new AudioContext()
      audio.resume()
    } catch {
      // 不支持就不响
    }
  }
  window.addEventListener('pointerdown', unlock, { once: true })
  window.addEventListener('keydown', unlock, { once: true })
}

// playChime 响两声短促的提示音，不用音频文件
export function playChime() {
  if (!audio) return
  const now = audio.currentTime
  ;[880, 1320].forEach((freq, i) => {
    const osc = audio!.createOscillator()
    const gain = audio!.createGain()
    osc.type = 'sine'
    osc.frequency.value = freq
    const t = now + i * 0.18
    gain.gain.setValueAtTime(0.0001, t)
    gain.gain.exponentialRampToValueAtTime(0.25, t + 0.02)
    gain.gain.exponentialRampToValueAtTime(0.0001, t + 0.16)
    osc.connect(gain).connect(audio!.destination)
    osc.start(t)
    osc.stop(t + 0.17)
  })
}

// 通知点进去的地址：订单打开订单详情，提现打开钱包，咨询打开那段对话
function target(tid: number, n: Notice) {
  if (n.ref_type === 'boost_order') return `/t/${tid}/orders?order=${n.ref_id}`
  if (n.ref_type === 'withdrawal') return `/t/${tid}/wallet`
  if (n.ref_type === 'shop_consult') return `/t/${tid}/consults?c=${n.ref_id}`
  return null
}

export default function NoticeBell({ tid }: { tid: number }) {
  const nav = useNavigate()
  const { notification } = App.useApp()
  const [count, setCount] = useState(0)
  const [open, setOpen] = useState(false)
  const [items, setItems] = useState<Notice[]>([])
  const [loading, setLoading] = useState(false)
  const last = useRef<number | null>(null)

  const go = useCallback(
    async (n: Notice) => {
      setOpen(false)
      if (!n.read_at) {
        api.markRead([n.id]).catch(() => {})
        setCount((c) => Math.max(0, c - 1))
        last.current = Math.max(0, (last.current ?? 1) - 1)
      }
      const to = target(tid, n)
      if (to) nav(to)
    },
    [nav, tid],
  )

  const poll = useCallback(async () => {
    let n: number
    try {
      n = await api.unreadCount()
    } catch {
      return
    }
    setCount(n)
    const before = last.current
    last.current = n
    if (before === null || n <= before) return
    // 有新消息：弹出最新一条
    try {
      const [latest] = await api.notifications(true, 1)
      if (!latest) return
      const key = `notice-${latest.id}`
      notification.info({
        key,
        title: latest.title,
        description: latest.body,
        placement: 'bottomRight',
        duration: 8,
        icon: <BellOutlined style={{ color: '#1677ff' }} />,
        onClick: () => {
          notification.destroy(key)
          go(latest)
        },
        style: { cursor: target(tid, latest) ? 'pointer' : undefined },
      })
      if (soundEnabled()) playChime()
    } catch {
      // 拉不到详情就只更新数字
    }
  }, [notification, go, tid])

  useEffect(() => {
    poll()
    const timer = setInterval(poll, POLL_MS)
    const onVisible = () => document.visibilityState === 'visible' && poll()
    document.addEventListener('visibilitychange', onVisible)
    return () => {
      clearInterval(timer)
      document.removeEventListener('visibilitychange', onVisible)
    }
  }, [poll])

  // 标签页标题前面加未读数，切到别的标签页也能看到
  useEffect(() => {
    const base = document.title.replace(/^\(\d+\+?\) /, '')
    document.title = count > 0 ? `(${count > 99 ? '99+' : count}) ${base}` : base
    return () => {
      document.title = document.title.replace(/^\(\d+\+?\) /, '')
    }
  }, [count])

  const loadList = async () => {
    setLoading(true)
    try {
      setItems(await api.notifications(false, 10))
    } catch {
      setItems([])
    } finally {
      setLoading(false)
    }
  }

  const readAll = async () => {
    try {
      await api.markRead()
      setCount(0)
      last.current = 0
      setItems((xs) => xs.map((x) => ({ ...x, read_at: x.read_at || new Date().toISOString() })))
    } catch {
      // 下次轮询会恢复正确的数字
    }
  }

  return (
    <Popover
      trigger="click"
      placement="bottomRight"
      open={open}
      onOpenChange={(v) => {
        setOpen(v)
        if (v) loadList()
      }}
      title={
        <Flex justify="space-between" align="center">
          <span>消息</span>
          {count > 0 && (
            <Button type="link" size="small" onClick={readAll} style={{ padding: 0 }}>
              全部标为已读
            </Button>
          )}
        </Flex>
      }
      content={
        <div style={{ width: 320, maxHeight: 400, overflowY: 'auto' }}>
          {loading && !items.length ? (
            <Flex justify="center" style={{ padding: 24 }}>
              <Spin />
            </Flex>
          ) : !items.length ? (
            <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="还没有消息" />
          ) : (
            items.map((n, i) => (
              <Flex
                key={n.id}
                vertical
                gap={2}
                className="notice-item"
                onClick={() => go(n)}
                style={{ padding: '8px 4px', cursor: 'pointer', borderTop: i ? '1px solid #f0f0f0' : undefined }}
              >
                <Flex justify="space-between" gap={8}>
                  <Typography.Text strong={!n.read_at}>
                    {!n.read_at && <Badge status="processing" style={{ marginRight: 6 }} />}
                    {n.title}
                  </Typography.Text>
                  <Typography.Text type="secondary" style={{ fontSize: 12, whiteSpace: 'nowrap' }}>
                    {time(n.created_at)}
                  </Typography.Text>
                </Flex>
                <Typography.Text type="secondary" style={{ fontSize: 13 }} ellipsis={{ tooltip: n.body }}>
                  {n.body}
                </Typography.Text>
              </Flex>
            ))
          )}
        </div>
      }
    >
      <Badge count={count} size="small" overflowCount={99}>
        <Button type="text" shape="circle" icon={<BellOutlined style={{ fontSize: 18 }} />} aria-label="消息" />
      </Badge>
    </Popover>
  )
}
