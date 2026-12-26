import { useState } from 'react'
import { App, Button, Form, Input, Modal, Typography } from 'antd'
import { errMsg } from '../format'

// 租号归还后，商家登录改了密码，在这里把新密码存回平台：账号和备注不变，下一位租客看到的就是新密码。
export default function RentalPassword({ itemId, save }: { itemId: number; save: (itemId: number, password: string) => Promise<unknown> }) {
  const { message } = App.useApp()
  const [open, setOpen] = useState(false)
  const [busy, setBusy] = useState(false)
  const [form] = Form.useForm<{ password: string }>()

  const ok = async () => {
    const v = await form.validateFields().catch(() => null)
    if (!v) return
    setBusy(true)
    try {
      await save(itemId, v.password)
      message.success('新密码已保存，下一位租客会看到新密码')
      setOpen(false)
      form.resetFields()
    } catch (e) {
      message.error(errMsg(e))
    } finally {
      setBusy(false)
    }
  }

  return (
    <>
      <Button size="small" onClick={() => setOpen(true)}>
        保存新密码
      </Button>
      <Modal title="保存改过的密码" open={open} onCancel={() => setOpen(false)} onOk={ok} okText="保存" okButtonProps={{ loading: busy }} destroyOnHidden>
        <Typography.Paragraph type="secondary">
          登录游戏改了密码后，把新密码填在这里。账号和备注不变，下一位租客付款后看到的就是新密码；不填的话他拿到的还是旧密码，会登不上。
        </Typography.Paragraph>
        <Form form={form} layout="vertical" requiredMark={false}>
          <Form.Item name="password" label="新密码" rules={[{ required: true, whitespace: true, message: '请填写新密码' }, { max: 128 }]}>
            <Input.Password autoComplete="new-password" maxLength={128} />
          </Form.Item>
        </Form>
      </Modal>
    </>
  )
}
