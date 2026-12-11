import { useCallback, useEffect, useMemo, useState } from 'react'
import { App, Button, Card, Descriptions, Drawer, Flex, Form, Input, InputNumber, Modal, Radio, Select, Space, Table, Tabs, Tag, Typography } from 'antd'
import type { ColumnsType } from 'antd/es/table'
import { useTenant } from '../../layouts/TenantLayout'
import type { BoostOrder, BoostOrderDetail, BoostStatus, Booster } from '../../api'
import { STATUS, errMsg, fullTime, time, yuan } from '../../format'
import OrderTimeline from '../../components/OrderTimeline'

const TABS: { key: string; label: string; status?: BoostStatus[] }[] = [
  { key: 'all', label: '全部' },
  { key: 'waiting', label: '待接单', status: ['waiting'] },
  { key: 'in_progress', label: '代练中', status: ['in_progress'] },
  { key: 'delivered', label: '待验收', status: ['delivered'] },
  { key: 'disputed', label: '申诉中', status: ['disputed'] },
  { key: 'done', label: '已完成', status: ['completed'] },
  { key: 'refund', label: '退款', status: ['refunding', 'refunded'] },
]

const REFUNDABLE: BoostStatus[] = ['waiting', 'in_progress', 'delivered', 'disputed']

export default function Orders() {
  const { api, can } = useTenant()
  const { message } = App.useApp()
  const [orders, setOrders] = useState<BoostOrder[]>([])
  const [boosters, setBoosters] = useState<Booster[]>([])
  const [loading, setLoading] = useState(true)
  const [tab, setTab] = useState('all')
  const [keyword, setKeyword] = useState('')
  const [detail, setDetail] = useState<BoostOrderDetail | null>(null)
  const [assigning, setAssigning] = useState<BoostOrder | null>(null)
  const [refunding, setRefunding] = useState<BoostOrder | null>(null)

  const load = useCallback(async () => {
    setLoading(true)
    try {
      const [o, b] = await Promise.all([api.orders(), api.boosters()])
      setOrders(o)
      setBoosters(b)
    } catch (e) {
      message.error(errMsg(e))
    } finally {
      setLoading(false)
    }
  }, [api, message])

  useEffect(() => {
    load()
  }, [load])

  const boosterName = useMemo(() => Object.fromEntries(boosters.map((b) => [b.id, b.nickname])), [boosters])
  const pick = (key: string) => {
    const t = TABS.find((x) => x.key === key)
    return t?.status ? orders.filter((o) => t.status!.includes(o.status)) : orders
  }
  const shown = pick(tab).filter((o) => !keyword || o.order_no.includes(keyword.trim()))

  const openDetail = async (id: number) => {
    try {
      setDetail(await api.order(id))
    } catch (e) {
      message.error(errMsg(e))
    }
  }

  const after = async (id: number) => {
    await load()
    if (detail?.id === id) openDetail(id)
  }

  const columns: ColumnsType<BoostOrder> = [
    {
      title: '订单',
      dataIndex: 'order_no',
      render: (_, o) => (
        <Flex vertical>
          <Typography.Link onClick={() => openDetail(o.id)} className="num">
            {o.order_no}
          </Typography.Link>
          <Typography.Text type="secondary" style={{ fontSize: 12 }}>
            {time(o.created_at)}
          </Typography.Text>
        </Flex>
      ),
    },
    {
      title: '游戏',
      render: (_, o) => (
        <Flex vertical>
          <span>{o.game_name}</span>
          <Typography.Text type="secondary" style={{ fontSize: 12 }}>
            {o.server || o.shop_name}
          </Typography.Text>
        </Flex>
      ),
    },
    {
      title: '段位',
      render: (_, o) => (
        <span>
          {o.from_rank} 到 {o.to_rank}
          <Typography.Text type="secondary"> {o.steps} 段</Typography.Text>
        </span>
      ),
    },
    {
      title: '金额',
      align: 'right',
      sorter: (a, b) => a.amount_cents - b.amount_cents,
      render: (_, o) => (
        <Flex vertical align="flex-end" className="num">
          <span>{yuan(o.amount_cents)}</span>
          {o.refunded_cents > 0 && (
            <Typography.Text type="secondary" style={{ fontSize: 12 }}>
              已退 {yuan(o.refunded_cents)}
            </Typography.Text>
          )}
        </Flex>
      ),
    },
    { title: '打手', render: (_, o) => (o.booster_id ? boosterName[o.booster_id] || `#${o.booster_id}` : <Typography.Text type="secondary">未分配</Typography.Text>) },
    {
      title: '状态',
      render: (_, o) => (
        <Space size={4}>
          <Tag color={STATUS[o.status].color}>{STATUS[o.status].text}</Tag>
          {o.overdue && <Tag color="red">超时</Tag>}
        </Space>
      ),
    },
    { title: '截止', render: (_, o) => <span className="num">{o.status === 'in_progress' ? time(o.deadline_at) : ''}</span> },
    {
      title: '操作',
      render: (_, o) => (
        <Space size={4}>
          <Button type="link" size="small" onClick={() => openDetail(o.id)}>
            详情
          </Button>
          {can('admin') && o.status === 'waiting' && (
            <Button type="link" size="small" onClick={() => setAssigning(o)}>
              派单
            </Button>
          )}
          {can('admin') && REFUNDABLE.includes(o.status) && (
            <Button type="link" size="small" danger onClick={() => setRefunding(o)}>
              退款
            </Button>
          )}
        </Space>
      ),
    },
  ]

  return (
    <Card
      title="代练订单"
      extra={
        <Space>
          <Input.Search placeholder="搜订单号" allowClear onSearch={setKeyword} onChange={(e) => !e.target.value && setKeyword('')} style={{ width: 240 }} />
          <Button onClick={load}>刷新</Button>
        </Space>
      }
    >
      <Tabs
        activeKey={tab}
        onChange={setTab}
        items={TABS.map((t) => {
          const n = pick(t.key).length
          return { key: t.key, label: t.key === 'all' || !n ? t.label : `${t.label} ${n}` }
        })}
      />
      <Table rowKey="id" columns={columns} dataSource={shown} loading={loading} pagination={{ pageSize: 20, hideOnSinglePage: true }} />

      <Drawer
        title={detail ? `订单 ${detail.order_no}` : ''}
        open={!!detail}
        onClose={() => setDetail(null)}
        size={560}
        extra={
          detail && (
            <Space>
              {can('admin') && detail.status === 'waiting' && <Button onClick={() => setAssigning(detail)}>派单</Button>}
              {can('admin') && REFUNDABLE.includes(detail.status) && (
                <Button danger onClick={() => setRefunding(detail)}>
                  退款
                </Button>
              )}
            </Space>
          )
        }
      >
        {detail && (
          <Flex vertical gap={24}>
            <Descriptions
              column={2}
              size="small"
              items={[
                { label: '状态', children: <Tag color={STATUS[detail.status].color}>{STATUS[detail.status].text}</Tag> },
                { label: '金额', children: yuan(detail.amount_cents) + (detail.refunded_cents ? `（已退 ${yuan(detail.refunded_cents)}）` : '') },
                { label: '游戏', children: detail.game_name },
                { label: '区服', children: detail.server || '无' },
                { label: '段位', children: `${detail.from_rank} 到 ${detail.to_rank}，${detail.steps} 段` },
                { label: '承诺时长', children: `${detail.promised_hours} 小时` },
                { label: '打手', children: detail.booster_id ? boosterName[detail.booster_id] || `#${detail.booster_id}` : '未分配' },
                { label: '抽佣', children: `${detail.commission_bps / 100}%` },
                { label: '付款时间', children: fullTime(detail.paid_at) },
                { label: '截止时间', children: fullTime(detail.deadline_at) || '接单后计算' },
                { label: '游戏账号', children: detail.has_account ? '已提供（只有接单打手能看）' : '未提供' },
                { label: '店铺', children: detail.shop_name },
                ...(detail.buyer_note ? [{ label: '买家备注', children: detail.buyer_note, span: 2 }] : []),
                ...(detail.dispute_reason ? [{ label: '申诉理由', children: detail.dispute_reason, span: 2 }] : []),
              ]}
            />
            <div>
              <Typography.Title level={5}>操作记录</Typography.Title>
              <OrderTimeline events={detail.events || []} />
            </div>
          </Flex>
        )}
      </Drawer>

      <AssignModal order={assigning} boosters={boosters} onClose={() => setAssigning(null)} onDone={(id) => after(id)} />
      <RefundModal order={refunding} onClose={() => setRefunding(null)} onDone={(id) => after(id)} />
    </Card>
  )
}

