import { useState, type ReactNode } from 'react'
import { App, Dropdown, Form, Input, Modal, Typography } from 'antd'
import { api } from '../api'
import { clearTokens } from '../api/client'
import { useSession } from '../session'

// 顶栏右上角的账号菜单：修改密码、退出所有设备、退出登录。
export default function UserMenu({ children }: { children: ReactNode }) {
  const { modal } = App.useApp()
  const { logout } = useSession()
  const [pwOpen, setPwOpen] = useState(false)

  const onClick = ({ key }: { key: string }) => {
    if (key === 'password') setPwOpen(true)
    if (key === 'logout-all')
      modal.confirm({
        title: '退出所有设备',
        content: '所有登录这个账号的地方（包括这里和手机 App）都需要重新登录。电脑借给过别人或忘了退出时使用。',
        okText: '全部退出',
        okButtonProps: { danger: true },
        onOk: async () => {
          await api.logoutAll()
          clearTokens()
        },
      })
    if (key === 'logout') logout()
  }

  return (
    <>
      <Dropdown
        menu={{
          items: [
            { key: 'password', label: '修改密码' },
            { key: 'logout-all', label: '退出所有设备' },
            { type: 'divider' },
            { key: 'logout', label: '退出登录' },
          ],
          onClick,
        }}
      >
        {children}
      </Dropdown>
      <PasswordModal open={pwOpen} onClose={() => setPwOpen(false)} />
    </>
  )
}

function PasswordModal({ open, onClose }: { open: boolean; onClose: () => void }) {
  const { message } = App.useApp()
  const { user } = useSession()
  const [form] = Form.useForm<{ old: string; next: string; again: string }>()
  const [busy, setBusy] = useState(false)
  const hasPassword = user?.has_password !== false

  const submit = async () => {
    const v = await form.validateFields().catch(() => null)
    if (!v) return
    setBusy(true)
    try {
      await api.changePassword(v.old || '', v.next)
      message.success('密码已修改，请用新密码重新登录')
      // 后端已经让所有登录失效，这里直接回到登录页
      clearTokens()
    } catch (e) {
      message.error((e as Error).message)
    } finally {
      setBusy(false)
    }
  }

  return (
    <Modal
      title={hasPassword ? '修改密码' : '设置登录密码'}
      open={open}
      onCancel={onClose}
      onOk={submit}
      okText="保存"
      confirmLoading={busy}
      afterClose={() => form.resetFields()}
    >
      <Typography.Paragraph type="secondary">保存后所有设备（包括这里）都需要重新登录。</Typography.Paragraph>
      <Form form={form} layout="vertical" requiredMark={false}>
        {hasPassword && (
          <Form.Item name="old" label="原密码" rules={[{ required: true, message: '请输入原密码' }]}>
            <Input.Password autoComplete="current-password" />
          </Form.Item>
        )}
        <Form.Item name="next" label="新密码" rules={[{ required: true, message: '请输入新密码' }, { min: 8, message: '至少 8 位' }, { max: 64 }]}>
          <Input.Password autoComplete="new-password" />
        </Form.Item>
        <Form.Item
          name="again"
          label="再输一次"
          dependencies={['next']}
          rules={[
            { required: true, message: '请再输一次新密码' },
            ({ getFieldValue }) => ({
              validator: (_, v) => (!v || v === getFieldValue('next') ? Promise.resolve() : Promise.reject(new Error('两次输入不一样'))),
            }),
          ]}
        >
          <Input.Password autoComplete="new-password" />
        </Form.Item>
      </Form>
    </Modal>
  )
}
