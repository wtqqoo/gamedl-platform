import { useCallback, useEffect, useMemo, useState } from 'react'
import { useSearchParams } from 'react-router'
import { Alert, App, Button, Card, Drawer, Flex, Form, Input, InputNumber, Modal, Radio, Select, Space, Table, Tabs, Tag, Typography } from 'antd'
import type { ColumnsType } from 'antd/es/table'
import { useTenant } from '../../layouts/TenantLayout'
import type { BoostOrder, BoostOrderDetail, BoostStatus, Booster } from '../../api'
import { errMsg, kindName, orderSpec, statusOf, time, yuan } from '../../format'
import OrderInfo from '../../components/OrderInfo'
import OrderChat from '../../components/OrderChat'
import { LoadMore, usePaged } from '../../usePaged'
import { ImagesUpload } from '../../components/ImageUpload'

const TABS: { key: string; label: string; status?: BoostStatus[] }[] = [
  { key: 'all', label: '全部' },
  { key: 'waiting', label: '待接单', status: ['waiting'] },
  { key: 'in_progress', label: '进行中', status: ['in_progress'] },
  { key: 'delivered', label: '待验收', status: ['delivered'] },
  { key: 'disputed', label: '申诉中', status: ['disputed'] },
  { key: 'done', label: '已完成', status: ['completed'] },
  { key: 'refund', label: '退款', status: ['refunding', 'refunded'] },
]

const REFUNDABLE: BoostStatus[] = ['waiting', 'in_progress', 'delivered', 'disputed']

