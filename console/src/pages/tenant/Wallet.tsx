import { useCallback, useEffect, useState } from 'react'
import { App, Button, Card, Col, Flex, Form, Input, InputNumber, Modal, Radio, Row, Statistic, Table, Tabs, Tag, Typography } from 'antd'
import { useTenant } from '../../layouts/TenantLayout'
import { api as rootApi, type Wallet } from '../../api'
import ExportButton from '../../components/ExportButton'
import { BUCKET, LEDGER_KIND, errMsg, fullTime, yuan } from '../../format'
import { LoadMore, usePaged } from '../../usePaged'

const MIN_WITHDRAW = 100

const W_STATUS = {
  pending: { text: '审核中', color: 'processing' },
  paying: { text: '打款中', color: 'processing' },
  paid: { text: '已到账', color: 'success' },
  rejected: { text: '已驳回', color: 'red' },
}

export default function WalletPage() {
  const { api, can, commissionBps } = useTenant()
  const { message } = App.useApp()
  const [wallet, setWallet] = useState<Wallet | null>(null)
  const [loading, setLoading] = useState(true)
  const entries = usePaged(api.entries)
  const withdrawals = usePaged(api.withdrawals)
  const [open, setOpen] = useState(false)
  const [busy, setBusy] = useState(false)
  const [form] = Form.useForm()
  // 提现要用发到店主本人手机的验证码确认
  const [count, setCount] = useState(0)
  const [codePhone, setCodePhone] = useState('')
  const [sending, setSending] = useState(false)

  useEffect(() => {
    if (!count) return
    const t = setTimeout(() => setCount(count - 1), 1000)
    return () => clearTimeout(t)
  }, [count])

  const sendCode = async () => {
    setSending(true)
    try {
      const r = await rootApi.sendVerify()
      setCodePhone(r.phone)
      setCount(60)
      message.success(`验证码已发到 ${r.phone}`)
    } catch (e) {
      message.error(errMsg(e))
    } finally {
      setSending(false)
    }
  }

  const load = useCallback(async () => {
    setLoading(true)
    try {
      setWallet(await api.wallet())
    } catch (e) {
      message.error(errMsg(e))
    } finally {
      setLoading(false)
    }
  }, [api, message])
  useEffect(() => {
    load()
  }, [load])

  const available = wallet?.available_cents || 0

  const submit = async () => {
    const v = await form.validateFields()
    setBusy(true)
    try {
      await api.withdraw({
        amount_cents: Math.round(v.amount * 100),
        payee_channel: v.channel,
        payee_name: v.name,
        payee_account: v.account,
        note: v.note,
        sms_code: v.sms_code,
      })
      message.success('提现申请已提交，平台审核后转账')
      setOpen(false)
      form.resetFields()
      load()
      entries.reload()
      withdrawals.reload()
    } catch (e) {
      message.error(errMsg(e))
    } finally {
      setBusy(false)
    }
  }

  return (
    <>
      <Row gutter={[16, 16]} style={{ marginBottom: 16 }}>
        <Col xs={24} sm={8}>
          <Card loading={loading}>
            <Statistic title="可提现" value={available / 100} precision={2} prefix="¥" />
            <Button type="primary" style={{ marginTop: 16 }} disabled={!can('owner') || available < MIN_WITHDRAW * 100} onClick={() => setOpen(true)}>
              申请提现
            </Button>
            {!can('owner') && <Typography.Text type="secondary"> 只有店主可以提现</Typography.Text>}
          </Card>
        </Col>
        <Col xs={24} sm={8}>
          <Card loading={loading}>
            <Statistic title="冻结中" value={(wallet?.pending_cents || 0) / 100} precision={2} prefix="¥" />
            <Typography.Paragraph type="secondary" style={{ marginTop: 16, marginBottom: 0 }}>
              买家已付款、订单还没完成的钱。订单完成后扣除 {commissionBps / 100}% 抽佣转入可提现。
            </Typography.Paragraph>
          </Card>
        </Col>
        <Col xs={24} sm={8}>
          <Card loading={loading}>
            <Statistic title="提现中" value={(wallet?.withdrawing_cents || 0) / 100} precision={2} prefix="¥" />
            <Typography.Paragraph type="secondary" style={{ marginTop: 16, marginBottom: 0 }}>
              已申请、等平台转账的钱。单笔最低 {MIN_WITHDRAW} 元。
            </Typography.Paragraph>
          </Card>
        </Col>
      </Row>
      <Card>
        <Tabs
          tabBarExtraContent={<ExportButton onExport={api.exportBook} />}
          items={[
            {
              key: 'entries',
              label: '资金流水',
              children: (
                <>
                  <Table
                    rowKey="id"
                    size="middle"
                    loading={entries.loading}
                    dataSource={entries.items}
                    pagination={false}
                    columns={[
                      { title: '时间', render: (_, e) => fullTime(e.created_at) },
                      { title: '类型', render: (_, e) => LEDGER_KIND[e.kind] || e.kind },
                      { title: '账户', render: (_, e) => BUCKET[e.bucket] || e.bucket },
                      {
                        title: '金额',
                        align: 'right',
                        render: (_, e) => (
                          <span className="num" style={{ color: e.delta_cents > 0 ? '#389e0d' : undefined }}>
                            {e.delta_cents > 0 ? '+' : '-'}
                            {yuan(Math.abs(e.delta_cents))}
                          </span>
                        ),
                      },
                      { title: '余额', align: 'right', render: (_, e) => <span className="num">{yuan(e.balance_after)}</span> },
                      { title: '说明', dataIndex: 'memo' },
                    ]}
                  />
                  <LoadMore list={entries} />
                </>
              ),
            },
            {
              key: 'withdrawals',
              label: '提现记录',
              children: (
                <>
                  <Table
                    rowKey="id"
                    size="middle"
                    loading={withdrawals.loading}
                    dataSource={withdrawals.items}
                    pagination={false}
                    columns={[
                      { title: '申请时间', render: (_, w) => fullTime(w.created_at) },
                      { title: '金额', align: 'right', render: (_, w) => <span className="num">{yuan(w.amount_cents)}</span> },
                      { title: '收款', render: (_, w) => `${w.payee_channel === 'alipay' ? '支付宝' : '银行卡'} ${w.payee_name} ${w.payee_account}` },
                      { title: '状态', render: (_, w) => <Tag color={W_STATUS[w.status].color}>{W_STATUS[w.status].text}</Tag> },
                      { title: '平台备注', render: (_, w) => w.review_note || w.external_ref },
                    ]}
                  />
                  <LoadMore list={withdrawals} />
                </>
              ),
            },
          ]}
        />
      </Card>
      <Modal title="申请提现" open={open} onCancel={() => setOpen(false)} onOk={submit} okButtonProps={{ loading: busy }} okText="提交申请">
        <Form form={form} layout="vertical" requiredMark={false} initialValues={{ channel: 'alipay' }}>
          <Form.Item
            name="amount"
            label={`金额（可提现 ${yuan(available)}）`}
            rules={[
              { required: true, message: '请填写金额' },
              { type: 'number', min: MIN_WITHDRAW, max: available / 100, message: `金额在 ${MIN_WITHDRAW} 到 ${available / 100} 元之间` },
            ]}
          >
            <InputNumber style={{ width: '100%' }} precision={2} prefix="¥" />
          </Form.Item>
          <Form.Item name="channel" label="收款方式">
            <Radio.Group
              options={[
                { value: 'alipay', label: '支付宝' },
                { value: 'bank', label: '银行卡' },
              ]}
            />
          </Form.Item>
          <Form.Item name="name" label="收款人姓名" rules={[{ required: true, message: '请填写收款人姓名' }]}>
            <Input maxLength={30} />
          </Form.Item>
          <Form.Item name="account" label="收款账号" rules={[{ required: true, message: '请填写收款账号' }]}>
            <Input maxLength={60} placeholder="支付宝账号或银行卡号" />
          </Form.Item>
          <Form.Item name="note" label="备注">
            <Input maxLength={100} placeholder="选填，例如开户行" />
          </Form.Item>
          <Form.Item label="短信验证码" required extra={codePhone ? `验证码已发到 ${codePhone}，5 分钟内有效` : '为了资金安全，验证码发到你登录账号绑定的手机'}>
            <Flex gap={8}>
              <Form.Item name="sms_code" noStyle rules={[{ required: true, message: '请输入验证码' }]}>
                <Input maxLength={6} placeholder="6 位验证码" aria-label="短信验证码" />
              </Form.Item>
              <Button onClick={sendCode} loading={sending} disabled={count > 0} style={{ width: 128, flex: 'none' }}>
                {count ? `${count} 秒后重发` : '获取验证码'}
              </Button>
            </Flex>
          </Form.Item>
        </Form>
      </Modal>
    </>
  )
}
