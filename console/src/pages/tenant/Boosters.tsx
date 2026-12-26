import { useCallback, useEffect, useState } from 'react'
import { App, Avatar, Button, Card, Divider, Form, Input, Modal, Popconfirm, Space, Table, Tag, Typography } from 'antd'
import { PlusOutlined } from '@ant-design/icons'
import { useTenant } from '../../layouts/TenantLayout'
import type { Booster } from '../../api'
import { errMsg, fullTime } from '../../format'
import BoosterInvite from '../../components/BoosterInvite'

export default function Boosters() {
  const { api, can } = useTenant()
  const { message } = App.useApp()
  const [list, setList] = useState<Booster[]>([])
  const [loading, setLoading] = useState(true)
  const [adding, setAdding] = useState(false)
  const [busy, setBusy] = useState(false)
  const [form] = Form.useForm()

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
          <Button type="primary" icon={<PlusOutlined />} onClick={() => setAdding(true)}>
            添加打手
          </Button>
        )
      }
    >
      <Table
        rowKey="id"
        loading={loading}
        dataSource={list}
        pagination={false}
        columns={[
          {
            title: '昵称',
            render: (_, b) => (
              <Space>
                <Avatar src={b.avatar_url || undefined}>{b.nickname.slice(0, 1)}</Avatar>
                {b.nickname}
              </Space>
            ),
          },
          {
            title: '陪玩师主页',
            render: (_, b) =>
              b.listed ? (
                <Space orientation="vertical" size={2}>
                  <Tag color="processing">已公开，可点名</Tag>
                  <Typography.Text type="secondary" ellipsis style={{ maxWidth: 260 }}>
                    {b.intro}
                  </Typography.Text>
                </Space>
              ) : (
                <Typography.Text type="secondary">未公开</Typography.Text>
              ),
          },
          { title: '状态', render: (_, b) => (b.status === 'active' ? <Tag color="success">接单中</Tag> : <Tag>已暂停</Tag>) },
          { title: '分成', align: 'right', render: (_, b) => `${b.share_bps / 100}%` },
          { title: '信用分', dataIndex: 'credit_score', align: 'right' },
          { title: '加入时间', render: (_, b) => fullTime(b.created_at) },
          {
            title: '操作',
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
      <Modal title="添加打手" open={adding} onCancel={() => setAdding(false)} onOk={add} okText="按手机号添加" okButtonProps={{ loading: busy }}>
        {adding && <BoosterInvite />}
        <Divider plain>或者填对方的手机号</Divider>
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