export default function Orders() {
  const { api, can } = useTenant()
  const { message, modal } = App.useApp()
  const [boosters, setBoosters] = useState<Booster[]>([])
  const [params, setParams] = useSearchParams()
  const [tab, setTab] = useState(() => (TABS.some((t) => t.key === params.get('tab')) ? params.get('tab')! : 'all'))
  const [keyword, setKeyword] = useState('')
  const [detail, setDetail] = useState<BoostOrderDetail | null>(null)
  const [assigning, setAssigning] = useState<BoostOrder | null>(null)
  const [refunding, setRefunding] = useState<BoostOrder | null>(null)
  const [claiming, setClaiming] = useState<BoostOrder | null>(null)
  const [blocking, setBlocking] = useState<BoostOrder | null>(null)
  const [blocked, setBlocked] = useState<Set<number>>(new Set())

  // 筛选和搜索在服务器上做，列表按页加载
  const fetchPage = useCallback((before?: number) => api.orders({ status: TABS.find((t) => t.key === tab)?.status, keyword }, before), [api, tab, keyword])
  const list = usePaged(fetchPage)

  const loadBoosters = useCallback(async () => {
    try {
      setBoosters(await api.boosters())
    } catch (e) {
      message.error(errMsg(e))
    }
  }, [api, message])
  useEffect(() => {
    loadBoosters()
  }, [loadBoosters])
  const load = () => {
    list.reload()
    loadBoosters()
  }

  const boosterName = useMemo(() => Object.fromEntries(boosters.map((b) => [b.id, b.nickname])), [boosters])
  const tabCount = (t: (typeof TABS)[number]) => (t.status || []).reduce((n, st) => n + (list.counts[st] || 0), 0)

  const loadBlocked = useCallback(async () => {
    if (!can('admin')) return
    try {
      setBlocked(new Set((await api.blockedBuyers()).map((b) => b.buyer_id)))
    } catch {
      // 拉黑名单拿不到不影响看订单
    }
  }, [api, can])
  useEffect(() => {
    loadBlocked()
  }, [loadBlocked])

  const openDetail = async (id: number) => {
    try {
      setDetail(await api.order(id))
    } catch (e) {
      message.error(errMsg(e))
    }
  }

  // 从通知点进来时带着 ?order=ID，直接打开这一单
  const orderParam = Number(params.get('order'))
  useEffect(() => {
    if (!orderParam) return
    openDetail(orderParam)
    setParams(
      (p) => {
        p.delete('order')
        return p
      },
      { replace: true },
    )
  }, [orderParam])

  const after = async (id: number) => {
    await list.reload()
    if (detail?.id === id) openDetail(id)
  }

  // 租号验号通过：押金原路退回，订单完成
  const releaseDeposit = (o: BoostOrder) =>
    modal.confirm({
      title: '验号通过，退还押金？',
      content: `押金 ${yuan(o.deposit_cents)} 会原路退给买家，租金扣除抽佣后结算给你。请先确认已经登录检查并修改了密码。`,
      okText: '退还押金',
      onOk: async () => {
        try {
          await api.releaseDeposit(o.id)
          message.success('押金已退还')
          after(o.id)
        } catch (e) {
          message.error(errMsg(e))
        }
      },
    })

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
          <span>
            {o.game_name}
            {kindName(o.kind)}
          </span>
          <Typography.Text type="secondary" style={{ fontSize: 12 }}>
            {o.server || o.shop_name}
          </Typography.Text>
        </Flex>
      ),
    },
    {
      title: '内容',
      render: (_, o) =>
        o.kind === 'sale' ? (
          <span>{o.title.replace(/^.*?买号：/, '')}</span>
        ) : o.kind !== 'boost' ? (
          <span>{o.steps} 小时</span>
        ) : (
          <span>
            {o.from_rank} 到 {o.to_rank}
            <Typography.Text type="secondary"> {o.steps} 段</Typography.Text>
          </span>
        ),
    },
    {
      title: '金额',
      align: 'right',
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
    {
      title: '打手',
      render: (_, o) =>
        o.kind === 'rental' || o.kind === 'sale' ? '' : o.booster_id ? boosterName[o.booster_id] || `#${o.booster_id}` : <Typography.Text type="secondary">未分配</Typography.Text>,
    },
    {
      title: '状态',
      render: (_, o) => (
        <Space size={4}>
          <Tag color={statusOf(o).color}>{statusOf(o).text}</Tag>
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
          {can('admin') && o.kind === 'rental' && o.status === 'delivered' && (
            <Button type="link" size="small" onClick={() => releaseDeposit(o)}>
              退押金
            </Button>
          )}
          {can('admin') && o.status === 'waiting' && o.kind !== 'rental' && o.kind !== 'sale' && (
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
      title="订单"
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
          const n = tabCount(t)
          return { key: t.key, label: t.key === 'all' || !n ? t.label : `${t.label} ${n}` }
        })}
      />
      <Table rowKey="id" columns={columns} dataSource={list.items} loading={list.loading} pagination={false} />
      <LoadMore list={list} />

      <Drawer
        title={detail ? `订单 ${detail.order_no}` : ''}
        open={!!detail}
        onClose={() => setDetail(null)}
        size={560}
        extra={
          detail && (
            <Space>
              {can('admin') && detail.kind === 'rental' && detail.status === 'delivered' && (
                <>
                  <Button type="primary" onClick={() => releaseDeposit(detail)}>
                    验号通过，退押金
                  </Button>
                  <Button onClick={() => setClaiming(detail)}>申请扣押金</Button>
                </>
              )}
              {can('admin') && detail.status === 'waiting' && detail.kind !== 'rental' && detail.kind !== 'sale' && <Button onClick={() => setAssigning(detail)}>派单</Button>}
              {can('admin') && REFUNDABLE.includes(detail.status) && (
                <Button danger onClick={() => setRefunding(detail)}>
                  退款
                </Button>
              )}
              {can('admin') && (blocked.has(detail.buyer_id) ? <Tag>买家已拉黑</Tag> : <Button onClick={() => setBlocking(detail)}>拉黑买家</Button>)}
            </Space>
          )
        }
      >
        {detail?.kind === 'rental' && detail.status === 'delivered' && (
          <Alert
            type="warning"
            showIcon
            style={{ marginBottom: 16 }}
            title={`买家已归还，请尽快登录检查账号并修改密码。${detail.auto_accept_at ? time(detail.auto_accept_at) + ' 前' : ''}不处理会自动退还押金。`}
          />
        )}
        {detail && (
          <OrderInfo
            order={detail}
            boosterName={boosterName[detail.booster_id]}
            chat={<OrderChat orderId={detail.id} kind={detail.kind} status={detail.status} load={api.messages} send={api.sendMessage} />}
          />
        )}
      </Drawer>

      <AssignModal order={assigning} boosters={boosters} onClose={() => setAssigning(null)} onDone={(id) => after(id)} />
      <RefundModal order={refunding} onClose={() => setRefunding(null)} onDone={(id) => after(id)} />
      <ClaimModal order={claiming} onClose={() => setClaiming(null)} onDone={(id) => after(id)} />
      <BlockModal
        order={blocking}
        onClose={() => setBlocking(null)}
        onDone={() => {
          setBlocking(null)
          loadBlocked()
        }}
      />
    </Card>
  )
}

function AssignModal({
  order,
  boosters,
  onClose,
  onDone,
}: {
  order: BoostOrder | null
  boosters: Booster[]
  onClose: () => void
  onDone: (id: number) => void
}) {
  const { api } = useTenant()
  const { message } = App.useApp()
  const [bid, setBid] = useState<number>()
  const [busy, setBusy] = useState(false)
  useEffect(() => setBid(order?.designated_booster_id || undefined), [order])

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
            {order.game_name} {orderSpec(order)}，接单后 {order.promised_hours} 小时内完成
          </Typography.Text>
          {order.designated_booster_id > 0 && (
            <Typography.Text type="warning">买家点名要 {order.designated_nickname}，只能派给 Ta。Ta 接不了的话请在订单消息里和买家商量，买家可以取消重下。</Typography.Text>
          )}
          <Select
            placeholder="选择打手"
            value={bid}
            onChange={setBid}
            options={boosters.filter((b) => b.status === 'active' && (!order.designated_booster_id || b.id === order.designated_booster_id)).map((b) => ({ value: b.id, label: `${b.nickname}（信用分 ${b.credit_score}）` }))}
            notFoundContent="没有可用的打手，先在“打手”里添加"
          />
        </Flex>
      )}
    </Modal>
  )
}

