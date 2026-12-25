import { useCallback, useEffect, useState } from 'react'
import { useNavigate } from 'react-router'
import { App, Button, Card, Flex, Form, Input, InputNumber, Modal, Popconfirm, Segmented, Space, Table, Tag, Tooltip, Typography } from 'antd'
import { PlusOutlined } from '@ant-design/icons'
import { adminApi, type Tenant, type TenantStats } from '../../api'
import { errMsg, fullTime, time, yuan } from '../../format'

export default function Tenants() {
  const { message } = App.useApp()
  const nav = useNavigate()
  const [list, setList] = useState<Tenant[]>([])
  const [defaultBps, setDefaultBps] = useState(500)
  const [loading, setLoading] = useState(true)
  const [creating, setCreating] = useState(false)
  const [editing, setEditing] = useState<Tenant | null>(null)
  const [busy, setBusy] = useState(false)
  const [form] = Form.useForm()
  const [bpsForm] = Form.useForm()
  // 经营概况：最近 days 天
  const [days, setDays] = useState(30)
  const [stats, setStats] = useState<Record<number, TenantStats>>({})
  useEffect(() => {
    adminApi
      .tenantStats(days)
      .then((list) => setStats(Object.fromEntries(list.map((s) => [s.tenant_id, s]))))
      .catch((e) => message.error(errMsg(e)))
  }, [days, message])
  const st = (t: Tenant) => stats[t.id]

  const load = useCallback(async () => {
    setLoading(true)
    try {
      const r = await adminApi.tenants()
      setList(r.items)
      setDefaultBps(r.defaultBps)
    } catch (e) {
      message.error(errMsg(e))
    } finally {
      setLoading(false)
    }
  }, [message])
  useEffect(() => {
    load()
  }, [load])

  const patch = async (t: Tenant, body: { status?: Tenant['status']; commission_bps?: number }) => {
    try {
      await adminApi.patchTenant(t.id, body)
      message.success('已保存')
      load()
      return true
    } catch (e) {
      message.error(errMsg(e))
      return false
    }
  }

  const create = async () => {
    const v = await form.validateFields()
    setBusy(true)
    try {
      await adminApi.createTenant(v)
      message.success('已开通')
      setCreating(false)
      form.resetFields()
      load()
    } catch (e) {
      message.error(errMsg(e))
    } finally {
      setBusy(false)
    }
  }

  const saveBps = async (reset: boolean) => {
    if (!editing) return
    const pct = reset ? -1 : (await bpsForm.validateFields()).pct
    if (await patch(editing, { commission_bps: reset ? -1 : Math.round(pct * 100) })) setEditing(null)
  }

  return (
    <Card
      title="商家"
      extra={
        <Space>
          <Segmented
            value={days}
            onChange={(v) => setDays(Number(v))}
            options={[
              { label: '近 7 天', value: 7 },
              { label: '近 30 天', value: 30 },
              { label: '近 90 天', value: 90 },
            ]}
          />
          <Button type="primary" icon={<PlusOutlined />} onClick={() => setCreating(true)}>
            开通商家
          </Button>
        </Space>
      }
    >
      <Typography.Paragraph type="secondary">平台默认抽佣 {defaultBps / 100}%，可以给单个商家单独设置。暂停后商家的店铺对买家不可见，已有订单照常处理。</Typography.Paragraph>
      <Table
        rowKey="id"
        loading={loading}
        dataSource={list}
        pagination={{ pageSize: 20, hideOnSinglePage: true }}
        scroll={{ x: 'max-content' }}
        columns={[
          { title: '商家', render: (_, t) => <Flex vertical><span>{t.name}</span><Typography.Text type="secondary" style={{ fontSize: 12 }}>{t.code}</Typography.Text></Flex> },
          { title: '状态', render: (_, t) => (t.status === 'active' ? <Tag color="success">正常</Tag> : <Tag color="red">已暂停</Tag>) },
          {
            title: `近 ${days} 天成交`,
            align: 'right',
            sorter: (a, b) => (st(a)?.gmv_cents || 0) - (st(b)?.gmv_cents || 0),
            render: (_, t) => (
              <Flex vertical align="flex-end" className="tenant-gmv">
                <span className="num">{yuan(st(t)?.gmv_cents || 0)}</span>
                <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                  {st(t)?.orders || 0} 单{st(t)?.refunded ? `，退款 ${st(t)!.refunded}` : ''}
                </Typography.Text>
              </Flex>
            ),
          },
          {
            title: '申诉中',
            align: 'right',
            render: (_, t) => (st(t)?.disputed ? <Tag color="orange">{st(t)!.disputed}</Tag> : <Typography.Text type="secondary">0</Typography.Text>),
          },
          { title: '在售商品', align: 'right', render: (_, t) => <span className="num">{st(t)?.active_items || 0}</span> },
          {
            title: '评分',
            render: (_, t) =>
              st(t)?.rating_count ? (
                <span className="num">
                  ★ {st(t)!.rating_avg.toFixed(1)}
                  <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                    {' '}
                    · {st(t)!.rating_count} 条
                  </Typography.Text>
                </span>
              ) : (
                <Typography.Text type="secondary">暂无</Typography.Text>
              ),
          },
          {
            title: '最近成交',
            render: (_, t) =>
              st(t)?.last_order_at ? (
                <Tooltip title={fullTime(st(t)!.last_order_at)}>{time(st(t)!.last_order_at)}</Tooltip>
              ) : (
                <Typography.Text type="secondary">—</Typography.Text>
              ),
          },
          {
            title: '抽佣',
            render: (_, t) => (t.commission_bps === null ? <Typography.Text type="secondary">默认 {defaultBps / 100}%</Typography.Text> : `${t.commission_bps / 100}%`),
          },
          { title: '开通时间', render: (_, t) => fullTime(t.created_at).slice(0, 10) },
          {
            title: '操作',
            fixed: 'right',
            render: (_, t) => (
              <Space size={4}>
                <Button type="link" size="small" onClick={() => nav(`/t/${t.id}/orders`)}>
                  进入后台
                </Button>
                <Button
                  type="link"
                  size="small"
                  onClick={() => {
                    setEditing(t)
                    bpsForm.setFieldsValue({ pct: (t.commission_bps ?? defaultBps) / 100 })
                  }}
                >
                  调整抽佣
                </Button>
                {t.status === 'active' ? (
                  <Popconfirm title={`暂停 ${t.name}？它的店铺会对买家隐藏。`} onConfirm={() => patch(t, { status: 'suspended' })}>
                    <Button type="link" size="small" danger>
                      暂停
                    </Button>
                  </Popconfirm>
                ) : (
                  <Button type="link" size="small" onClick={() => patch(t, { status: 'active' })}>
                    恢复
                  </Button>
                )}
              </Space>
            ),
          },
        ]}
      />
      <Modal title="开通商家" open={creating} onCancel={() => setCreating(false)} onOk={create} okButtonProps={{ loading: busy }}>
        <Form form={form} layout="vertical" requiredMark={false}>
          <Form.Item name="name" label="商家名称" rules={[{ required: true, message: '请填写商家名称' }]}>
            <Input maxLength={40} />
          </Form.Item>
          <Form.Item name="code" label="商家代码" extra="内部标识，小写字母、数字或短横线，开通后不能改" rules={[{ required: true, pattern: /^[a-z0-9-]{2,32}$/, message: '2 到 32 位小写字母、数字或短横线' }]}>
            <Input maxLength={32} />
          </Form.Item>
          <Form.Item name="owner_phone" label="店主手机号" extra="店主需要先注册（用这个手机号登录过一次）" rules={[{ required: true, pattern: /^1\d{10}$/, message: '请输入正确的手机号' }]}>
            <Input maxLength={11} />
          </Form.Item>
        </Form>
      </Modal>
      <Modal
        title={`调整抽佣：${editing?.name || ''}`}
        open={!!editing}
        onCancel={() => setEditing(null)}
        footer={[
          <Button key="reset" onClick={() => saveBps(true)}>
            恢复平台默认
          </Button>,
          <Button key="ok" type="primary" onClick={() => saveBps(false)}>
            保存
          </Button>,
        ]}
      >
        <Form form={bpsForm} layout="vertical" requiredMark={false}>
          <Form.Item name="pct" label="抽佣比例（%）" extra="只影响之后的新订单，已下单的按下单时的比例结算" rules={[{ required: true }]}>
            <InputNumber min={0} max={50} precision={2} suffix="%" style={{ width: 200 }} />
          </Form.Item>
        </Form>
      </Modal>
    </Card>
  )
}
