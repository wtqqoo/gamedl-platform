import { Navigate } from 'react-router'
import { Card, Col, Empty, Flex, Row, Table, Typography } from 'antd'
import { useTenant } from '../../layouts/TenantLayout'
import { DashboardHeader, Kpi, TodoCard, TrendCard, count, money, percent, useDashboard, type Metric } from '../../components/Dashboard'

const METRICS: Metric[] = [
  { key: 'gmv_cents', label: '成交额', money: true },
  { key: 'orders', label: '付款订单', money: false },
  { key: 'income_cents', label: '到手收入', money: true },
  { key: 'refund_cents', label: '退款', money: true },
  { key: 'visitors', label: '店铺访客', money: false },
  { key: 'views', label: '店铺浏览', money: false },
]

// 商家自己的经营看板：只算本商家的订单和钱
export default function Dashboard() {
  const { can } = useTenant()
  // 客服看不到钱，切换商家时可能带着这个地址过来
  return can('admin') ? <TenantDashboard /> : <Navigate to="../orders" replace />
}

function TenantDashboard() {
  const { tid, api } = useTenant()
  const { days, setDays, data, loading } = useDashboard(api.dashboard)
  const t = data?.totals
  const first = loading && !data
  const o = (tab: string) => `/t/${tid}/orders?tab=${tab}`

  return (
    <Flex vertical gap={16}>
      <DashboardHeader title="经营看板" data={data} days={days} setDays={setDays} />

      <Row gutter={[16, 16]}>
        <Kpi
          loading={first}
          title="店铺访客"
          value={t ? count(t.visitors) : '-'}
          sub={t && t.visitors ? `下单转化 ${percent(t.buyers, t.visitors)}` : '买家打开店铺页就算一位'}
        />
        <Kpi
          loading={first}
          title="成交额"
          value={t ? money(t.gmv_cents) : '-'}
          sub={t && t.orders ? `客单价 ${money(Math.round(t.gmv_cents / t.orders))}` : undefined}
        />
        <Kpi loading={first} title="付款订单" value={t ? count(t.orders) : '-'} sub={t ? `${count(t.buyers)} 位买家` : undefined} />
        <Kpi
          loading={first}
          title="到手收入"
          value={t ? money(t.income_cents) : '-'}
          sub={t && t.withdraw_paid_count ? `提现到账 ${money(t.withdraw_paid_cents)}（${t.withdraw_paid_count} 笔）` : '订单完成后进入可提现余额'}
        />
        <Kpi
          loading={first}
          title="平台抽佣"
          value={t ? money(t.commission_cents) : '-'}
          sub={t && t.income_cents + t.commission_cents ? `占结算额 ${percent(t.commission_cents, t.income_cents + t.commission_cents)}` : undefined}
        />
        <Kpi
          loading={first}
          title="退款"
          value={t ? money(t.refund_cents) : '-'}
          sub={t && t.gmv_cents ? `占成交额 ${percent(t.refund_cents, t.gmv_cents)}` : undefined}
        />
      </Row>

      <TrendCard data={data} metrics={METRICS} loading={loading} />

      <Row gutter={[16, 16]}>
        <Col xs={24} xl={14}>
          <Card title="打手完成排行" styles={{ body: { paddingTop: 8 } }}>
            <Table
              rowKey="booster_id"
              size="small"
              loading={loading}
              dataSource={data?.top_boosters || []}
              pagination={false}
              locale={{ emptyText: <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="这段时间还没有完成的订单" /> }}
              columns={[
                { title: '#', width: 40, render: (_, __, i) => i + 1 },
                { title: '打手', dataIndex: 'nickname' },
                { title: '完成订单', align: 'right', render: (_, r) => <span className="num">{count(r.completed)}</span> },
                { title: '订单金额', align: 'right', render: (_, r) => <span className="num">{money(r.amount_cents)}</span> },
              ]}
            />
            <Typography.Text type="secondary" style={{ fontSize: 12, display: 'block', marginTop: 8 }}>
              按这段时间内验收完成的订单统计，金额已扣除部分退款
            </Typography.Text>
          </Card>
        </Col>
        <Col xs={24} xl={10}>
          <Card title="待处理" extra={<Typography.Text type="secondary">当前数量</Typography.Text>}>
            <Row gutter={[12, 12]}>
              <TodoCard title="申诉中" n={data?.todo.disputed} to={o('disputed')} urgent />
              <TodoCard title="超时未交付" n={data?.todo.overdue} to={o('in_progress')} urgent />
              <TodoCard title="待接单" n={data?.todo.waiting} to={o('waiting')} />
              <TodoCard title="提现审核中" n={data?.todo.withdrawals_pending} to={`/t/${tid}/wallet`} />
              <TodoCard title="提现打款中" n={data?.todo.withdrawals_paying} to={`/t/${tid}/wallet`} />
            </Row>
          </Card>
        </Col>
      </Row>
    </Flex>
  )
}