function AssignModal({ order, boosters, onClose, onDone }: { order: BoostOrder | null; boosters: Booster[]; onClose: () => void; onDone: (id: number) => void }) {
  const { api } = useTenant()
  const { message } = App.useApp()
  const [bid, setBid] = useState<number>()
  const [busy, setBusy] = useState(false)
  useEffect(() => setBid(undefined), [order])

  const ok = async () => {
    if (!order || !bid) return
    setBusy(true)
    try {
      await api.assign(order.id, bid)
      message.success('已派单')
      onClose()
      onDone(order.id)
    } catch (e) {
      message.error(errMsg(e))
    } finally {
      setBusy(false)
    }
  }

  return (
    <Modal title="派单" open={!!order} onCancel={onClose} onOk={ok} okButtonProps={{ disabled: !bid, loading: busy }} okText="派单">
      {order && (
        <Flex vertical gap={12}>
          <Typography.Text>
            {order.game_name} {order.from_rank} 到 {order.to_rank}，承诺 {order.promised_hours} 小时
          </Typography.Text>
          <Select
            placeholder="选择打手"
            value={bid}
            onChange={setBid}
            options={boosters.filter((b) => b.status === 'active').map((b) => ({ value: b.id, label: `${b.nickname}（信用分 ${b.credit_score}）` }))}
            notFoundContent="没有可用的打手，先在“打手”里添加"
          />
        </Flex>
      )}
    </Modal>
  )
}

