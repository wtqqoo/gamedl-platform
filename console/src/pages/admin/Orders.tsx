import { useCallback, useEffect, useState } from 'react'
import { useSearchParams } from 'react-router'
import { App, Button, Card, Drawer, Flex, Form, Input, InputNumber, Modal, Radio, Select, Space, Table, Tabs, Tag, Typography } from 'antd'
import type { ColumnsType } from 'antd/es/table'
import { adminApi, type BoostOrder, type BoostOrderDetail, type BoostStatus, type ItemKind } from '../../api'
import { KIND_FILTER, errMsg, kindName, orderSpec, statusOf, time, yuan } from '../../format'
import OrderInfo from '../../components/OrderInfo'
import OrderChat from '../../components/OrderChat'
import { LoadMore, usePaged } from '../../usePaged'
import { ImagesUpload } from '../../components/ImageUpload'

const TABS: { key: string; label: string; status?: BoostStatus }[] = [
  { key: 'all', label: '全部' },
  { key: 'waiting', label: '待接单', status: 'waiting' },
  { key: 'in_progress', label: '进行中', status: 'in_progress' },
  { key: 'delivered', label: '待验收', status: 'delivered' },
  { key: 'disputed', label: '申诉中', status: 'disputed' },
  { key: 'completed', label: '已完成', status: 'completed' },
  { key: 'refunded', label: '已退款', status: 'refunded' },
]

// disputes 为 true 时是“申诉处理”页：只看申诉中的订单，打开详情直接裁定
export default function AdminOrders({ disputes = false }: { disputes?: boolean }) {
  const { message } = App.useApp()
  const [params, setParams] = useSearchParams()
  // 从运营看板的商家排行点进来时只看这个商家
  const tenantId = disputes ? 0 : Number(params.get('tenant_id')) || 0
  const [tab, setTab] = useState(() => (TABS.some((t) => t.key === params.get('tab')) ? params.get('tab')! : 'all'))
  const [keyword, setKeyword] = useState('')
  const [kind, setKind] = useState<ItemKind | ''>('')
  const [detail, setDetail] = useState<BoostOrderDetail | null>(null)
  const [resolving, setResolving] = useState<BoostOrder | null>(null)

  // 筛选和搜索在服务器上做，列表按页加载
  const fetchPage = useCallback(
    (before?: number) => {
      const st = disputes ? 'disputed' : TABS.find((t) => t.key === tab)?.status
      return adminApi.orders({ status: st ? [st] : undefined, keyword, kind, tenant_id: tenantId }, before)
    },
    [disputes, tab, keyword, kind, tenantId],
  )
  const list = usePaged(fetchPage)
  const load = list.reload

  const open = async (id: number) => {
    try {
      setDetail(await adminApi.order(id))
    } catch (e) {
      message.error(errMsg(e))
    }
  }

  const columns: ColumnsType<BoostOrder> = [
    {
      title: '订单',
      render: (_, o) => (
        <Flex vertical>
          <Typography.Link onClick={() => open(o.id)} className="num">
            {o.order_no}
          </Typography.Link>
          <Typography.Text type="secondary" style={{ fontSize: 12 }}>
            {time(o.created_at)}
          </Typography.Text>
        </Flex>
      ),
    },
    { title: '店铺', dataIndex: 'shop_name' },
    { title: '游戏和内容', render: (_, o) => `${o.game_name}${kindName(o.kind)} ${orderSpec(o)}` },
    { title: '金额', align: 'right', render: (_, o) => <span className="num">{yuan(o.amount_cents)}</span> },
    {
      title: '状态',
      render: (_, o) => (
        <Space size={4}>
          <Tag color={statusOf(o).color}>{statusOf(o).text}</Tag>
          {o.overdue && <Tag color="red">超时</Tag>}
        </Space>
      ),
    },
    ...(disputes ? [{ title: '申诉理由', ellipsis: true, render: (_: unknown, o: BoostOrder) => o.dispute_reason }] : []),
    {
      title: '操作',
      render: (_, o) => (
        <Space size={4}>
          <Button type="link" size="small" onClick={() => open(o.id)}>
            {disputes ? '查看并裁定' : '详情'}
          </Button>
        </Space>
      ),
    },
  ]

  return (
    <Card
      title={disputes ? '申诉处理' : '订单'}
      extra={
        <Space>
          <Select aria-label="业务" value={kind} onChange={setKind} options={KIND_FILTER} style={{ width: 110 }} />
          <Input.Search
            placeholder="搜订单号或店铺"
            allowClear
            onSearch={setKeyword}
            onChange={(e) => !e.target.value && setKeyword('')}
            style={{ width: 240 }}
          />
          <Button onClick={load}>刷新</Button>
        </Space>
      }
    >
      {disputes ? (
        <Typography.Paragraph type="secondary">
          买家在订单进行中或待验收时可以申诉。看完操作记录和截图后裁定：判给商家（订单完成并结算）、部分退款或全额退款。
        </Typography.Paragraph>
      ) : (
        <Tabs
          activeKey={tab}
          onChange={setTab}
          items={TABS.map((t) => {
            const n = t.status ? list.counts[t.status] || 0 : 0
            return { key: t.key, label: t.key === 'all' || !n ? t.label : `${t.label} ${n}` }
          })}
        />
      )}
      {tenantId > 0 && (
        <Tag
          closable
          onClose={() => {
            params.delete('tenant_id')
            params.delete('tenant')
            setParams(params)
          }}
          style={{ marginBottom: 12 }}
        >
          只看商家：{params.get('tenant') || `#${tenantId}`}
        </Tag>
      )}
      <Table rowKey="id" columns={columns} dataSource={list.items} loading={list.loading} pagination={false} />
      <LoadMore list={list} />

      <Drawer
        title={detail ? `订单 ${detail.order_no}` : ''}
        open={!!detail}
        onClose={() => setDetail(null)}
        size={600}
        extra={
          detail?.status === 'disputed' && (
            <Button type="primary" onClick={() => setResolving(detail)}>
              裁定
            </Button>
          )
        }
      >
        {detail && <OrderInfo order={detail} chat={<OrderChat orderId={detail.id} kind={detail.kind} status={detail.status} load={adminApi.messages} />} />}
      </Drawer>

      <ResolveModal
        order={resolving}
        onClose={() => setResolving(null)}
        onDone={async () => {
          setDetail(null)
          await load()
        }}
      />
    </Card>
  )
}

