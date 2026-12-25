import { useCallback, useEffect, useState } from 'react'
import { Alert, App, Button, Card, Drawer, Flex, Form, Input, InputNumber, Modal, Statistic, Table, Tag, Typography } from 'antd'
import { useTenant } from '../../layouts/TenantLayout'
import type { BoosterEarning, EarningOrder, Settlement } from '../../api'
import { errMsg, fullTime, kindName, time, yuan } from '../../format'
import { LoadMore, usePaged } from '../../usePaged'

const pct = (bps: number) => `${bps / 100}%`

// 打手结算：每单打手收入 = 店铺到手（实收 - 平台抽佣）× 接单时的分成比例。
// 平台只把钱打给店铺；店铺线下给打手打款后，在这里登记一笔结算，打手在 App 里能看到。
export default function Payouts() {
  const { api } = useTenant()
  const { message } = App.useApp()
  const [list, setList] = useState<BoosterEarning[]>([])
  const [loading, setLoading] = useState(true)
  const [settling, setSettling] = useState<BoosterEarning | null>(null)
  const [sharing, setSharing] = useState<BoosterEarning | null>(null)
  const fetchPage = useCallback((before?: number) => api.settlements(before), [api])
  const history = usePaged<Settlement>(fetchPage)

  const load = useCallback(async () => {
    setLoading(true)
    try {
      setList(await api.earnings())
    } catch (e) {
      message.error(errMsg(e))
    } finally {
      setLoading(false)
    }
  }, [api, message])
  useEffect(() => {
    load()
  }, [load])

  const total = list.reduce((s, b) => s + b.unsettled_cents, 0)

  return (
    <Flex vertical gap={16}>
      <Card title="打手结算">
        <Alert
          type="info"
          showIcon
          style={{ marginBottom: 16 }}
          title="每单打手收入 = 店铺到手（实收扣掉平台抽佣）× 接单时的分成比例。平台只把钱打给店铺，给打手打款由店铺线下完成，打完后在这里登记，打手在 App 里能看到。"
        />
        <Flex gap={48} style={{ marginBottom: 16 }}>
          <Statistic title="待结算合计" value={yuan(total)} />
          <Statistic title="待结算打手" value={list.filter((b) => b.unsettled_orders > 0).length} suffix="人" />
        </Flex>
        <Table
          rowKey="booster_id"
          loading={loading}
          dataSource={list}
          pagination={false}
          columns={[
            {
              title: '打手',
              render: (_, b) => (
                <Flex gap={8} align="center">
                  {b.nickname}
                  {b.status !== 'active' && <Tag>已暂停</Tag>}
                </Flex>
              ),
            },
            {
              title: '分成比例',
              render: (_, b) => (
                <Button type="link" size="small" style={{ padding: 0 }} onClick={() => setSharing(b)}>
                  {pct(b.share_bps)}
                </Button>
              ),
            },
            { title: '待结算', align: 'right', render: (_, b) => (b.unsettled_orders ? `${b.unsettled_orders} 单 · ${yuan(b.unsettled_cents)}` : '—') },
            { title: '已结算', align: 'right', render: (_, b) => `${yuan(b.settled_cents)}` },
            { title: '上次结算', render: (_, b) => fullTime(b.last_settled_at) || '—' },
            {
              title: '操作',
              render: (_, b) => (
                <Button type="primary" size="small" disabled={!b.unsettled_orders} onClick={() => setSettling(b)}>
                  结算
                </Button>
              ),
            },
          ]}
        />
      </Card>

      <Card title="结算记录">
        <Table
          rowKey="id"
          loading={history.loading}
          dataSource={history.items}
          pagination={false}
          columns={[
            { title: '时间', render: (_, s) => fullTime(s.created_at) },
            { title: '打手', dataIndex: 'nickname' },
            { title: '订单', align: 'right', render: (_, s) => `${s.order_count} 单` },
            { title: '金额', align: 'right', render: (_, s) => `${yuan(s.amount_cents)}` },
            { title: '备注', render: (_, s) => s.note || <Typography.Text type="secondary">—</Typography.Text> },
          ]}
        />
        <LoadMore list={history} />
      </Card>

      <SettleDrawer
        booster={settling}
        onClose={() => setSettling(null)}
        onDone={() => {
          setSettling(null)
          load()
          history.reload()
        }}
      />
      <ShareModal booster={sharing} onClose={() => setSharing(null)} onDone={() => (setSharing(null), load())} />
    </Flex>
  )
}

