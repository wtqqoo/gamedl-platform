import { useCallback, useState } from 'react'
import { App, Button, Card, Flex, Form, Input, Modal, Table, Tag, Typography } from 'antd'
import { adminApi, type AdminUser } from '../../api'
import { errMsg, fullTime } from '../../format'
import { LoadMore, usePaged } from '../../usePaged'

// 用户：按手机号或昵称找人，看 Ta 在哪些商家有身份、下过多少单。违规的账号可以停用：
// 马上退出所有设备、不能再登录；原因记在操作日志里。之后可以恢复。平台管理员账号不能在这里停用。
export default function AdminUsers() {
  const { message, modal } = App.useApp()
  const [q, setQ] = useState('')
  const fetchPage = useCallback((before?: number) => adminApi.users(q, before), [q])
  const list = usePaged(fetchPage)
  const [disabling, setDisabling] = useState<AdminUser | null>(null)

  const enable = (u: AdminUser) =>
    modal.confirm({
      title: `恢复 ${u.display_name || u.phone}？`,
      content: '恢复后 Ta 可以重新登录。',
      okText: '恢复',
      onOk: async () => {
        try {
          await adminApi.enableUser(u.id)
          message.success('已恢复')
          list.reload()
        } catch (e) {
          message.error(errMsg(e))
        }
      },
    })

  return (
    <Card title="用户" extra={<Input.Search placeholder="手机号或昵称" allowClear style={{ width: 220 }} onSearch={(v) => setQ(v.trim())} />}>
      <Table
        rowKey="id"
        loading={list.loading}
        dataSource={list.items}
        pagination={false}
        columns={[
          {
            title: '用户',
            render: (_, u) => (
              <Flex vertical>
                <span>{u.display_name || `用户 ${u.id}`}</span>
                <Typography.Text type="secondary" className="num" style={{ fontSize: 12 }}>
                  {u.phone}
                </Typography.Text>
              </Flex>
            ),
          },
          {
            title: '身份',
            render: (_, u) => (
              <Flex wrap gap={4}>
                {u.role === 'platform_admin' && <Tag color="blue">平台管理员</Tag>}
                {u.members.map((m) => (
                  <Tag key={m}>{m}</Tag>
                ))}
                {u.boosters.map((b) => (
                  <Tag key={b} color="purple">
                    打手 · {b}
                  </Tag>
                ))}
                {u.role !== 'platform_admin' && !u.members.length && !u.boosters.length && <Typography.Text type="secondary">买家</Typography.Text>}
              </Flex>
            ),
          },
          { title: '下单数', align: 'right', render: (_, u) => <span className="num">{u.orders}</span> },
          { title: '注册时间', render: (_, u) => fullTime(u.created_at) },
          {
            title: '状态',
            render: (_, u) => (u.deleted ? <Tag>已注销</Tag> : u.disabled ? <Tag color="red">已停用</Tag> : <Tag color="green">正常</Tag>),
          },
          {
            title: '操作',
            render: (_, u) =>
              u.deleted || u.role === 'platform_admin' ? null : u.disabled ? (
                <Button type="link" size="small" onClick={() => enable(u)}>
                  恢复
                </Button>
              ) : (
                <Button type="link" size="small" danger onClick={() => setDisabling(u)}>
                  停用
                </Button>
              ),
          },
        ]}
      />
      <LoadMore list={list} />
      <DisableModal
        user={disabling}
        onClose={() => setDisabling(null)}
        onDone={() => {
          setDisabling(null)
          list.reload()
        }}
      />
    </Card>
  )
}

function DisableModal({ user, onClose, onDone }: { user: AdminUser | null; onClose: () => void; onDone: () => void }) {
  const { message } = App.useApp()
  const [form] = Form.useForm<{ reason: string }>()
  const [busy, setBusy] = useState(false)
  const submit = async () => {
    const { reason } = await form.validateFields()
    setBusy(true)
    try {
      await adminApi.disableUser(user!.id, reason)
      message.success('已停用')
      form.resetFields()
      onDone()
    } catch (e) {
      message.error(errMsg(e))
    } finally {
      setBusy(false)
    }
  }
  const shop = !!user && (user.members.length > 0 || user.boosters.length > 0)
  return (
    <Modal
      title={user ? `停用 ${user.display_name || user.phone}` : ''}
      open={!!user}
      onCancel={onClose}
      onOk={submit}
      okText="停用"
      okButtonProps={{ danger: true, loading: busy }}
      destroyOnHidden
    >
      <Typography.Paragraph type="secondary">
        停用后 Ta 马上退出所有设备，不能再登录。已经下的订单不受影响，照常处理。
        {shop && '这个账号是商家成员或打手，停用后也进不了商家后台和打手工作台；只想停掉整个商家，请到“商家”里暂停。'}
      </Typography.Paragraph>
      <Form form={form} layout="vertical" requiredMark={false}>
        <Form.Item name="reason" label="停用原因（记在操作日志里）" rules={[{ required: true, min: 2, message: '请写明停用原因' }]}>
          <Input.TextArea rows={3} maxLength={200} showCount placeholder="例如：多次恶意申诉，骗取退款" />
        </Form.Item>
      </Form>
    </Modal>
  )
}
