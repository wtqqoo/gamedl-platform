import { useEffect, useState } from 'react'
import { Navigate, useSearchParams } from 'react-router'
import { App, Button, Flex, Form, Input, Segmented, Typography } from 'antd'
import { api } from '../api'
import { setTokens } from '../api/client'
import { useSession } from '../session'
import { errMsg } from '../format'

export default function Login() {
  const { loggedIn } = useSession()
  const [params] = useSearchParams()
  const { message } = App.useApp()
  const [mode, setMode] = useState<'password' | 'sms'>('password')
  const [busy, setBusy] = useState(false)
  const [count, setCount] = useState(0)
  const [form] = Form.useForm()

  useEffect(() => {
    if (!count) return
    const t = setTimeout(() => setCount(count - 1), 1000)
    return () => clearTimeout(t)
  }, [count])

  if (loggedIn) return <Navigate to={params.get('redirect') || '/'} replace />

  const send = async () => {
    const phone = form.getFieldValue('phone')
    if (!/^1\d{10}$/.test(phone || '')) return message.warning('请输入正确的手机号')
    try {
      await api.sendCode(phone)
      message.success('验证码已发送')
      setCount(60)
    } catch (e) {
      message.error(errMsg(e))
    }
  }

  const submit = async (v: { phone: string; password?: string; code?: string }) => {
    setBusy(true)
    try {
      setTokens(mode === 'password' ? await api.login(v.phone, v.password!) : await api.smsLogin(v.phone, v.code!))
    } catch (e) {
      message.error(errMsg(e))
    } finally {
      setBusy(false)
    }
  }

  return (
    <Flex style={{ minHeight: '100%' }}>
      <Flex vertical justify="center" gap={16} style={{ flex: 1, padding: '0 8vw', background: '#001529', color: '#fff' }}>
        <Typography.Title level={2} style={{ color: '#fff', margin: 0 }}>
          商家后台
        </Typography.Title>
        <Typography.Text style={{ color: 'rgba(255,255,255,0.65)' }}>管理店铺、代练商品和订单，查看收入和提现</Typography.Text>
      </Flex>
      <Flex align="center" justify="center" style={{ width: 480, background: '#fff' }}>
        <div style={{ width: 360 }}>
          <Typography.Title level={3}>登录</Typography.Title>
          <Segmented
            block
            value={mode}
            onChange={(v) => setMode(v as 'password' | 'sms')}
            options={[
              { label: '密码登录', value: 'password' },
              { label: '验证码登录', value: 'sms' },
            ]}
            style={{ marginBottom: 24 }}
          />
          <Form form={form} layout="vertical" size="large" onFinish={submit} requiredMark={false}>
            <Form.Item name="phone" label="手机号" rules={[{ required: true, pattern: /^1\d{10}$/, message: '请输入正确的手机号' }]}>
              <Input placeholder="手机号" maxLength={11} />
            </Form.Item>
            {mode === 'password' ? (
              <Form.Item name="password" label="密码" rules={[{ required: true, message: '请输入密码' }]}>
                <Input.Password placeholder="密码" />
              </Form.Item>
            ) : (
              <Form.Item label="验证码" required>
                <Flex gap={8}>
                  <Form.Item name="code" noStyle rules={[{ required: true, message: '请输入验证码' }]}>
                    <Input placeholder="验证码" maxLength={6} />
                  </Form.Item>
                  <Button onClick={send} disabled={count > 0} style={{ width: 128 }}>
                    {count ? `${count} 秒后重发` : '获取验证码'}
                  </Button>
                </Flex>
              </Form.Item>
            )}
            <Button type="primary" htmlType="submit" block loading={busy}>
              登录
            </Button>
          </Form>
        </div>
      </Flex>
    </Flex>
  )
}
