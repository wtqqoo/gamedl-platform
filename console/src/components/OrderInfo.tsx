import { Descriptions, Flex, Tag, Typography } from 'antd'
import type { BoostOrderDetail } from '../api'
import { STATUS, fullTime, yuan } from '../format'
import OrderTimeline from './OrderTimeline'

// 订单详情：基本信息和操作记录，租户后台和平台后台共用
export default function OrderInfo({ order, boosterName, extra = [] }: { order: BoostOrderDetail; boosterName?: string; extra?: { label: string; children: React.ReactNode }[] }) {
  const o = order
  return (
    <Flex vertical gap={24}>
      <Descriptions
        column={2}
        size="small"
        items={[
          { label: '状态', children: <Tag color={STATUS[o.status].color}>{STATUS[o.status].text}</Tag> },
          { label: '金额', children: yuan(o.amount_cents) + (o.refunded_cents ? `（已退 ${yuan(o.refunded_cents)}）` : '') },
          ...extra,
          { label: '游戏', children: o.game_name },
          { label: '区服', children: o.server || '无' },
          { label: '段位', children: `${o.from_rank} 到 ${o.to_rank}，${o.steps} 段` },
          { label: '承诺时长', children: `${o.promised_hours} 小时` },
          { label: '打手', children: o.booster_id ? boosterName || `#${o.booster_id}` : '未分配' },
          { label: '抽佣', children: `${o.commission_bps / 100}%` },
          { label: '付款时间', children: fullTime(o.paid_at) },
          { label: '截止时间', children: fullTime(o.deadline_at) || '接单后计算' },
          { label: '游戏账号', children: o.has_account ? '已提供（只有接单打手能看）' : '未提供' },
          { label: '店铺', children: o.shop_name },
          ...(o.buyer_note ? [{ label: '买家备注', children: o.buyer_note, span: 2 }] : []),
          ...(o.dispute_reason ? [{ label: '申诉理由', children: <Typography.Text type="danger">{o.dispute_reason}</Typography.Text>, span: 2 }] : []),
        ]}
      />
      <div>
        <Typography.Title level={5}>操作记录</Typography.Title>
        <OrderTimeline events={o.events || []} />
      </div>
    </Flex>
  )
}
