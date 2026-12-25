import { Link } from 'react-router'
import { Card, Col, Empty, Flex, Row, Table, Typography } from 'antd'
import { adminApi } from '../../api'
import { DashboardHeader, Kpi, TodoCard, TrendCard, count, money, percent, useDashboard, type Metric } from '../../components/Dashboard'

const METRICS: Metric[] = [
  { key: 'gmv_cents', label: '成交额', money: true },
  { key: 'orders', label: '付款订单', money: false },
  { key: 'commission_cents', label: '抽佣收入', money: true },
  { key: 'refund_cents', label: '退款', money: true },
]

export default function Dashboard() {
  const { days, setDays, data, loading } = useDashboard(adminApi.dashboard)
  const t = data?.totals
  const first = loading && !data

  return (
    <Flex vertical gap={16}>
      <DashboardHeader title="运营看板" data={data} days={days} setDays={setDays} />

      <Row gutter={[16, 16]}>
        <Kpi
          loading={first}
          title="成交额"
          value={t ? money(t.gmv_cents) : '-'}
          sub={t && t.orders ? `客单价 ${money(Math.round(t.gmv_cents / t.orders))}` : undefined}
        />
        <Kpi loading={first} title="付款订单" value={t ? count(t.orders) : '-'} sub={t ? `${count(t.buyers)} 位买家` : undefined} />
        <Kpi loading={first} title="抽佣收入" value={t ? money(t.commission_cents) : '-'} sub="订单完成时入账" />
        <Kpi
          loading={first}
          title="退款"
          value={t ? money(t.refund_cents) : '-'}
          sub={t && t.gmv_cents ? `占成交额 ${percent(t.refund_cents, t.gmv_cents)}` : undefined}
        />
        <Kpi loading={first} title="完成订单" value={t ? count(t.completed) : '-'} />
        <Kpi loading={first} title="提现打款" value={t ? money(t.withdraw_paid_cents) : '-'} sub={t ? `${t.withdraw_paid_count} 笔` : undefined} />
      </Row>

      <TrendCard data={data} metrics={METRICS} loading={loading} />

      <Row gutter={[16, 16]}>
        <Col xs={24} xl={14}>
          <Card title="商家成交排行" styles={{ body: { paddingTop: 8 } }}>
            <Table
              rowKey="tenant_id"
              size="small"
              loading={loading}
              dataSource={data?.top_tenants || []}
              pagination={false}
              locale={{ emptyText: <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="这段时间还没有成交" /> }}
              columns={[
                { title: '#', width: 40, render: (_, __, i) => i + 1 },
                { title: '商家', render: (_, r) => <Link to={`/admin/orders?tenant_id=${r.tenant_id}&tenant=${encodeURIComponent(r.name)}`}>{r.name}</Link> },
                { title: '付款订单', align: 'right', render: (_, r) => <span className="num">{count(r.orders)}</span> },
                { title: '成交额', align: 'right', render: (_, r) => <span className="num">{money(r.gmv_cents)}</span> },
                { title: '占比', align: 'right', render: (_, r) => <span className="num">{percent(r.gmv_cents, t?.gmv_cents || 0)}</span> },
              ]}
            />
          </Card>
        </Col>
        <Col xs={24} xl={10}>
          <Card title="待处理" extra={<Typography.Text type="secondary">当前数量</Typography.Text>}>
            <Row gutter={[12, 12]}>
              <TodoCard title="申诉待裁定" n={data?.todo.disputed} to="/admin/disputes" urgent />
              <TodoCard title="超时未交付" n={data?.todo.overdue} to="/admin/orders?tab=in_progress" urgent />
              <TodoCard title="待接单" n={data?.todo.waiting} to="/admin/orders?tab=waiting" />
              <TodoCard title="提现待审核" n={data?.todo.withdrawals_pending} to="/admin/withdrawals" urgent />
              <TodoCard title="提现打款中" n={data?.todo.withdrawals_paying} to="/admin/withdrawals?status=paying" />
              <TodoCard title="举报待处理" n={data?.todo.reports} to="/admin/reports" urgent />
            </Row>
          </Card>
        </Col>
      </Row>
    </Flex>
  )
}
