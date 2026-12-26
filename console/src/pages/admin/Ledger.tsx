import { useCallback, useEffect, useState } from 'react'
import { Alert, App, Card, Col, Row, Statistic, Table } from 'antd'
import { adminApi, type LedgerEntry, type LedgerSummary, type Tenant } from '../../api'
import ExportButton from '../../components/ExportButton'
import { LEDGER_KIND, errMsg, fullTime, yuan } from '../../format'
import { LoadMore, usePaged } from '../../usePaged'

const BUCKET: Record<string, string> = { clearing: '平台收款', commission: '抽佣收入' }

// 复式记账里“平台收款”是负数科目（钱进来记负数），展示时取反，让进账为正、余额等于平台手上的钱
const sign = (e: LedgerEntry) => (e.bucket === 'clearing' ? -1 : 1)

export default function Ledger() {
  const { message } = App.useApp()
  const [sum, setSum] = useState<LedgerSummary | null>(null)
  const [loading, setLoading] = useState(true)
  const entries = usePaged(adminApi.entries)
  const [tenants, setTenants] = useState<Tenant[]>([])
  useEffect(() => {
    adminApi
      .tenants()
      .then((r) => setTenants(r.items))
      .catch(() => {})
  }, [])

  const load = useCallback(async () => {
    setLoading(true)
    try {
      setSum(await adminApi.summary())
    } catch (e) {
      message.error(errMsg(e))
    } finally {
      setLoading(false)
    }
  }, [message])
  useEffect(() => {
    load()
  }, [load])

  const stat = (title: string, cents?: number) => (
    <Col xs={12} md={8} xl={4}>
      <Card loading={loading}>
        <Statistic title={title} value={(cents || 0) / 100} precision={2} prefix="¥" />
      </Card>
    </Col>
  )

  return (
    <>
      {sum && (
        <Alert
          style={{ marginBottom: 16 }}
          type={sum.balanced ? 'success' : 'error'}
          showIcon
          title={sum.balanced ? '总账平衡：平台手上的钱等于商家冻结中、可提现、提现中与抽佣收入之和' : '总账不平衡，请立即排查资金流水'}
        />
      )}
      <Row gutter={[16, 16]} style={{ marginBottom: 16 }}>
        {stat('平台持有资金', sum?.held_cents)}
        {stat('商家冻结中', sum?.tenant_pending_cents)}
        {stat('商家可提现', sum?.tenant_available_cents)}
        {stat('商家提现中', sum?.tenant_withdrawing_cents)}
        {stat('抽佣收入', sum?.commission_cents)}
      </Row>
      <Card title="平台账户流水" extra={<ExportButton onExport={adminApi.exportBook} tenants={tenants} />}>
        <Table
          rowKey="id"
          loading={entries.loading}
          dataSource={entries.items}
          pagination={false}
          columns={[
            { title: '时间', render: (_, e) => fullTime(e.created_at) },
            { title: '账户', render: (_, e) => BUCKET[e.bucket] || e.bucket },
            { title: '类型', render: (_, e) => LEDGER_KIND[e.kind] || e.kind },
            {
              title: '金额',
              align: 'right',
              render: (_, e) => (
                <span className="num" style={{ color: sign(e) * e.delta_cents > 0 ? '#389e0d' : undefined }}>
                  {sign(e) * e.delta_cents > 0 ? '+' : '-'}
                  {yuan(Math.abs(e.delta_cents))}
                </span>
              ),
            },
            { title: '余额', align: 'right', render: (_, e) => <span className="num">{yuan(sign(e) * e.balance_after)}</span> },
            { title: '说明', dataIndex: 'memo' },
          ]}
        />
        <LoadMore list={entries} />
      </Card>
    </>
  )
}
