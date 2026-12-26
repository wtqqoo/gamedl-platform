import { useEffect, useState } from 'react'
import { App, Flex, Input, Modal, Radio, Typography } from 'antd'
import type { BoostOrder } from '../api'
import { useTenant } from '../layouts/TenantLayout'
import { errMsg, time } from '../format'

const HOURS = [2, 6, 12, 24, 48, 72]

// 店铺申请延长完成时间：买家同意后截止时间往后延，拒绝就维持原样。原因买家看得到。
export default function ExtendModal({ order, onClose, onDone }: { order: BoostOrder | null; onClose: () => void; onDone: (id: number) => void }) {
  const { api } = useTenant()
  const { message } = App.useApp()
  const [hours, setHours] = useState(12)
  const [reason, setReason] = useState('')
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    setHours(12)
    setReason('')
  }, [order])

  const ok = async () => {
    if (!order) return
    setBusy(true)
    try {
      await api.extend(order.id, hours, reason.trim())
      message.success('已提交，等买家同意')
      onClose()
      onDone(order.id)
    } catch (e) {
      message.error(errMsg(e))
    } finally {
      setBusy(false)
    }
  }

  return (
    <Modal title="申请延长完成时间" open={!!order} onCancel={onClose} onOk={ok} okText="提交申请" okButtonProps={{ disabled: !reason.trim(), loading: busy }}>
      {order && (
        <Flex vertical gap={12}>
          <Typography.Text>现在的截止时间：{time(order.deadline_at)}。买家同意后往后延，拒绝就维持原样。</Typography.Text>
          <Radio.Group value={hours} onChange={(e) => setHours(e.target.value)} optionType="button" options={HOURS.map((h) => ({ value: h, label: `${h} 小时` }))} />
          <Input.TextArea
            aria-label="延期原因"
            placeholder="延期原因，买家会看到。例如：打手今晚有事，明天继续"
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
