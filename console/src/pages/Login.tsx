import { useEffect, useState } from 'react'
import { Navigate, useSearchParams } from 'react-router'
import { App, Button, Flex, Form, Input, Modal, Segmented, Typography } from 'antd'
import { api, type SecondFactor } from '../api'
import { ApiError, setTokens } from '../api/client'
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
  // 发短信前的图形验证码
  const [cap, setCap] = useState<{ id: string; image: string } | null>(null)
  const [capOpen, setCapOpen] = useState(false)
  const [capAnswer, setCapAnswer] = useState('')
  const [sending, setSending] = useState(false)
  // 平台管理员：密码对了以后的第二步短信验证
  const [mfa, setMfa] = useState<SecondFactor | null>(null)
  const [mfaCode, setMfaCode] = useState('')

  useEffect(() => {
    if (!count) return
    const t = setTimeout(() => setCount(count - 1), 1000)
    return () => clearTimeout(t)
  }, [count])

  if (loggedIn) return <Navigate to={params.get('redirect') || '/'} replace />

  const loadCaptcha = async () => {
    setCapAnswer('')
    try {
      setCap(await api.captcha())
    } catch (e) {
      message.error(errMsg(e))
    }
  }

  const send = () => {
    const phone = form.getFieldValue('phone')
    if (!/^1\d{10}$/.test(phone || '')) return message.warning('请输入正确的手机号')
    setCap(null)
    setCapOpen(true)
    loadCaptcha()
  }

  const confirmCaptcha = async () => {
    if (!cap || capAnswer.length !== 4) return
    setSending(true)
    try {
      await api.sendCode(form.getFieldValue('phone'), `${cap.id}:${capAnswer}`)
      setCapOpen(false)
      message.success('验证码已发送')
      setCount(60)
    } catch (e) {
      message.error(errMsg(e))
      loadCaptcha() // 答错就作废了，换一张
    } finally {
      setSending(false)
    }
  }

  const submit = async (v: { phone: string; password?: string; code?: string }) => {
    setBusy(true)
    try {
      if (mode === 'sms') {
        setTokens(await api.smsLogin(v.phone, v.code!))
        return
      }
      const r = await api.login(v.phone, v.password!)
      if ('mfa_token' in r) {
        setMfa(r)
        setMfaCode('')
        setCount(r.sent ? 60 : 0)
        return
      }
      setTokens(r)
    } catch (e) {
      message.error(errMsg(e))
    } finally {
      setBusy(false)
    }
  }

  const submitMfa = async () => {
    if (!mfa || mfaCode.length < 6) return
    setBusy(true)
    try {
      setTokens(await api.login2fa(mfa.mfa_token, mfaCode))
    } catch (e) {
      message.error(errMsg(e))
      // 过期了就回到输入密码
      if (e instanceof ApiError && e.status === 401) setMfa(null)
    } finally {
      setBusy(false)
    }
  }

  const resendMfa = async () => {
    if (!mfa) return
    try {
      await api.login2faResend(mfa.mfa_token)
      message.success('验证码已发送')
      setCount(60)
    } catch (e) {
      message.error(errMsg(e))
    }
  }

  const mfaStep = mfa && (
    <>
      <Typography.Title level={3}>手机验证</Typography.Title>
      <Typography.Paragraph type="secondary">平台管理员登录需要短信验证，验证码已发到 {mfa.phone}。</Typography.Paragraph>
      <Flex vertical gap={16}>
        <Flex gap={8}>
          <Input
            size="large"
            autoFocus
            placeholder="6 位验证码"
            maxLength={6}
            value={mfaCode}
            onChange={(e) => setMfaCode(e.target.value.replace(/\D/g, ''))}
            onPressEnter={submitMfa}
          />
          <Button size="large" onClick={resendMfa} disabled={count > 0} style={{ width: 128, flex: 'none' }}>
            {count ? `${count} 秒后重发` : '重新发送'}
          </Button>
        </Flex>
        <Button type="primary" size="large" block loading={busy} disabled={mfaCode.length < 6} onClick={submitMfa}>
          验证并登录
        </Button>
        <Button type="link" onClick={() => setMfa(null)}>
          返回重新输入密码
        </Button>
      </Flex>
    </>
  )

  return (
    <Flex style={{ minHeight: '100vh' }}>
      <Modal
        title="输入图中的数字"
        open={capOpen}
        width={400}
        okText="发送验证码"
        okButtonProps={{ disabled: capAnswer.length !== 4, loading: sending }}
        onOk={confirmCaptcha}
        onCancel={() => setCapOpen(false)}
        destroyOnHidden
      >
        <Typography.Paragraph type="secondary">防止有人冒用手机号刷短信。看不清可以点图片换一张。</Typography.Paragraph>
        <Flex gap={12} align="center">
          <div
            onClick={loadCaptcha}
            style={{ width: 120, height: 44, flex: 'none', cursor: 'pointer', borderRadius: 6, overflow: 'hidden', background: '#f5f5f5' }}
          >
            {cap && <img src={cap.image} alt="图形验证码" width={120} height={44} />}
          </div>
          <Input
            size="large"
            autoFocus
            placeholder="4 位数字"
            maxLength={4}
            value={capAnswer}
            onChange={(e) => setCapAnswer(e.target.value.replace(/\D/g, ''))}
            onPressEnter={confirmCaptcha}
          />
        </Flex>
      </Modal>
      <Flex className="login-hero" vertical justify="center" gap={16} style={{ flex: 1, padding: '0 8vw', background: '#001529', color: '#fff' }}>
        <Typography.Title level={2} style={{ color: '#fff', margin: 0 }}>
          商家后台
        </Typography.Title>
        <Typography.Text style={{ color: 'rgba(255,255,255,0.65)' }}>管理店铺、代练陪玩商品和订单，查看收入和提现</Typography.Text>
      </Flex>
      <Flex className="login-panel" align="center" justify="center" style={{ width: 480, background: '#fff' }}>
        <div style={{ width: 360, maxWidth: 'calc(100vw - 48px)' }}>
          {mfaStep || (
            <>
              <Typography.Text className="login-brand" type="secondary">
                商家后台
              </Typography.Text>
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
            </>
          )}
        </div>
      </Flex>
    </Flex>
  )
}