function ClaimModal({ order, onClose, onDone }: { order: BoostOrder | null; onClose: () => void; onDone: (id: number) => void }) {
  const { api } = useTenant()
  const { message } = App.useApp()
  const [form] = Form.useForm()
  const [busy, setBusy] = useState(false)
  const deposit = order?.deposit_cents || 0

  useEffect(() => {
    if (order) form.setFieldsValue({ amount: undefined, note: '', images: [] })
  }, [order, form])

  const ok = async () => {
    if (!order) return
    const v = await form.validateFields()
    setBusy(true)
    try {
      await api.claimDeposit(order.id, Math.round(v.amount * 100), v.note, v.images || [])
      message.success('已提交，等平台裁定')
      onClose()
      onDone(order.id)
    } catch (e) {
      message.error(errMsg(e))
    } finally {
      setBusy(false)
    }
  }

  return (
    <Modal title="申请扣押金" open={!!order} onCancel={onClose} onOk={ok} okText="提交给平台" okButtonProps={{ loading: busy }}>
      {order && (
        <Form form={form} layout="vertical" requiredMark={false}>
          <Typography.Paragraph type="secondary">
            押金 {yuan(deposit)}。提交后订单进入申诉，平台看过说明后裁定退给买家多少，扣下的部分扣除抽佣后结算给你。
          </Typography.Paragraph>
          <Form.Item
            name="amount"
            label="要扣的金额（元）"
            rules={[
              { required: true, message: '请填写金额' },
              { type: 'number', min: 0.01, max: deposit / 100, message: `金额在 0.01 到 ${deposit / 100} 之间` },
            ]}
          >
            <InputNumber style={{ width: '100%' }} precision={2} min={0.01} max={deposit / 100} prefix="¥" />
          </Form.Item>
          <Form.Item name="note" label="原因（买家和平台都能看到）" rules={[{ required: true, message: '请写明原因' }]}>
            <Input.TextArea rows={3} maxLength={500} placeholder="例如：传说皮肤被分解，账号绑定的手机号被改" />
          </Form.Item>
          <Form.Item name="images" label="截图（选填，最多 6 张）" extra="例如游戏里的物品记录、登录提示，平台裁定时会看">
            <ImagesUpload />
          </Form.Item>
        </Form>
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
    if (order) form.setFieldsValue({ kind: 'full', amount: undefined, note: '', images: [] })
  }, [order, form])

  const ok = async () => {
    if (!order) return
    const v = await form.validateFields()
    setBusy(true)
    try {
      await api.refund(order.id, v.kind === 'full' ? 0 : Math.round(v.amount * 100), v.note || '', v.images || [])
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
          <Form.Item name="images" label="截图（选填）">
            <ImagesUpload />
          </Form.Item>
        </Form>
      )}
    </Modal>
  )
}

// 拉黑买家：以后不能在本店下单，已有订单照常进行
function BlockModal({ order, onClose, onDone }: { order: BoostOrder | null; onClose: () => void; onDone: () => void }) {
  const { api } = useTenant()
  const { message } = App.useApp()
  const [note, setNote] = useState('')
  const [busy, setBusy] = useState(false)
  useEffect(() => {
    if (order) setNote('')
  }, [order])
  const ok = async () => {
    if (!order) return
    setBusy(true)
    try {
      await api.blockBuyer(order.id, note)
      message.success('已拉黑，对方不能再在本店下单')
      onDone()
    } catch (e) {
      message.error(errMsg(e))
    } finally {
      setBusy(false)
    }
  }
  return (
    <Modal title="拉黑这位买家" open={!!order} onCancel={onClose} onOk={ok} okText="拉黑" okButtonProps={{ danger: true, loading: busy }}>
      <Typography.Paragraph type="secondary">
        拉黑后对方不能再在本店下单（看到的是“这家店暂时不接你的订单”），这笔和其他已有的订单照常进行。可以在“成员”页取消拉黑。
      </Typography.Paragraph>
      <Input.TextArea value={note} onChange={(e) => setNote(e.target.value)} maxLength={200} showCount rows={3} style={{ marginBottom: 20 }} placeholder="备注（选填），例如：恶意申诉、辱骂打手" />
    </Modal>
  )
}