function RefundModal({ order, onClose, onDone }: { order: BoostOrder | null; onClose: () => void; onDone: (id: number) => void }) {
  const { api } = useTenant()
  const { message } = App.useApp()
  const [form] = Form.useForm()
  const [busy, setBusy] = useState(false)
  const kind = Form.useWatch('kind', form)
  const left = order ? order.amount_cents - order.refunded_cents : 0

  useEffect(() => {
    if (order) form.setFieldsValue({ kind: 'full', amount: undefined, note: '' })
  }, [order, form])

  const ok = async () => {
    if (!order) return
    const v = await form.validateFields()
    setBusy(true)
    try {
      await api.refund(order.id, v.kind === 'full' ? 0 : Math.round(v.amount * 100), v.note || '')
      message.success('退款已提交')
      onClose()
      onDone(order.id)
    } catch (e) {
      message.error(errMsg(e))
    } finally {
      setBusy(false)
    }
  }

  return (
    <Modal title="协商退款" open={!!order} onCancel={onClose} onOk={ok} okText="确认退款" okButtonProps={{ danger: true, loading: busy }}>
      {order && (
        <Form form={form} layout="vertical" requiredMark={false}>
          <Typography.Paragraph type="secondary">
            可退 {yuan(left)}。全额退款后订单关闭；部分退款后订单按完成处理，剩余金额扣除抽佣后结算给你。
          </Typography.Paragraph>
          <Form.Item name="kind">
            <Radio.Group
              options={[
                { value: 'full', label: `全额退款 ${yuan(left)}` },
                { value: 'part', label: '部分退款' },
              ]}
            />
          </Form.Item>
          {kind === 'part' && (
            <Form.Item
              name="amount"
              label="退款金额（元）"
              rules={[
                { required: true, message: '请填写退款金额' },
                { type: 'number', min: 0.01, max: left / 100, message: `金额在 0.01 到 ${left / 100} 之间` },
              ]}
            >
              <InputNumber style={{ width: '100%' }} precision={2} min={0.01} max={left / 100} prefix="¥" />
            </Form.Item>
          )}
          <Form.Item name="note" label="说明（买家可以看到）">
            <Input.TextArea rows={3} maxLength={500} placeholder="例如：和买家协商一致，退回未完成的两段" />
          </Form.Item>
        </Form>
      )}
    </Modal>
  )
}
