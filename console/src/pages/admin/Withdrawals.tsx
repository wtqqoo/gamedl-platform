import { useCallback, useEffect, useMemo, useState } from 'react'
import { useSearchParams } from 'react-router'
import { Alert, App, Button, Card, Flex, Form, Input, Modal, Space, Table, Tabs, Tag, Typography } from 'antd'
import { adminApi, type Tenant, type Withdrawal } from '../../api'
import { errMsg, fullTime, yuan } from '../../format'
import { LoadMore, usePaged } from '../../usePaged'

// 自动打款都是从平台的支付宝余额转出：转到支付宝账户或个人银行卡
function payoutText(channels: string[]) {
  const names = [channels.includes('alipay') && '支付宝', channels.includes('bank') && '银行卡'].filter(Boolean)
  if (!names.length) return ''
  return `收款方式是${names.join('或')}的可以自动打款，从平台的支付宝余额直接转到对方账户${channels.includes('bank') ? '（银行卡只支持个人卡）' : ''}。`
}

const channelName = (c: string) => (c === 'alipay' ? '支付宝' : '银行卡')

// 第一次提现、换了收款账户时提醒：店主账号被盗后，对方通常会把钱提到自己的账户
function PayeeHint({ w }: { w: Withdrawal }) {
  if (w.payee_hint === 'first') return <Tag color="blue">第一次提现</Tag>
  if (w.payee_hint !== 'changed' || !w.prev_payee) return null
  const p = w.prev_payee
  return (
    <Typography.Text type="warning">
      <Tag color="orange">换了收款账户</Tag>
      上次打到 {channelName(p.channel)} {p.name} {p.account}
    </Typography.Text>
  )
}

function hintAdvice(w: Withdrawal) {
  if (w.payee_hint === 'changed') return '收款账户和上一笔已打款的不一样。如果店主账号被盗，对方通常会改成自己的账户，建议先打电话和店主确认再打款。'
  if (w.payee_hint === 'first') return '这个商家第一次提现，请核对收款人姓名和营业执照或店主实名是否一致。'
  return ''
}

