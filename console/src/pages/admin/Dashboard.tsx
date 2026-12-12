import { useCallback, useEffect, useState } from 'react'
import { Link } from 'react-router'
import { App, Card, Col, Empty, Flex, Row, Segmented, Statistic, Table, Typography } from 'antd'
import dayjs from 'dayjs'
import { adminApi, type Dashboard as Data, type DashboardDay } from '../../api'
import { errMsg } from '../../format'
import DailyBars from '../../components/DailyBars'

const RANGES = [
  { value: 7, label: '近 7 天' },
  { value: 30, label: '近 30 天' },
  { value: 90, label: '近 90 天' },
]

// 纵轴：元，过万用“万”
const axisYuan = (cents: number) => {
  const v = cents / 100
  return v >= 10000 ? `${+(v / 10000).toFixed(1)}万` : v.toLocaleString('zh-CN')
}
const count = (n: number) => n.toLocaleString('zh-CN')
// 金额带千分位，整元不显示小数
const money = (cents: number) => {
  const d = cents % 100 ? 2 : 0
  return '¥' + (cents / 100).toLocaleString('zh-CN', { minimumFractionDigits: d, maximumFractionDigits: d })
}

const METRICS: { key: keyof Omit<DashboardDay, 'date'>; label: string; money: boolean }[] = [
  { key: 'gmv_cents', label: '成交额', money: true },
  { key: 'orders', label: '付款订单', money: false },
  { key: 'commission_cents', label: '抽佣收入', money: true },
  { key: 'refund_cents', label: '退款', money: true },
]

const WEEK = '日一二三四五六'

