import { useCallback, useEffect, useMemo, useState } from 'react'
import { App, Button, Card, Flex, Form, Input, Modal, Space, Table, Tabs, Typography } from 'antd'
import { adminApi, type Tenant, type Withdrawal } from '../../api'
import { errMsg, fullTime, yuan } from '../../format'

export default function Withdrawals() {
  const { message } = App.useApp()
  const [status, setStatus] = useState<Withdrawal['status']>('pending')
  const [list, setList] = useState<Withdrawal[]>([])
  const [tenants, setTenants] = useState<Tenant[]>([])
  const [loading, setLoading] = useState(true)
  const [acting, setActing] = useState<{ w: Withdrawal; kind: 'approve' | 'reject' } | null>(null)
  const [busy, setBusy] = useState(false)
  const [form] = Form.useForm()

  const load = useCallback(async () => {
    setLoading(true)
    try {
      const [w, t] = await Promise.all([adminApi.withdrawals(status), adminApi.tenants()])
      setList(w)
      setTenants(t.items)
    } catch (e) {
      message.error(errMsg(e))
    } finally {
      setLoading(false)
    }
  }, [status, message])
  useEffect(() => {
    load()
  }, [load])

  const tenantName = useMemo(() => Object.fromEntries(tenants.map((t) => [t.id, t.name])), [tenants])

  useEffect(() => {
    if (acting) form.resetFields()
  }, [acting, form])

  const ok = async () => {
    if (!acting) return
    const v = await form.validateFields()
    setBusy(true)
    try {
      if (acting.kind === 'approve') await adminApi.approve(acting.w.id, v.external_ref, v.note || '')
      else await adminApi.reject(acting.w.id, v.note)
      message.success(acting.kind === 'approve' ? '已确认打款' : '已驳回，钱退回商家可提现余额')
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
      <Typography.Paragraph type="secondary">一期由平台财务人工转账：先按收款信息转账，再在这里填转账流水号确认；信息有误就驳回，钱退回商家的可提现余额。</Typography.Paragraph>
      <Tabs
        activeKey={status}
        onChange={(k) => setStatus(k as Withdrawal['status'])}
        items={[
          { key: 'pending', label: '待处理' },
          { key: 'paid', label: '已打款' },
          { key: 'rejected', label: '已驳回' },
        ]}
      />
      <Table
        rowKey="id"
        loading={loading}
        dataSource={list}
        pagination={false}
        columns={[
          { title: '申请时间', render: (_, w) => fullTime(w.created_at) },
          { title: '商家', render: (_, w) => tenantName[w.tenant_id] || `#${w.tenant_id}` },
          { title: '金额', align: 'right', render: (_, w) => <Typography.Text strong className="num">{yuan(w.amount_cents)}</Typography.Text> },
          {
            title: '收款',
            render: (_, w) => (
              <Flex vertical>
                <span>
                  {w.payee_channel === 'alipay' ? '支付宝' : '银行卡'} {w.payee_name}
                </span>
                <Typography.Text copyable className="num">
                  {w.payee_account}
                </Typography.Text>
                {w.note && <Typography.Text type="secondary">{w.note}</Typography.Text>}
              </Flex>
            ),
          },
          ...(status === 'pending'
            ? [
                {
                  title: '操作',
                  render: (_: unknown, w: Withdrawal) => (
                    <Space>
                      <Button type="primary" size="small" onClick={() => setActing({ w, kind: 'approve' })}>
                        确认已打款
                      </Button>
                      <Button size="small" danger onClick={() => setActing({ w, kind: 'reject' })}>
                        驳回
                      </Button>
                    </Space>
                  ),
                },
              ]
            : [
                { title: '处理时间', render: (_: unknown, w: Withdrawal) => fullTime(w.reviewed_at) },
                { title: '流水号或说明', render: (_: unknown, w: Withdrawal) => [w.external_ref, w.review_note].filter(Boolean).join('，') },
              ]),
        ]}
      />
      <Modal
        title={acting?.kind === 'approve' ? '确认已打款' : '驳回提现'}
        open={!!acting}
        onCancel={() => setActing(null)}
        onOk={ok}
        okButtonProps={{ loading: busy, danger: acting?.kind === 'reject' }}
      >
        {acting && (
          <Form form={form} layout="vertical" requiredMark={false}>
            <Typography.Paragraph>
              {tenantName[acting.w.tenant_id]} 提现 {yuan(acting.w.amount_cents)}，收款 {acting.w.payee_channel === 'alipay' ? '支付宝' : '银行卡'} {acting.w.payee_name} {acting.w.payee_account}
            </Typography.Paragraph>
            {acting.kind === 'approve' && (
              <Form.Item name="external_ref" label="转账流水号" rules={[{ required: true, message: '请填写转账流水号' }]}>
                <Input maxLength={64} />
              </Form.Item>
            )}
            <Form.Item name="note" label={acting.kind === 'approve' ? '备注' : '驳回理由（商家能看到）'} rules={acting.kind === 'reject' ? [{ required: true, message: '请填写驳回理由' }] : []}>
              <Input.TextArea rows={2} maxLength={200} />
            </Form.Item>
          </Form>
        )}
      </Modal>
    </Card>
  )
}