export default function Withdrawals() {
  const { message } = App.useApp()
  const [params] = useSearchParams()
  const [status, setStatus] = useState<Withdrawal['status']>(() => (params.get('status') === 'paying' ? 'paying' : 'pending'))
  const [tenants, setTenants] = useState<Tenant[]>([])
  const [payoutChannels, setPayoutChannels] = useState<string[]>([])
  const [acting, setActing] = useState<{ w: Withdrawal; kind: 'approve' | 'reject' | 'payout' } | null>(null)
  const [busy, setBusy] = useState(false)
  const [form] = Form.useForm()

  const fetchPage = useCallback(
    async (before?: number) => {
      const w = await adminApi.withdrawals(status, before)
      setPayoutChannels(w.payoutChannels)
      return w
    },
    [status],
  )
  const list = usePaged(fetchPage)
  const load = list.reload
  useEffect(() => {
    adminApi
      .tenants()
      .then((t) => setTenants(t.items))
      .catch((e) => message.error(errMsg(e)))
  }, [message])

  const tenantName = useMemo(() => Object.fromEntries(tenants.map((t) => [t.id, t.name])), [tenants])

  useEffect(() => {
    if (acting) form.resetFields()
  }, [acting, form])

  const ok = async () => {
    if (!acting) return
    const v = await form.validateFields()
    setBusy(true)
    try {
      if (acting.kind === 'payout') {
        const w = await adminApi.payout(acting.w.id, v.note || '')
        if (w.status === 'paid') message.success('已到账')
        else if (w.status === 'paying') message.info('支付宝处理中，结果出来后自动更新，可以在打款中查看')
        else message.error(`支付宝没有打款：${w.payout_error}`, 6)
      } else if (acting.kind === 'approve') {
        await adminApi.approve(acting.w.id, v.external_ref, v.note || '')
        message.success('已确认打款')
      } else {
        await adminApi.reject(acting.w.id, v.note)
        message.success('已驳回，钱退回商家可提现余额')
      }
      setActing(null)
      load()
    } catch (e) {
      message.error(errMsg(e))
    } finally {
      setBusy(false)
    }
  }

  return (
    <Card title="提现审核">
      <Typography.Paragraph type="secondary">
        {payoutText(payoutChannels)}
        也可以人工转账：先按收款信息转账，再填转账流水号确认。信息有误就驳回，钱退回商家的可提现余额。
      </Typography.Paragraph>
      <Tabs
        activeKey={status}
        onChange={(k) => setStatus(k as Withdrawal['status'])}
        items={[
          { key: 'pending', label: '待处理' },
          { key: 'paying', label: '打款中' },
          { key: 'paid', label: '已打款' },
          { key: 'rejected', label: '已驳回' },
        ]}
      />
      <Table
        rowKey="id"
        loading={list.loading}
        dataSource={list.items}
        pagination={false}
        columns={[
          { title: '申请时间', render: (_, w) => <span style={{ whiteSpace: 'nowrap' }}>{fullTime(w.created_at)}</span> },
          { title: '商家', render: (_, w) => tenantName[w.tenant_id] || `#${w.tenant_id}` },
          {
            title: '金额',
            align: 'right',
            render: (_, w) => (
              <Typography.Text strong className="num" style={{ whiteSpace: 'nowrap' }}>
                {yuan(w.amount_cents)}
              </Typography.Text>
            ),
          },
          {
            title: '收款',
            render: (_, w) => (
              <Flex vertical style={{ maxWidth: 360 }}>
                <span>
                  {channelName(w.payee_channel)} {w.payee_name}
                </span>
                <Typography.Text copyable className="num">
                  {w.payee_account}
                </Typography.Text>
                {w.note && <Typography.Text type="secondary">{w.note}</Typography.Text>}
                {(w.status === 'pending' || w.status === 'paying') && <PayeeHint w={w} />}
                {w.status === 'pending' && w.payout_error && <Typography.Text type="danger">上次自动打款失败：{w.payout_error}</Typography.Text>}
              </Flex>
            ),
          },
          ...(status === 'pending'
            ? [
                {
                  title: '操作',
                  render: (_: unknown, w: Withdrawal) => (
                    <Space wrap>
                      {payoutChannels.includes(w.payee_channel) && (
                        <Button type="primary" size="small" onClick={() => setActing({ w, kind: 'payout' })}>
                          支付宝自动打款
                        </Button>
                      )}
                      <Button
                        type={payoutChannels.includes(w.payee_channel) ? 'default' : 'primary'}
                        size="small"
                        onClick={() => setActing({ w, kind: 'approve' })}
                      >
                        人工已打款
                      </Button>
                      <Button size="small" danger onClick={() => setActing({ w, kind: 'reject' })}>
                        驳回
                      </Button>
                    </Space>
                  ),
                },
              ]
            : status === 'paying'
              ? [
                  {
                    title: '打款单号',
                    render: (_: unknown, w: Withdrawal) => (
                      <Typography.Text copyable className="num">
                        {w.payout_no}
                      </Typography.Text>
                    ),
                  },
                  { title: '说明', render: () => <Typography.Text type="secondary">等支付宝结果，每分钟自动查询一次</Typography.Text> },
                ]
              : [
                  { title: '处理时间', render: (_: unknown, w: Withdrawal) => fullTime(w.reviewed_at) },
                  { title: '流水号或说明', render: (_: unknown, w: Withdrawal) => [w.external_ref, w.review_note].filter(Boolean).join('，') },
                ]),
        ]}
      />
      <LoadMore list={list} />
      <Modal
        title={{ approve: '确认人工已打款', reject: '驳回提现', payout: '支付宝自动打款' }[acting?.kind || 'approve']}
        open={!!acting}
        onCancel={() => setActing(null)}
        onOk={ok}
        okButtonProps={{ loading: busy, danger: acting?.kind === 'reject' }}
        okText={acting?.kind === 'payout' ? '确认打款' : '确定'}
      >
        {acting && (
          <Form form={form} layout="vertical" requiredMark={false}>
            <Typography.Paragraph>
              {tenantName[acting.w.tenant_id]} 提现 {yuan(acting.w.amount_cents)}，收款 {acting.w.payee_channel === 'alipay' ? '支付宝' : '银行卡'}{' '}
              {acting.w.payee_name} {acting.w.payee_account}
            </Typography.Paragraph>
            {acting.kind !== 'reject' && hintAdvice(acting.w) && (
              <Alert
                type={acting.w.payee_hint === 'changed' ? 'error' : 'info'}
                showIcon
                style={{ marginBottom: 16 }}
                title={hintAdvice(acting.w)}
                description={acting.w.prev_payee && `上次打到：${channelName(acting.w.prev_payee.channel)} ${acting.w.prev_payee.name} ${acting.w.prev_payee.account}`}
              />
            )}
            {acting.kind === 'payout' && (
              <Alert
                type="warning"
                showIcon
                style={{ marginBottom: 16 }}
                title={
                  acting.w.payee_channel === 'bank'
                    ? '确认后立即从平台支付宝余额转到这张银行卡，到账后不能撤回。只支持个人银行卡，户名和卡号对不上会退回待处理。'
                    : '确认后立即从平台支付宝余额转出，到账后不能撤回。支付宝会核对收款人姓名，对不上会退回待处理。'
                }
              />
            )}
            {acting.kind === 'approve' && (
              <Form.Item name="external_ref" label="转账流水号" rules={[{ required: true, message: '请填写转账流水号' }]}>
                <Input maxLength={64} />
              </Form.Item>
            )}
            <Form.Item
              name="note"
              label={acting.kind === 'reject' ? '驳回理由（商家能看到）' : '备注'}
              rules={acting.kind === 'reject' ? [{ required: true, message: '请填写驳回理由' }] : []}
            >
              <Input.TextArea rows={2} maxLength={200} />
            </Form.Item>
          </Form>
        )}
      </Modal>
    </Card>
  )
}