function ResolveModal({ order, onClose, onDone }: { order: BoostOrder | null; onClose: () => void; onDone: () => void }) {
  const { message } = App.useApp()
  const [form] = Form.useForm()
  const [busy, setBusy] = useState(false)
  const kind = Form.useWatch('kind', form)
  const left = order ? order.amount_cents - order.refunded_cents : 0

  useEffect(() => {
    if (order) form.setFieldsValue({ kind: 'release', amount: undefined, note: '', images: [] })
  }, [order, form])

  const ok = async () => {
    if (!order) return
    const v = await form.validateFields()
    const cents = v.kind === 'release' ? 0 : v.kind === 'full' ? order.amount_cents : Math.round(v.amount * 100)
    setBusy(true)
    try {
      await adminApi.resolve(order.id, cents, v.note, v.images || [])
      message.success('已裁定')
      onClose()
      onDone()
    } catch (e) {
      message.error(errMsg(e))
    } finally {
      setBusy(false)
    }
  }

  return (
    <Modal title="裁定申诉" open={!!order} onCancel={onClose} onOk={ok} okText="确认裁定" okButtonProps={{ loading: busy }}>
      {order && (
        <Form form={form} layout="vertical" requiredMark={false}>
          <Typography.Paragraph type="secondary">订单金额 {yuan(order.amount_cents)}，裁定后买家、商家都会收到通知，不能撤回。</Typography.Paragraph>
          <Form.Item name="kind">
            <Radio.Group
              style={{ display: 'flex', flexDirection: 'column', gap: 8 }}
              options={[
                { value: 'release', label: '判给商家：订单完成，按抽佣结算给商家' },
                { value: 'part', label: '部分退款：退一部分给买家，剩余结算给商家' },
                { value: 'full', label: `全额退款：退 ${yuan(left)} 给买家` },
              ]}
            />
          </Form.Item>
          {kind === 'part' && (
            <Form.Item
              name="amount"
              label="退给买家（元）"
              rules={[
                { required: true, message: '请填写退款金额' },
                { type: 'number', min: 0.01, max: left / 100 - 0.01, message: '部分退款要小于订单金额' },
              ]}
            >
              <InputNumber style={{ width: '100%' }} precision={2} prefix="¥" />
            </Form.Item>
          )}
          <Form.Item name="note" label="裁定说明（买家和商家都能看到）" rules={[{ required: true, message: '请填写裁定说明' }]}>
            <Input.TextArea rows={3} maxLength={500} placeholder="例如：截图显示已打到钻石，未到星耀，退回最后一段的费用" />
          </Form.Item>
          <Form.Item name="images" label="截图（选填）">
            <ImagesUpload />
          </Form.Item>
        </Form>
      )}
    </Modal>
  )
}
