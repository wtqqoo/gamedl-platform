import { useCallback, useEffect, useRef, useState } from 'react'
import { useSearchParams } from 'react-router'
import { App, Badge, Button, Card, Col, Empty, Flex, Input, List, Row, Typography } from 'antd'
import { useTenant } from '../../layouts/TenantLayout'
import type { Consult, OrderMessage } from '../../api'
import { CONTACT_HIDDEN, errMsg, time } from '../../format'

// 售前咨询：买家下单前在店铺页点“咨询商家”问的问题。左边是对话列表（有未读的标红），右边回复。
// 列表每 15 秒刷新，打开的对话每 5 秒拉新消息。
export default function Consults() {
  const { api } = useTenant()
  const { message } = App.useApp()
  const [params, setParams] = useSearchParams()
  const [list, setList] = useState<Consult[]>([])
  const [loading, setLoading] = useState(true)
  const current = Number(params.get('c')) || 0

  const loadList = useCallback(async () => {
    try {
      setList(await api.consults())
    } catch (e) {
      message.error(errMsg(e))
    } finally {
      setLoading(false)
    }
  }, [api, message])

  useEffect(() => {
    loadList()
    const t = setInterval(() => document.visibilityState !== 'hidden' && loadList(), 15000)
    return () => clearInterval(t)
  }, [loadList])

  const pick = (id: number) => setParams({ c: String(id) }, { replace: true })
  const selected = list.find((c) => c.id === current)

  return (
    <Card title="售前咨询">
      <Typography.Paragraph type="secondary">
        买家下单前在店铺页点“咨询商家”问的问题。买家发来新消息时，店里的人会收到通知，设置了群机器人的也会推到群里。手机号、微信号、QQ 号会自动隐藏。
      </Typography.Paragraph>
      <Row gutter={[16, 16]}>
        <Col xs={24} md={9}>
          <List
            bordered
            loading={loading}
            dataSource={list}
            locale={{ emptyText: <Empty description="还没有买家咨询" image={Empty.PRESENTED_IMAGE_SIMPLE} /> }}
            renderItem={(c) => (
              <List.Item
                onClick={() => pick(c.id)}
                style={{ cursor: 'pointer', background: c.id === current ? '#e6f4ff' : undefined, padding: '10px 12px' }}
                className="consult-item"
              >
                <Flex vertical gap={2} style={{ minWidth: 0, width: '100%' }}>
                  <Flex justify="space-between" gap={8}>
                    <Typography.Text strong={c.unread > 0} ellipsis>
                      {c.buyer_name}
                      <Typography.Text type="secondary" style={{ fontSize: 12, marginLeft: 6 }}>
                        {c.shop_name}
                      </Typography.Text>
                    </Typography.Text>
                    <Typography.Text type="secondary" style={{ fontSize: 12, flex: 'none' }}>
                      {time(c.last_message_at)}
                    </Typography.Text>
                  </Flex>
                  <Flex justify="space-between" gap={8}>
                    <Typography.Text type="secondary" ellipsis style={{ fontSize: 12 }}>
                      {c.last_preview}
                    </Typography.Text>
                    {c.unread > 0 && <Badge count={c.unread} size="small" />}
                  </Flex>
                </Flex>
              </List.Item>
            )}
          />
        </Col>
        <Col xs={24} md={15}>
          {current ? (
            <ConsultChat key={current} id={current} title={selected ? `${selected.buyer_name} · ${selected.shop_name}` : ''} onChange={loadList} />
          ) : (
            <Empty description="选择左边的一段对话" />
          )}
        </Col>
      </Row>
    </Card>
  )
}

function ConsultChat({ id, title, onChange }: { id: number; title: string; onChange: () => void }) {
  const { api } = useTenant()
  const { message } = App.useApp()
  const [items, setItems] = useState<OrderMessage[]>([])
  const [text, setText] = useState('')
  const [busy, setBusy] = useState(false)
  const last = useRef(0)
  const first = useRef(true)

  const refresh = useCallback(async () => {
    try {
      const pg = await api.consult(id, last.current)
      const fresh = pg.items.filter((m) => m.id > last.current)
      if (fresh.length) {
        last.current = fresh[fresh.length - 1].id
        setItems((old) => [...old, ...fresh])
      }
      // 打开对话会把未读清零，刷新一下左边的列表
      if (first.current || fresh.some((m) => m.sender_role === 'buyer')) onChange()
      first.current = false
    } catch (e) {
      if (first.current) message.error(errMsg(e))
    }
  }, [api, id, message, onChange])

  useEffect(() => {
    refresh()
    const t = setInterval(() => document.visibilityState !== 'hidden' && refresh(), 5000)
    return () => clearInterval(t)
  }, [refresh])

  const submit = async () => {
    if (busy || !text.trim()) return
    setBusy(true)
    try {
      const m = await api.replyConsult(id, text.trim())
      if (m.content.includes(CONTACT_HIDDEN)) message.warning('消息里的联系方式已隐藏，请在平台内沟通')
      setText('')
      await refresh()
      onChange()
    } catch (e) {
      message.error(errMsg(e))
    } finally {
      setBusy(false)
    }
  }

  return (
    <Flex vertical gap={12}>
      <Typography.Title level={5} style={{ margin: 0 }}>
        {title}
      </Typography.Title>
      <Flex vertical gap={12} style={{ maxHeight: 480, overflowY: 'auto' }}>
        {items.map((m) => {
          const mine = m.sender_role === 'shop'
          return (
            <Flex key={m.id} vertical align={mine ? 'flex-end' : 'flex-start'} gap={4}>
              <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                {mine ? '店铺' : '买家'} · {time(m.created_at)}
              </Typography.Text>
              <span
                style={{ maxWidth: '80%', padding: '8px 12px', borderRadius: 10, background: mine ? '#e6f4ff' : '#fff7e6', whiteSpace: 'pre-wrap', wordBreak: 'break-all' }}
              >
                {m.content}
              </span>
            </Flex>
          )
        })}
      </Flex>
      <Input.TextArea
        aria-label="回复内容"
        value={text}
        onChange={(e) => setText(e.target.value)}
        maxLength={500}
        autoSize={{ minRows: 2, maxRows: 5 }}
        placeholder="以店铺身份回复，Ctrl+Enter 发送。可以引导买家直接在店里下单"
        onKeyDown={(e) => e.key === 'Enter' && (e.ctrlKey || e.metaKey) && submit()}
      />
      <Flex justify="flex-end">
        <Button type="primary" loading={busy} onClick={submit}>
          发送
        </Button>
      </Flex>
    </Flex>
  )
}
