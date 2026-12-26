import { useEffect, useState } from 'react'
import { Alert, App, Flex, Input, Modal, Select, Typography } from 'antd'
import type { BoostOrder, Booster } from '../api'
import { useTenant } from '../layouts/TenantLayout'
import { errMsg, kindName, time } from '../format'

// 改派：进行中的代练、陪玩单换给本店另一个打手。截止时间不变，原因写进操作记录，买家和原打手都看得到。
export default function ReassignModal({
  order,
  boosters,
  onClose,
  onDone,
}: {
  order: BoostOrder | null
  boosters: Booster[]
  onClose: () => void
  onDone: (id: number) => void
}) {
  const { api } = useTenant()
  const { message } = App.useApp()
  const [bid, setBid] = useState<number>()
  const [reason, setReason] = useState('')
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    setBid(undefined)
    setReason('')
  }, [order])

  const ok = async () => {
    if (!order || !bid) return
    setBusy(true)
    try {
      await api.reassign(order.id, bid, reason.trim())
      message.success('已改派')
      onClose()
      onDone(order.id)
    } catch (e) {
      message.error(errMsg(e))
    } finally {
      setBusy(false)
    }
  }

  const who = order?.kind === 'companion' ? '陪玩师' : '打手'
  return (
    <Modal
      title={`改派${who}`}
      open={!!order}
      onCancel={onClose}
      onOk={ok}
      okText="改派"
      okButtonProps={{ disabled: !bid || !reason.trim(), loading: busy }}
    >
      {order && (
        <Flex vertical gap={12}>
          <Typography.Text>
            {order.game_name}
            {kindName(order.kind)}，截止时间不变（{time(order.deadline_at)}）
          </Typography.Text>
          <Alert
            type="info"
            showIcon
            title={`原${who}马上就看不到账号了。分成按新${who}的比例算，原${who}已经做的部分请你线下和他结算。`}
          />
          <Select
            aria-label={`新${who}`}
            placeholder={`选择新${who}`}
            value={bid}
            onChange={setBid}
            options={boosters.filter((b) => b.status === 'active' && b.id !== order.booster_id).map((b) => ({ value: b.id, label: `${b.nickname}（信用分 ${b.credit_score}）` }))}
            notFoundContent="没有别的在职打手"
          />
          <Input.TextArea
            aria-label="改派原因"
            placeholder="改派原因，例如：原打手临时有事。买家和原打手都看得到"
            value={reason}
            onChange={(e) => setReason(e.target.value)}
            maxLength={100}
            showCount
            autoSize={{ minRows: 2 }}
          />
        </Flex>
      )}
    </Modal>
  )
}
