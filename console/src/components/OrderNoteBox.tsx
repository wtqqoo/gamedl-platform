import { useEffect, useState } from 'react'
import { App, Button, Flex, Input, Typography } from 'antd'
import { LockOutlined } from '@ant-design/icons'
import { useTenant } from '../layouts/TenantLayout'
import type { OrderNote } from '../api'
import { errMsg, time } from '../format'

// 订单详情里的内部备注：只有本店成员看得到，客服只能看，管理员以上可以改。
export default function OrderNoteBox({ orderId }: { orderId: number }) {
  const { api, can } = useTenant()
  const { message } = App.useApp()
  const [note, setNote] = useState<OrderNote | null>(null)
  const [text, setText] = useState('')
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    setNote(null)
    api
      .orderNote(orderId)
      .then((n) => {
        setNote(n)
        setText(n.content)
      })
      .catch((e) => message.error(errMsg(e)))
  }, [api, orderId, message])

  const save = async () => {
    setBusy(true)
    try {
      const n = await api.setOrderNote(orderId, text)
      setNote(n)
      setText(n.content)
      message.success(n.content ? '备注已保存' : '备注已清空')
    } catch (e) {
      message.error(errMsg(e))
    } finally {
      setBusy(false)
    }
  }

  if (!note) return null
  const editable = can('admin')
  return (
    <div style={{ marginBottom: 24 }}>
      <Flex align="center" gap={6} style={{ marginBottom: 8 }}>
        <Typography.Text strong>内部备注</Typography.Text>
        <Typography.Text type="secondary" style={{ fontSize: 12 }}>
          <LockOutlined /> 只有本店成员看得到
        </Typography.Text>
      </Flex>
      {editable ? (
        <>
          <Input.TextArea
            value={text}
            onChange={(e) => setText(e.target.value)}
            maxLength={500}
            autoSize={{ minRows: 2, maxRows: 6 }}
            placeholder="例如：买家要求晚上 10 点后上号；已电话沟通，同意部分退款"
          />
          <Flex align="center" gap={8} style={{ marginTop: 8 }}>
            <Button size="small" type="primary" loading={busy} disabled={text.trim() === note.content} onClick={save}>
              保存备注
            </Button>
            {note.updated_at && (
              <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                {note.updated_by_name} {time(note.updated_at)} 更新
              </Typography.Text>
            )}
          </Flex>
        </>
      ) : note.content ? (
        <Typography.Paragraph style={{ whiteSpace: 'pre-wrap', marginBottom: 0 }}>
          {note.content}
          <Typography.Text type="secondary" style={{ fontSize: 12, marginLeft: 8 }}>
            {note.updated_by_name} {time(note.updated_at)}
          </Typography.Text>
        </Typography.Paragraph>
      ) : (
        <Typography.Text type="secondary">还没有备注</Typography.Text>
      )}
    </div>
  )
}
