import { Flex, Image, Timeline, Typography } from 'antd'
import type { BoostEvent } from '../api'
import { ACTOR, eventNote, eventText, fullTime } from '../format'

// 陪玩订单里接单的人叫陪玩师，“提交验收”是陪玩结束（和买家端一致）
const COMPANION_EVENT: Record<string, string> = { accepted: '陪玩师接单', delivered: '陪玩结束' }

// 订单操作记录，新的在上
export default function OrderTimeline({ events, kind }: { events: BoostEvent[]; kind?: string }) {
  const companion = kind === 'companion'
  return (
    <Timeline
      items={[...events].reverse().map((e, i) => ({
        color: i === 0 ? 'blue' : 'gray',
        content: (
          <Flex vertical gap={4}>
            <Flex gap={8} align="baseline">
              <Typography.Text strong={i === 0}>{(companion && COMPANION_EVENT[e.type]) || eventText(e.type)}</Typography.Text>
              <Typography.Text type="secondary">{companion && e.actor_role === 'booster' ? '陪玩师' : ACTOR[e.actor_role]}</Typography.Text>
              <Typography.Text type="secondary" style={{ marginLeft: 'auto' }} className="num">
                {fullTime(e.created_at)}
              </Typography.Text>
            </Flex>
            {e.note && <Typography.Text type="secondary">{eventNote(e.note)}</Typography.Text>}
            {e.images && e.images.length > 0 && (
              <Image.PreviewGroup>
                <Flex gap={8} wrap>
                  {e.images.map((src) => (
                    <Image key={src} src={src} width={72} height={72} style={{ objectFit: 'cover', borderRadius: 6 }} />
                  ))}
                </Flex>
              </Image.PreviewGroup>
            )}
          </Flex>
        ),
      }))}
    />
  )
}