export default function Dashboard() {
  const { message } = App.useApp()
  const [days, setDays] = useState(30)
  const [metric, setMetric] = useState<(typeof METRICS)[number]['key']>('gmv_cents')
  const [view, setView] = useState<'chart' | 'table'>('chart')
  const [data, setData] = useState<Data | null>(null)
  const [loading, setLoading] = useState(true)

  const load = useCallback(async () => {
    setLoading(true)
    try {
      setData(await adminApi.dashboard(days))
    } catch (e) {
      message.error(errMsg(e))
    } finally {
      setLoading(false)
    }
  }, [days, message])
  useEffect(() => {
    load()
  }, [load])

  const t = data?.totals
  const m = METRICS.find((x) => x.key === metric)!
  const fmt = (v: number) => (m.money ? money(v) : count(v))
  const empty = !!data && data.daily.every((d) => d[metric] === 0)

  const kpi = (title: string, value: string, sub?: string) => (
    <Col xs={12} md={8} xl={4}>
      <Card loading={loading && !data} size="small" styles={{ body: { padding: 16 } }}>
        <Statistic title={title} value={value} />
        <Typography.Text type="secondary" style={{ fontSize: 12 }}>
          {sub || '\u00a0'}
        </Typography.Text>
      </Card>
    </Col>
  )

  const todo = (title: string, n: number | undefined, to: string, urgent = false) => (
    <Col xs={12} sm={8} key={title}>
      <Link to={to}>
        <Card size="small" hoverable styles={{ body: { padding: 16 } }}>
          <Typography.Text type="secondary">{title}</Typography.Text>
          <div className="num" style={{ fontSize: 24, fontWeight: 600, marginTop: 4, color: urgent && n ? '#cf1322' : undefined }}>
            {n ?? '-'}
          </div>
        </Card>
      </Link>
    </Col>
  )

  return (
    <Flex vertical gap={16}>
      <Flex align="center" justify="space-between" wrap gap={12}>
        <div>
          <Typography.Title level={4} style={{ margin: 0 }}>
            运营看板
          </Typography.Title>
          <Typography.Text type="secondary">{data ? `${data.from} 至 ${data.to}，按北京时间统计` : '按北京时间统计'}</Typography.Text>
        </div>
        <Segmented options={RANGES} value={days} onChange={(v) => setDays(v as number)} />
      </Flex>

      <Row gutter={[16, 16]}>
        {kpi('成交额', t ? money(t.gmv_cents) : '-', t && t.orders ? `客单价 ${money(Math.round(t.gmv_cents / t.orders))}` : undefined)}
        {kpi('付款订单', t ? count(t.orders) : '-', t ? `${count(t.buyers)} 位买家` : undefined)}
        {kpi('抽佣收入', t ? money(t.commission_cents) : '-', '订单完成时入账')}
        {kpi('退款', t ? money(t.refund_cents) : '-', t && t.gmv_cents ? `占成交额 ${((t.refund_cents / t.gmv_cents) * 100).toFixed(1)}%` : undefined)}
        {kpi('完成订单', t ? count(t.completed) : '-')}
        {kpi('提现打款', t ? money(t.withdraw_paid_cents) : '-', t ? `${t.withdraw_paid_count} 笔` : undefined)}
      </Row>

      <Card
        title="每日趋势"
        extra={
          <Flex gap={12} wrap>
            <Segmented
              size="small"
              options={METRICS.map((x) => ({ value: x.key, label: x.label }))}
              value={metric}
              onChange={(v) => setMetric(v as typeof metric)}
            />
            <Segmented
              size="small"
              options={[
                { value: 'chart', label: '图表' },
                { value: 'table', label: '明细' },
              ]}
              value={view}
              onChange={(v) => setView(v as typeof view)}
            />
          </Flex>
        }
      >
        {view === 'chart' ? (
          <div style={{ position: 'relative', minHeight: 260 }}>
            {data && (
              <DailyBars
                data={data.daily}
                value={(d) => d[metric]}
                axis={m.money ? axisYuan : count}
                label={fmt}
                tooltip={(d) => (
                  <Flex vertical gap={2}>
                    <strong>
                      {dayjs(d.date).format('M月D日')} 周{WEEK[dayjs(d.date).day()]}
                    </strong>
                    {METRICS.map((x) => (
                      <Flex key={x.key} justify="space-between" gap={24} style={{ fontWeight: x.key === metric ? 600 : undefined }}>
                        <span>{x.label}</span>
                        <span className="num">{x.money ? money(d[x.key]) : count(d[x.key])}</span>
                      </Flex>
                    ))}
                  </Flex>
                )}
              />
            )}
            {empty && (
              <Flex align="center" justify="center" style={{ position: 'absolute', inset: 0, pointerEvents: 'none' }}>
                <Typography.Text type="secondary">这段时间还没有{m.label === '退款' ? '退款' : `${m.label}数据`}</Typography.Text>
              </Flex>
            )}
          </div>
        ) : (
          <Table
            rowKey="date"
            size="small"
            loading={loading}
            dataSource={data ? [...data.daily].reverse() : []}
            pagination={{ pageSize: 15, hideOnSinglePage: true }}
            columns={[
              { title: '日期', dataIndex: 'date' },
              ...METRICS.map((x) => ({
                title: x.label,
                align: 'right' as const,
                render: (_: unknown, d: DashboardDay) => <span className="num">{x.money ? money(d[x.key]) : count(d[x.key])}</span>,
              })),
            ]}
          />
        )}
      </Card>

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
                {
                  title: '占比',
                  align: 'right',
                  render: (_, r) => <span className="num">{t && t.gmv_cents ? `${((r.gmv_cents / t.gmv_cents) * 100).toFixed(1)}%` : '-'}</span>,
                },
              ]}
            />
          </Card>
        </Col>
        <Col xs={24} xl={10}>
          <Card title="待处理" extra={<Typography.Text type="secondary">当前数量</Typography.Text>}>
            <Row gutter={[12, 12]}>
              {todo('申诉待裁定', data?.todo.disputed, '/admin/disputes', true)}
              {todo('超时未交付', data?.todo.overdue, '/admin/orders?tab=in_progress', true)}
              {todo('待接单', data?.todo.waiting, '/admin/orders?tab=waiting')}
              {todo('提现待审核', data?.todo.withdrawals_pending, '/admin/withdrawals', true)}
              {todo('提现打款中', data?.todo.withdrawals_paying, '/admin/withdrawals?status=paying')}
            </Row>
          </Card>
        </Col>
      </Row>
    </Flex>
  )
}
