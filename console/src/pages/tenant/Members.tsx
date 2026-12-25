import { useCallback, useEffect, useState } from 'react'
import { App, Button, Card, Form, Input, Modal, Popconfirm, Select, Space, Table, Tag, Typography } from 'antd'
import { PlusOutlined } from '@ant-design/icons'
import { useTenant } from '../../layouts/TenantLayout'
import type { Member, Role } from '../../api'
import { ROLE, errMsg, fullTime } from '../../format'
import { useSession } from '../../session'
import BlockedBuyers from '../../components/BlockedBuyers'

const ROLE_DESC: Record<Role, string> = {
  owner: '店主：全部权限，包括成员管理和提现',
  admin: '管理员：管理店铺、商品、打手和订单，查看钱包',
  staff: '客服：只能查看',
}

export default function Members() {
  const { api, can } = useTenant()
  const { user } = useSession()
  const { message } = App.useApp()
  const [list, setList] = useState<Member[]>([])
  const [loading, setLoading] = useState(true)
  const [editing, setEditing] = useState<{ phone?: string; role: Role } | null>(null)
  const [busy, setBusy] = useState(false)
  const [form] = Form.useForm()

  const load = useCallback(async () => {
    setLoading(true)
    try {
      setList(await api.members())
    } catch (e) {
      message.error(errMsg(e))
    } finally {
      setLoading(false)
    }
  }, [api, message])
  useEffect(() => {
    load()
  }, [load])

  useEffect(() => {
    if (editing) form.setFieldsValue(editing)
  }, [editing, form])

  const save = async () => {
    const v = await form.validateFields()
    setBusy(true)
    try {
      await api.putMember(v.phone, v.role)
      message.success('已保存')
      setEditing(null)
      load()
    } catch (e) {
      message.error(errMsg(e))
    } finally {
      setBusy(false)
    }
  }

  const remove = async (m: Member) => {
    try {
      await api.removeMember(m.user_id)
      load()
    } catch (e) {
      message.error(errMsg(e))
    }
  }

  return (
    <Space orientation="vertical" size={16} style={{ display: 'flex' }}>
      <Card
        title="成员"
        extra={
          can('owner') && (
            <Button type="primary" icon={<PlusOutlined />} onClick={() => setEditing({ role: 'staff' })}>
              添加成员
            </Button>
          )
        }
      >
        <Typography.Paragraph type="secondary">店主可以添加成员和调整角色。{ROLE_DESC.admin}；{ROLE_DESC.staff}。</Typography.Paragraph>
        <Table
          rowKey="user_id"
          loading={loading}
          dataSource={list}
          pagination={false}
          columns={[
            { title: '名字', render: (_, m) => m.display_name || '未设置' },
            { title: '手机号', dataIndex: 'phone' },
            { title: '角色', render: (_, m) => <Tag color={m.role === 'owner' ? 'gold' : m.role === 'admin' ? 'blue' : 'default'}>{ROLE[m.role]}</Tag> },
            { title: '加入时间', render: (_, m) => fullTime(m.created_at) },
            {
              title: '操作',
              render: (_, m) =>
                can('owner') &&
                m.user_id !== user?.id && (
                  <Space size={4}>
                    <Button type="link" size="small" onClick={() => setEditing({ phone: m.phone, role: m.role })}>
                      改角色
                    </Button>
                    <Popconfirm title={`移除 ${m.display_name || m.phone}？`} onConfirm={() => remove(m)}>
                      <Button type="link" size="small" danger>
                        移除
                      </Button>
                    </Popconfirm>
                  </Space>
                ),
            },
          ]}
        />
        <Modal title={editing?.phone ? '修改角色' : '添加成员'} open={!!editing} onCancel={() => setEditing(null)} onOk={save} okButtonProps={{ loading: busy }}>
          <Form form={form} layout="vertical" requiredMark={false}>
            <Form.Item name="phone" label="手机号" extra="对方需要先注册" rules={[{ required: true, pattern: /^1\d{10}$/, message: '请输入正确的手机号' }]}>
              <Input maxLength={11} disabled={!!editing?.phone} />
            </Form.Item>
            <Form.Item name="role" label="角色">
              <Select options={(['admin', 'staff', 'owner'] as Role[]).map((r) => ({ value: r, label: ROLE_DESC[r] }))} />
            </Form.Item>
          </Form>
        </Modal>
      </Card>
      {can('admin') && <BlockedBuyers />}
    </Space>
  )
}
