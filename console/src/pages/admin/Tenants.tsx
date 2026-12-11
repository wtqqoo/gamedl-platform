import { useCallback, useEffect, useState } from 'react'
import { useNavigate } from 'react-router'
import { App, Button, Card, Flex, Form, Input, InputNumber, Modal, Popconfirm, Space, Table, Tag, Typography } from 'antd'
import { PlusOutlined } from '@ant-design/icons'
import { adminApi, type Tenant } from '../../api'
import { errMsg, fullTime } from '../../format'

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
        <Button type="primary" icon={<PlusOutlined />} onClick={() => setCreating(true)}>
          开通商家
        </Button>
      }
    >
      <Typography.Paragraph type="secondary">平台默认抽佣 {defaultBps / 100}%，可以给单个商家单独设置。暂停后商家的店铺对买家不可见，已有订单照常处理。</Typography.Paragraph>
      <Table
        rowKey="id"
        loading={loading}
        dataSource={list}
        pagination={{ pageSize: 20, hideOnSinglePage: true }}
        columns={[
          { title: '商家', render: (_, t) => <Flex vertical><span>{t.name}</span><Typography.Text type="secondary" style={{ fontSize: 12 }}>{t.code}</Typography.Text></Flex> },
          { title: '状态', render: (_, t) => (t.status === 'active' ? <Tag color="success">正常</Tag> : <Tag color="red">已暂停</Tag>) },
          {
            title: '抽佣',
            render: (_, t) => (t.commission_bps === null ? <Typography.Text type="secondary">默认 {defaultBps / 100}%</Typography.Text> : `${t.commission_bps / 100}%`),
          },
          { title: '开通时间', render: (_, t) => fullTime(t.created_at) },
          {
            title: '操作',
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
