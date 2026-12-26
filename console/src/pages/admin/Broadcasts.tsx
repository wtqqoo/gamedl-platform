import { useCallback, useEffect, useState } from 'react'
import { App, Button, Card, Flex, Form, Input, Radio, Table, Tag, Typography } from 'antd'
import { adminApi, type Broadcast, type BroadcastAudience } from '../../api'
import { errMsg, time } from '../../format'

const AUDIENCE: Record<BroadcastAudience, string> = { merchants: '全部商家成员', boosters: '全部打手' }

// 平台群发通知：给全部商家成员（店主、管理员、客服）或全部接单中的打手发站内通知。只发站内通知，发出后不能撤回。
export default function Broadcasts() {
  const { message, modal } = App.useApp()
  const [form] = Form.useForm<{ audience: BroadcastAudience; title: string; body: string }>()
  const [items, setItems] = useState<Broadcast[]>([])
  const [counts, setCounts] = useState<Record<BroadcastAudience, number>>({ merchants: 0, boosters: 0 })
  const [loading, setLoading] = useState(true)
  const [busy, setBusy] = useState(false)
  const audience = Form.useWatch('audience', form) || 'merchants'

  const load = useCallback(async () => {
    setLoading(true)
    try {
      const r = await adminApi.broadcasts()
      setItems(r.items)
      setCounts(r.audience_counts)
    } catch (e) {
      message.error(errMsg(e))
    } finally {
      setLoading(false)
    }
  }, [message])
  useEffect(() => {
    load()
  }, [load])

  const send = async () => {
    const v = await form.validateFields()
    modal.confirm({
      title: `发给${AUDIENCE[v.audience]}（${counts[v.audience]} 人）？`,
      content: '发出后不能撤回，每个人都会在消息里收到这条通知。',
      okText: '确认发送',
      onOk: async () => {
        setBusy(true)
        try {
          const b = await adminApi.sendBroadcast(v)
          message.success(`已发给 ${b.recipients} 人`)
          form.resetFields(['title', 'body'])
          load()
        } catch (e) {
          message.error(errMsg(e))
        } finally {
          setBusy(false)
        }
      },
    })
  }

  return (
    <Flex vertical gap={16}>
      <Card title="群发通知">
        <Typography.Paragraph type="secondary">
          用于规则变更、维护公告、节假日安排等。只发站内通知（商家在后台右上角的铃铛里、打手在 App 消息里看到），不发短信。被暂停的商家和暂停接单的打手收不到。
        </Typography.Paragraph>
        <Form form={form} layout="vertical" initialValues={{ audience: 'merchants' }} style={{ maxWidth: 640 }}>
          <Form.Item name="audience" label="发给">
            <Radio.Group
              optionType="button"
              options={(Object.keys(AUDIENCE) as BroadcastAudience[]).map((a) => ({ value: a, label: `${AUDIENCE[a]}（${counts[a]} 人）` }))}
            />
          </Form.Item>
          <Form.Item name="title" label="标题" rules={[{ required: true, whitespace: true, message: '请填写标题' }]}>
            <Input maxLength={30} showCount placeholder={audience === 'merchants' ? '例如：春节期间提现安排' : '例如：新版接单规则'} />
          </Form.Item>
          <Form.Item name="body" label="内容" rules={[{ required: true, whitespace: true, message: '请填写内容' }]}>
            <Input.TextArea maxLength={500} showCount autoSize={{ minRows: 3 }} placeholder="写清楚什么时候、有什么变化、需要对方做什么" />
          </Form.Item>
          <Button type="primary" loading={busy} disabled={!counts[audience]} onClick={send}>
            发送
          </Button>
        </Form>
      </Card>
      <Card title="发送记录" styles={{ body: { padding: 0 } }}>
        <Table<Broadcast>
          rowKey="id"
          loading={loading}
          dataSource={items}
          pagination={false}
          locale={{ emptyText: '还没有发过' }}
          columns={[
            { title: '时间', width: 120, render: (_, b) => time(b.created_at) },
            { title: '发给', width: 140, render: (_, b) => <Tag>{AUDIENCE[b.audience]}</Tag> },
            {
              title: '内容',
              render: (_, b) => (
                <Flex vertical>
                  <span>{b.title}</span>
                  <Typography.Text type="secondary" style={{ fontSize: 12, whiteSpace: 'pre-wrap' }}>
                    {b.body}
                  </Typography.Text>
                </Flex>
              ),
            },
            { title: '人数', width: 80, render: (_, b) => <span className="num">{b.recipients}</span> },
          ]}
        />
      </Card>
    </Flex>
  )
}
