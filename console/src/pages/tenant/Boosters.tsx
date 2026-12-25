import { useCallback, useEffect, useState } from 'react'
import { App, Avatar, Button, Card, Form, Input, Modal, Popconfirm, Segmented, Space, Table, Tag, Tooltip, Typography } from 'antd'
import { PlusOutlined } from '@ant-design/icons'
import { useTenant } from '../../layouts/TenantLayout'
import type { Booster, BoosterStat } from '../../api'
import { errMsg, fullTime } from '../../format'

export default function Boosters() {
  const { api, can } = useTenant()
  const { message } = App.useApp()
  const [list, setList] = useState<Booster[]>([])
  const [loading, setLoading] = useState(true)
  const [adding, setAdding] = useState(false)
  const [busy, setBusy] = useState(false)
  const [form] = Form.useForm()
  const [days, setDays] = useState(30)
  const [stats, setStats] = useState<Record<number, BoosterStat>>({})

  // 接单表现只给管理员看
  useEffect(() => {
    if (!can('admin')) return
    api
      .boosterStats(days)
      .then((list) => setStats(Object.fromEntries(list.map((s) => [s.booster_id, s]))))
      .catch((e) => message.error(errMsg(e)))
  }, [api, can, days, message, list])

  const load = useCallback(async () => {
    setLoading(true)
    try {
      setList(await api.boosters())
    } catch (e) {
      message.error(errMsg(e))
    } finally {
      setLoading(false)
    }
  }, [api, message])
  useEffect(() => {
    load()
  }, [load])

  const setStatus = async (b: Booster, status: Booster['status']) => {
    try {
      await api.setBooster(b.id, status)
      load()
    } catch (e) {
      message.error(errMsg(e))
    }
  }

  const hide = async (b: Booster) => {
    try {
      await api.hideBooster(b.id)
      message.success('已撤下')
      load()
    } catch (e) {
      message.error(errMsg(e))
    }
  }

  const add = async () => {
    const v = await form.validateFields()
    setBusy(true)
    try {
      await api.addBooster(v.phone, v.nickname || '')
      message.success('已添加')
      setAdding(false)
      form.resetFields()
      load()
    } catch (e) {
      message.error(errMsg(e))
    } finally {
      setBusy(false)
    }
  }

  return (
    <Card
      title="打手"
      extra={
        can('admin') && (
          <Space>
            <Segmented
              value={days}
              onChange={(v) => setDays(v as number)}
              options={[
                { label: '近 7 天', value: 7 },
                { label: '近 30 天', value: 30 },
                { label: '近 90 天', value: 90 },
              ]}
            />
            <Button type="primary" icon={<PlusOutlined />} onClick={() => setAdding(true)}>
              添加打手
            </Button>
          </Space>
        )
      }
    >
      <Table
        rowKey="id"
        loading={loading}
        dataSource={list}
        pagination={false}
        scroll={{ x: 'max-content' }}
        columns={[
          {
            title: '昵称',
            render: (_, b) => (
              <Space>
                <Avatar src={b.avatar_url || undefined}>{b.nickname.slice(0, 1)}</Avatar>
                <Space orientation="vertical" size={0}>
                  <Space size={6}>
                    {b.nickname}
                    {b.status === 'active' ? <Tag color="success">接单中</Tag> : <Tag>已暂停</Tag>}
                  </Space>
                  <Typography.Text type="secondary" style={{ fontSize: 12 }} title={fullTime(b.created_at)}>
                    {fullTime(b.created_at).slice(0, 10)} 加入
                  </Typography.Text>
                </Space>
              </Space>
            ),
          },
          {
            title: '陪玩师主页',
            render: (_, b) =>
              b.listed ? (
                <Space orientation="vertical" size={2}>
                  <Tag color="processing">已公开，可点名</Tag>
                  <Typography.Text type="secondary" ellipsis style={{ maxWidth: 150 }}>
                    {b.intro}
                  </Typography.Text>
                </Space>
              ) : (
                <Typography.Text type="secondary">未公开</Typography.Text>
              ),
          },
          { title: '分成', align: 'right', render: (_, b) => `${b.share_bps / 100}%` },
          ...(can('admin')
            ? [
                {
                  title: <Tooltip title="现在代练中、待验收的单">手上</Tooltip>,
                  key: 'active',
                  align: 'right' as const,
                  render: (_: unknown, b: Booster) => stats[b.id]?.active ?? '-',
                },
                {
                  title: <Tooltip title={`近 ${days} 天完成的订单`}>完成</Tooltip>,
                  key: 'completed',
                  align: 'right' as const,
                  render: (_: unknown, b: Booster) => stats[b.id]?.completed ?? '-',
                },
                {
                  title: <Tooltip title="在承诺时间内提交验收的代练、陪玩单占比">准时率</Tooltip>,
                  key: 'on_time',
                  align: 'right' as const,
                  render: (_: unknown, b: Booster) => {
                    const s = stats[b.id]
                    if (!s || !s.timed) return <Typography.Text type="secondary">-</Typography.Text>
                    const pct = Math.round((s.on_time / s.timed) * 100)
                    return <Typography.Text type={pct < 80 ? 'danger' : undefined}>{pct}%</Typography.Text>
                  },
                },
                {
                  title: '评分',
                  key: 'rating',
                  align: 'right' as const,
                  render: (_: unknown, b: Booster) => {
                    const s = stats[b.id]
                    if (!s || !s.reviews) return <Typography.Text type="secondary">-</Typography.Text>
                    return (
                      <Space size={4}>
                        {s.avg_rating.toFixed(1)}
                        <Typography.Text type="secondary">
                          （{s.reviews} 条{s.bad_reviews ? `，差评 ${s.bad_reviews}` : ''}）
                        </Typography.Text>
                      </Space>
                    )
                  },
                },
                {
                  title: '被申诉',
                  key: 'disputed',
                  align: 'right' as const,
                  render: (_: unknown, b: Booster) => {
                    const n = stats[b.id]?.disputed
                    return n ? <Typography.Text type="danger">{n}</Typography.Text> : (n ?? '-')
                  },
                },
              ]
            : []),
          { title: '信用分', dataIndex: 'credit_score', align: 'right' },
          {
            title: '操作',
            fixed: 'right',
            render: (_, b) =>
              can('admin') && (
                <Space size={0}>
                  {b.listed && (
                    <Popconfirm title="撤下后买家在店铺页看不到他，也不能点名。他改好介绍后可以自己重新公开。" onConfirm={() => hide(b)}>
                      <Button type="link" size="small">
                        撤下主页
                      </Button>
                    </Popconfirm>
                  )}
                  {b.status === 'active' ? (
                <Popconfirm title="暂停后他不能再接新单，已接的单不受影响。" onConfirm={() => setStatus(b, 'suspended')}>
                  <Button type="link" size="small" danger>
                    暂停
                  </Button>
                </Popconfirm>
              ) : (
                <Button type="link" size="small" onClick={() => setStatus(b, 'active')}>
                  恢复
                </Button>
              )}
                </Space>
              ),
          },
        ]}
      />
      <Modal title="添加打手" open={adding} onCancel={() => setAdding(false)} onOk={add} okButtonProps={{ loading: busy }}>
        <Form form={form} layout="vertical" requiredMark={false}>
          <Form.Item name="phone" label="手机号" extra="对方需要先用这个手机号登录过 App" rules={[{ required: true, pattern: /^1\d{10}$/, message: '请输入正确的手机号' }]}>
            <Input maxLength={11} />
          </Form.Item>
          <Form.Item name="nickname" label="昵称">
            <Input maxLength={20} placeholder="选填，买家和订单里显示" />
          </Form.Item>
        </Form>
      </Modal>
    </Card>
  )
}
