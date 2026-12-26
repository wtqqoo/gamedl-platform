import { useCallback, useEffect, useRef, useState } from 'react'
import { App, Button, Flex, Image, Input, Typography } from 'antd'
import type { ItemKind, MessagePage, OrderMessage } from '../api'
import { CONTACT_HIDDEN, errMsg, time } from '../format'
import { ImagesUpload } from './ImageUpload'

// 订单消息。店铺后台传 send 以店铺身份回复（店铺成员发的都显示为“店铺”）；平台后台传 as="platform" 和 send，以“平台客服”身份发。
// 抽屉打开期间每 5 秒拉一次新消息。
export default function OrderChat({
  orderId,
  kind,
  status,
  load,
  send,
  as = 'shop',
}: {
  orderId: number
  kind: ItemKind
  status: string
  load: (id: number, after: number) => Promise<MessagePage>
  send?: (id: number, content: string, images: string[]) => Promise<OrderMessage>
  as?: 'shop' | 'platform'
}) {
  const { message } = App.useApp()
  const [items, setItems] = useState<OrderMessage[]>([])
  const [open, setOpen] = useState(false)
  const [text, setText] = useState('')
  const [images, setImages] = useState<string[]>([])
  const [busy, setBusy] = useState(false)
  const last = useRef(0)
  const booster = kind === 'companion' ? '陪玩师' : '打手'
  const who = (r: OrderMessage['sender_role']) => ({ shop: '店铺', buyer: '买家', platform: '平台客服', booster })[r]

  const refresh = useCallback(async () => {
    try {
      const pg = await load(orderId, last.current)
      setOpen(pg.open)
      const fresh = pg.items.filter((m) => m.id > last.current)
      if (fresh.length) {
        last.current = fresh[fresh.length - 1].id
        setItems((old) => [...old, ...fresh])
      }
    } catch {
      // 轮询失败不打扰，下次再试
    }
  }, [load, orderId])

  useEffect(() => {
    last.current = 0
    setItems([])
    refresh()
    const t = setInterval(() => document.visibilityState !== 'hidden' && refresh(), 5000)
    return () => clearInterval(t)
  }, [refresh])
  useEffect(() => {
    refresh()
  }, [status, refresh])

  const submit = async () => {
    if (!send || busy || (!text.trim() && !images.length)) return
    setBusy(true)
    try {
      const m = await send(orderId, text.trim(), images)
      if (m.content.includes(CONTACT_HIDDEN)) message.warning('消息里的联系方式已隐藏，请在平台内沟通')
      setText('')
      setImages([])
      await refresh()
    } catch (e) {
      message.error(errMsg(e))
    } finally {
      setBusy(false)
    }
  }

  return (
    <div>
      <Typography.Title level={5}>订单消息</Typography.Title>
      <Flex vertical gap={12}>
        {!items.length && <Typography.Text type="secondary">还没有消息</Typography.Text>}
        {items.map((m) => {
          const mine = !!send && m.sender_role === as
          return (
            <Flex key={m.id} vertical align={mine ? 'flex-end' : 'flex-start'} gap={4} className="order-msg">
              <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                {who(m.sender_role)} · {time(m.created_at)}
              </Typography.Text>
              <Flex
                vertical
                gap={8}
                style={{ maxWidth: '80%', padding: '8px 12px', borderRadius: 10, background: mine ? '#e6f4ff' : m.sender_role === 'buyer' ? '#fff7e6' : m.sender_role === 'platform' ? '#f6ffed' : '#f5f5f5' }}
              >
                {m.content && <span style={{ whiteSpace: 'pre-wrap', wordBreak: 'break-all' }}>{m.content}</span>}
                {m.images.length > 0 && (
                  <Image.PreviewGroup>
                    <Flex gap={6} wrap>
                      {m.images.map((src) => (
                        <Image key={src} src={src} width={64} height={64} style={{ objectFit: 'cover', borderRadius: 6 }} />
                      ))}
                    </Flex>
                  </Image.PreviewGroup>
                )}
              </Flex>
            </Flex>
          )
        })}
        {send && open && (
          <Flex vertical gap={8}>
            <Input.TextArea
              value={text}
              onChange={(e) => setText(e.target.value)}
              maxLength={500}
              autoSize={{ minRows: 2, maxRows: 5 }}
              placeholder={`${as === 'platform' ? '以“平台客服”身份发给买家、打手和店铺' : '以店铺身份回复买家和打手'}，Ctrl+Enter 发送。手机号、微信号、QQ 号会自动隐藏`}
              onKeyDown={(e) => e.key === 'Enter' && (e.ctrlKey || e.metaKey) && submit()}
            />
            <Flex justify="space-between" align="flex-start" gap={8}>
              <ImagesUpload value={images} onChange={setImages} max={3} />
              <Button type="primary" loading={busy} onClick={submit}>
                发送
              </Button>
            </Flex>
          </Flex>
        )}
        {send && !open && items.length > 0 && <Typography.Text type="secondary">订单已结束超过 7 天，不能再发消息</Typography.Text>}
      </Flex>
    </div>
  )
}