function SettleDrawer({ booster, onClose, onDone }: { booster: BoosterEarning | null; onClose: () => void; onDone: () => void }) {
  const { api } = useTenant()
  const { message, modal } = App.useApp()
  const [orders, setOrders] = useState<EarningOrder[]>([])
  const [loading, setLoading] = useState(false)
  const [note, setNote] = useState('')
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    if (!booster) return
    setNote('')
    setLoading(true)
    api
      .unsettled(booster.booster_id)
      .then(setOrders)
      .catch((e) => message.error(errMsg(e)))
      .finally(() => setLoading(false))
  }, [booster, api, message])

  const sum = orders.reduce((s, o) => s + o.earning_cents, 0)
  const submit = () => {
    if (!booster) return
    modal.confirm({
      title: `确认已给 ${booster.nickname} 打款 ${yuan(sum)}？`,
      content: '登记后这些订单标为已结算，不能撤销。请先线下打款再登记。',
      okText: '已打款，登记',
      onOk: async () => {
        setBusy(true)
        try {
          await api.settle(booster.booster_id, sum, note)
          message.success('已登记结算')
          onDone()
        } catch (e) {
          message.error(errMsg(e))
        } finally {
          setBusy(false)
        }
      },
    })
  }

  return (
    <Drawer
      title={booster ? `给 ${booster.nickname} 结算` : ''}
      open={!!booster}
      onClose={onClose}
      size={720}
      extra={
        <Button type="primary" loading={busy} disabled={!orders.length} onClick={submit}>
          登记结算 {yuan(sum)}
        </Button>
      }
    >
      <Flex vertical gap={16}>
        <Table
          rowKey="id"
          size="small"
          loading={loading}
          dataSource={orders}
          pagination={false}
          columns={[
            {
              title: '订单',
              render: (_, o) => (
                <Flex vertical>
                  <span>
                    <Tag>{kindName(o.kind)}</Tag>
                    {o.title}
                  </span>
                  <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                    {o.order_no} · {time(o.finished_at)} 完成
                  </Typography.Text>
                </Flex>
              ),
            },
            { title: '实收', align: 'right', render: (_, o) => `${yuan(o.amount_cents)}` },
            { title: '店铺到手', align: 'right', render: (_, o) => `${yuan(o.income_cents)}` },
            { title: '分成', align: 'right', render: (_, o) => pct(o.share_bps) },
            { title: '打手收入', align: 'right', render: (_, o) => <b>{yuan(o.earning_cents)}</b> },
          ]}
          summary={() =>
            orders.length > 0 && (
              <Table.Summary.Row>
                <Table.Summary.Cell index={0} colSpan={4}>
                  合计 {orders.length} 单
                </Table.Summary.Cell>
                <Table.Summary.Cell index={1} align="right">
                  <b>{yuan(sum)}</b>
                </Table.Summary.Cell>
              </Table.Summary.Row>
            )
          }
        />
        <Input maxLength={200} value={note} onChange={(e) => setNote(e.target.value)} placeholder="备注，选填：例如打款方式、流水号" />
      </Flex>
    </Drawer>
  )
}

function ShareModal({ booster, onClose, onDone }: { booster: BoosterEarning | null; onClose: () => void; onDone: () => void }) {
  const { api } = useTenant()
  const { message } = App.useApp()
  const [form] = Form.useForm()
  const [busy, setBusy] = useState(false)
  useEffect(() => {
    if (booster) form.setFieldsValue({ pct: booster.share_bps / 100 })
  }, [booster, form])

  const ok = async () => {
    if (!booster) return
    const v = await form.validateFields()
    setBusy(true)
    try {
      await api.setBoosterShare(booster.booster_id, Math.round(v.pct * 100))
      message.success('已修改')
      onDone()
    } catch (e) {
      message.error(errMsg(e))
    } finally {
      setBusy(false)
    }
  }

  return (
    <Modal title={booster ? `${booster.nickname} 的分成比例` : ''} open={!!booster} onCancel={onClose} onOk={ok} okButtonProps={{ loading: busy }}>
      <Form form={form} layout="vertical" requiredMark={false}>
        <Form.Item name="pct" label="打手拿店铺到手收入的" extra="只影响以后接的单，已经接的单按接单时的比例算。" rules={[{ required: true, message: '请输入比例' }]}>
          <InputNumber min={0} max={100} step={5} precision={2} suffix="%" style={{ width: 160 }} />
        </Form.Item>
      </Form>
    </Modal>
  )
}
