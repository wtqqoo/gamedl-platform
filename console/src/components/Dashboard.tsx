import { useCallback, useEffect, useState } from 'react'
import { Link } from 'react-router'
import { App, Card, Col, Flex, Segmented, Statistic, Table, Typography } from 'antd'
import dayjs from 'dayjs'
import type { Dashboard, DashboardDay } from '../api'
import { errMsg } from '../format'
import DailyBars from './DailyBars'

// 平台运营看板和商家经营看板共用的部分：时间范围、指标卡、每日趋势、待处理入口。

export const RANGES = [
  { value: 7, label: '近 7 天' },
  { value: 30, label: '近 30 天' },
  { value: 90, label: '近 90 天' },
]

// 纵轴：元，过万用“万”
const axisYuan = (cents: number) => {
  const v = cents / 100
  return v >= 10000 ? `${+(v / 10000).toFixed(1)}万` : v.toLocaleString('zh-CN')
}
export const count = (n: number) => n.toLocaleString('zh-CN')
// 金额带千分位，整元不显示小数
export const money = (cents: number) => {
  const d = cents % 100 ? 2 : 0
  return '¥' + (cents / 100).toLocaleString('zh-CN', { minimumFractionDigits: d, maximumFractionDigits: d })
}
export const percent = (part: number, whole: number) => (whole ? `${((part / whole) * 100).toFixed(1)}%` : '-')

export interface Metric {
  key: keyof Omit<DashboardDay, 'date'>
  label: string
  money: boolean
}

const WEEK = '日一二三四五六'

export function useDashboard(load: (days: number) => Promise<Dashboard>) {
  const { message } = App.useApp()
  const [days, setDays] = useState(30)
  const [data, setData] = useState<Dashboard | null>(null)
  const [loading, setLoading] = useState(true)
  const reload = useCallback(async () => {
    setLoading(true)
    try {
      setData(await load(days))
    } catch (e) {
      message.error(errMsg(e))
    } finally {
      setLoading(false)
    }
  }, [load, days, message])
  useEffect(() => {
    reload()
  }, [reload])
  return { days, setDays, data, loading }
}

export function DashboardHeader({ title, data, days, setDays }: { title: string; data: Dashboard | null; days: number; setDays: (d: number) => void }) {
  return (
    <Flex align="center" justify="space-between" wrap gap={12}>
      <div>
        <Typography.Title level={4} style={{ margin: 0 }}>
          {title}
        </Typography.Title>
        <Typography.Text type="secondary">{data ? `${data.from} 至 ${data.to}，按北京时间统计` : '按北京时间统计'}</Typography.Text>
      </div>
      <Segmented options={RANGES} value={days} onChange={(v) => setDays(v as number)} />
    </Flex>
  )
}

export function Kpi({ title, value, sub, loading }: { title: string; value: string; sub?: string; loading: boolean }) {
  return (
    <Col xs={12} md={8} xl={4}>
      <Card loading={loading} size="small" style={{ height: '100%' }} styles={{ body: { padding: 16 } }}>
        <Statistic title={title} value={value} />
        <Typography.Text type="secondary" style={{ fontSize: 12 }}>
          {sub || ' '}
        </Typography.Text>
      </Card>
    </Col>
  )
}

export function TodoCard({ title, n, to, urgent = false }: { title: string; n: number | undefined; to: string; urgent?: boolean }) {
  return (
    <Col xs={12} sm={8}>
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
}

// TrendCard 是每日趋势：一次看一个指标的柱状图，可以切到明细表
export function TrendCard({ data, metrics, loading }: { data: Dashboard | null; metrics: Metric[]; loading: boolean }) {
  const [metric, setMetric] = useState(metrics[0].key)
  const [view, setView] = useState<'chart' | 'table'>('chart')
  const m = metrics.find((x) => x.key === metric) || metrics[0]
  const fmt = (x: Metric, v: number) => (x.money ? money(v) : count(v))
  const empty = !!data && data.daily.every((d) => d[m.key] === 0)

  return (
    <Card
      className="trend-card"
      title="每日趋势"
      extra={
        <Flex gap={12} wrap>
          <Segmented
            size="small"
            options={metrics.map((x) => ({ value: x.key, label: x.label }))}
            value={m.key}
            onChange={(v) => setMetric(v as Metric['key'])}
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
              value={(d) => d[m.key]}
              axis={m.money ? axisYuan : count}
              label={(v) => fmt(m, v)}
              tooltip={(d) => (
                <Flex vertical gap={2}>
                  <strong>
                    {dayjs(d.date).format('M月D日')} 周{WEEK[dayjs(d.date).day()]}
                  </strong>
                  {metrics.map((x) => (
                    <Flex key={x.key} justify="space-between" gap={24} style={{ fontWeight: x.key === m.key ? 600 : undefined }}>
                      <span>{x.label}</span>
                      <span className="num">{fmt(x, d[x.key])}</span>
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
            ...metrics.map((x) => ({
              title: x.label,
              align: 'right' as const,
              render: (_: unknown, d: DashboardDay) => <span className="num">{fmt(x, d[x.key])}</span>,
            })),
          ]}
        />
      )}
    </Card>
  )
}
