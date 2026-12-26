import { useCallback, useEffect, useState } from 'react'
import { App, Button, Card, Descriptions, Drawer, Flex, Image, Input, Segmented, Table, Tag, Typography } from 'antd'
import { adminApi, type Feedback } from '../../api'
import { errMsg, fullTime } from '../../format'
import { LoadMore, usePaged } from '../../usePaged'

const CATEGORY: Record<Feedback['category'], { text: string; color: string }> = {
  bug: { text: '功能问题', color: 'red' },
  suggest: { text: '建议', color: 'blue' },
  complaint: { text: '投诉', color: 'orange' },
  other: { text: '其他', color: 'default' },
}

// 意见反馈：用户在 App 的“我的 → 意见反馈”里提交，回复后用户在消息通知里收到。
export default function FeedbackPage() {
  const [status, setStatus] = useState<Feedback['status'] | ''>('open')
  const fetchPage = useCallback((before?: number) => adminApi.feedback(status, before), [status])
  const list = usePaged(fetchPage)
  const [open, setOpen] = useState<Feedback | null>(null)

  return (
    <Card
      title="意见反馈"
      extra={
        <Segmented
          value={status}
          onChange={(v) => setStatus(v as typeof status)}
          options={[
            { label: '待回复', value: 'open' },
            { label: '已回复', value: 'replied' },
            { label: '全部', value: '' },
          ]}
        />
      }
    >
      <Table
        rowKey="id"
        loading={list.loading}
        dataSource={list.items}
        pagination={false}
        locale={{ emptyText: status === 'open' ? '没有待回复的反馈' : '没有反馈' }}
        columns={[
          { title: '类型', width: 100, render: (_, f) => <Tag color={CATEGORY[f.category].color}>{CATEGORY[f.category].text}</Tag> },
          {
            title: '内容',
            render: (_, f) => (
              <Typography.Paragraph ellipsis={{ rows: 2 }} style={{ marginBottom: 0, maxWidth: 520 }}>
                {f.content}
              </Typography.Paragraph>
            ),
          },
          { title: '截图', width: 70, render: (_, f) => (f.images.length ? `${f.images.length} 张` : '') },
          { title: '用户', width: 130, render: (_, f) => f.phone },
          { title: '提交时间', width: 160, render: (_, f) => fullTime(f.created_at) },
          { title: '状态', width: 90, render: (_, f) => (f.status === 'replied' ? <Tag color="green">已回复</Tag> : <Tag color="orange">待回复</Tag>) },
          {
            title: '操作',
            width: 90,
            render: (_, f) => (
              <Button type={f.status === 'open' ? 'primary' : 'link'} size="small" onClick={() => setOpen(f)}>
                {f.status === 'open' ? '回复' : '查看'}
              </Button>
            ),
          },
        ]}
      />
      <LoadMore list={list} />
      <ReplyDrawer
        item={open}
        onClose={() => setOpen(null)}
        onDone={() => {
          setOpen(null)
          list.reload()
        }}
      />
    </Card>
  )
}

function ReplyDrawer({ item, onClose, onDone }: { item: Feedback | null; onClose: () => void; onDone: () => void }) {
  const { message } = App.useApp()
  const [reply, setReply] = useState('')
  const [busy, setBusy] = useState(false)
  useEffect(() => setReply(item?.reply || ''), [item])

  const send = async () => {
    if (!item) return
    setBusy(true)
    try {
      await adminApi.replyFeedback(item.id, reply)
      message.success('已回复，用户会在消息通知里看到')
      onDone()
    } catch (e) {
      message.error(errMsg(e))
    } finally {
      setBusy(false)
    }
  }

  return (
    <Drawer title={item ? `反馈 #${item.id}` : ''} open={!!item} onClose={onClose} size={520}>
      {item && (
        <Flex vertical gap={20}>
          <Descriptions
            column={1}
            size="small"
            items={[
              { label: '类型', children: CATEGORY[item.category].text },
              { label: '用户', children: item.phone },
              { label: '提交时间', children: fullTime(item.created_at) },
            ]}
          />
          <Typography.Paragraph style={{ whiteSpace: 'pre-wrap', marginBottom: 0 }}>{item.content}</Typography.Paragraph>
          {item.images.length > 0 && (
            <Image.PreviewGroup>
              <Flex gap={8} wrap>
                {item.images.map((u) => (
                  <Image key={u} src={u} width={96} height={96} style={{ objectFit: 'cover', borderRadius: 6 }} />
                ))}
              </Flex>
            </Image.PreviewGroup>
          )}
          <div>
            <Typography.Text strong>回复</Typography.Text>
            {item.replied_at && (
              <Typography.Text type="secondary" style={{ marginLeft: 8, fontSize: 12 }}>
                {fullTime(item.replied_at)} 回复过，可以修改
              </Typography.Text>
            )}
            <Input.TextArea
              value={reply}
              onChange={(e) => setReply(e.target.value)}
              maxLength={1000}
              showCount
              rows={5}
              style={{ marginTop: 8, marginBottom: 20 }}
              placeholder="用户会在 App 的消息通知和意见反馈页看到"
            />
            <Button type="primary" loading={busy} disabled={!reply.trim() || reply.trim() === item.reply} onClick={send}>
              {item.reply ? '修改回复' : '发送回复'}
            </Button>
          </div>
        </Flex>
      )}
    </Drawer>
  )
}
