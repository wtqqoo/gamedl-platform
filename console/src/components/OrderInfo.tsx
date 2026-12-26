import { Descriptions, Flex, Rate, Tag, Typography } from 'antd'
import type { BoostOrderDetail } from '../api'
import { fullTime, kindName, orderSpec, statusOf, yuan } from '../format'
import OrderTimeline from './OrderTimeline'

// 订单详情：基本信息和操作记录，租户后台和平台后台共用
export default function OrderInfo({
  order,
  boosterName,
  extra = [],
  chat,
}: {
  order: BoostOrderDetail
  boosterName?: string
  extra?: { label: string; children: React.ReactNode }[]
  chat?: React.ReactNode // 订单消息，放在操作记录上面
}) {
  const o = order
  return (
    <Flex vertical gap={24}>
      <Descriptions
        column={2}
        size="small"
        items={[
          { label: '状态', children: <Tag color={statusOf(o).color}>{statusOf(o).text}</Tag> },
          { label: '金额', children: yuan(o.amount_cents) + (o.refunded_cents ? `（已退 ${yuan(o.refunded_cents)}）` : '') },
          ...extra,
          { label: '游戏', children: `${o.game_name}${kindName(o.kind)}` },
          { label: '区服', children: o.server || '无' },
          { label: o.kind === 'boost' ? '段位' : o.kind === 'sale' ? '内容' : '时长', children: orderSpec(o) },
          o.kind === 'companion'
            ? { label: '开始陪玩', children: fullTime(o.started_at) || '未开始' }
            : o.kind === 'rental'
              ? { label: '租金 / 押金', children: `${yuan(o.amount_cents - o.deposit_cents)} / ${yuan(o.deposit_cents)}` }
              : o.kind === 'sale'
                ? { label: '自动确认收货', children: fullTime(o.auto_accept_at) || '付款后 72 小时' }
                : { label: '承诺时长', children: `${o.promised_hours} 小时` },
          ...(o.deposit_claim_cents ? [{ label: '申请扣押金', children: yuan(o.deposit_claim_cents) }] : []),
          ...(o.kind === 'rental' || o.kind === 'sale' ? [] : [{ label: o.kind === 'companion' ? '陪玩师' : '打手', children: o.booster_id ? boosterName || `#${o.booster_id}` : '未分配' }]),
          ...(o.designated_booster_id ? [{ label: '买家点名', children: o.designated_nickname }] : []),
          { label: '抽佣', children: `${o.commission_bps / 100}%` },
          { label: '付款时间', children: fullTime(o.paid_at) },
          ...(o.kind === 'sale' ? [] : [{ label: o.kind === 'rental' ? '到期时间' : '截止时间', children: fullTime(o.deadline_at) || '接单后计算' }]),
          ...(o.kind !== 'boost' ? [] : [{ label: '游戏账号', children: o.has_account ? '已提供（只有接单打手能看）' : '未提供' }]),
          { label: '店铺', children: o.shop_name },
          ...(o.buyer_note ? [{ label: '买家备注', children: o.buyer_note, span: 2 }] : []),
          ...(o.dispute_reason ? [{ label: '申诉理由', children: <Typography.Text type="danger">{o.dispute_reason}</Typography.Text>, span: 2 }] : []),
        ]}
      />
      {o.review && (
        <div>
          <Typography.Title level={5}>买家评价</Typography.Title>
          <Flex vertical gap={4}>
            <Rate disabled value={o.review.rating} style={{ fontSize: 14 }} />
            <span>{o.review.content || '买家没有写内容'}</span>
            {o.review.reply && <Typography.Text type="secondary">店铺回复：{o.review.reply}</Typography.Text>}
          </Flex>
        </div>
      )}
      {chat}
      <div>
        <Typography.Title level={5}>操作记录</Typography.Title>
        <OrderTimeline events={o.events || []} kind={o.kind} />
      </div>
    </Flex>
  )
}
