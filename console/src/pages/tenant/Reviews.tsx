import { useCallback, useState } from 'react'
import { App, Button, Card, Flex, Input, Modal, Rate, Segmented, Table, Tag, Typography } from 'antd'
import type { ColumnsType } from 'antd/es/table'
import { useTenant } from '../../layouts/TenantLayout'
import type { Review } from '../../api'
import { CONTACT_HIDDEN, errMsg, kindName, time } from '../../format'
import { LoadMore, usePaged } from '../../usePaged'

// 买家评价：订单完成后买家打 1 到 5 星，可以写一段话。店铺管理员可以回复一次，买家会收到通知，回复公开显示在店铺页。
export default function Reviews() {
  const { api, can } = useTenant()
  // 筛选：全部、差评（3 星及以下）、未回复，方便先处理差评
  const [filter, setFilter] = useState<'' | 'bad' | 'unreplied'>('')
  const fetchPage = useCallback((before?: number) => api.reviews(before, filter), [api, filter])
  const list = usePaged(fetchPage)
  const [replying, setReplying] = useState<Review | null>(null)

  const columns: ColumnsType<Review> = [
    {
      title: '评分',
      width: 150,
      render: (_, r) => <Rate disabled value={r.rating} style={{ fontSize: 14 }} />,
    },
    {
      title: '评价',
      render: (_, r) => (
        <Flex vertical gap={4}>
          {r.content ? <span>{r.content}</span> : <Typography.Text type="secondary">没有写内容</Typography.Text>}
          {r.reply && (
            <Typography.Text type="secondary" style={{ fontSize: 12 }}>
              店铺回复：{r.reply}
            </Typography.Text>
          )}
        </Flex>
      ),
    },
    {
      title: '订单',
      render: (_, r) => (
        <Flex vertical>
          <span>
            <Tag>{kindName(r.kind)}</Tag>
            {r.title}
          </span>
          <Typography.Text type="secondary" className="num" style={{ fontSize: 12 }}>
            {r.order_no}
          </Typography.Text>
        </Flex>
      ),
    },
    { title: '买家', render: (_, r) => r.buyer_name },
    { title: '时间', render: (_, r) => <span className="num">{time(r.created_at)}</span> },
    {
      title: '操作',
      render: (_, r) =>
        r.reply ? (
          <Typography.Text type="secondary">已回复</Typography.Text>
        ) : (
          can('admin') && (
            <Button type="link" size="small" onClick={() => setReplying(r)}>
              回复
            </Button>
          )
        ),
    },
  ]

  return (
    <Card
      title="买家评价"
      extra={
        <Segmented
          value={filter}
          onChange={(v) => setFilter(v as typeof filter)}
          options={[
            { label: '全部', value: '' },
            { label: '差评', value: 'bad' },
            { label: '未回复', value: 'unreplied' },
          ]}
        />
      }
    >
      <Typography.Paragraph type="secondary">
        订单完成后 30 天内买家可以评价，评价和你的回复都会公开显示在店铺页，影响买家选店。每条评价只能回复一次。
      </Typography.Paragraph>
      <Table
        rowKey="id"
        columns={columns}
        dataSource={list.items}
        loading={list.loading}
        pagination={false}
        locale={{ emptyText: filter === 'bad' ? '没有差评' : filter === 'unreplied' ? '评价都回复过了' : '还没有评价' }}
      />
      <LoadMore list={list} />
      <ReplyModal review={replying} onClose={() => setReplying(null)} onDone={list.reload} />
    </Card>
  )
}

function ReplyModal({ review, onClose, onDone }: { review: Review | null; onClose: () => void; onDone: () => void }) {
  const { api } = useTenant()
  const { message } = App.useApp()
  const [text, setText] = useState('')
  const [busy, setBusy] = useState(false)

  const ok = async () => {
    if (!review) return
    if (!text.trim()) return message.warning('请填写回复')
    setBusy(true)
    try {
      const r = await api.replyReview(review.id, text.trim())
      if (r.reply.includes(CONTACT_HIDDEN)) message.warning('已回复，回复里的联系方式已隐藏')
      else message.success('已回复')
      setText('')
      onClose()
      onDone()
    } catch (e) {
      message.error(errMsg(e))
    } finally {
      setBusy(false)
    }
  }

  return (
    <Modal title="回复评价" open={!!review} onCancel={onClose} onOk={ok} okText="回复" okButtonProps={{ loading: busy }} destroyOnHidden>
      {review && (
        <Flex vertical gap={12}>
          <Flex vertical gap={4}>
            <Rate disabled value={review.rating} style={{ fontSize: 14 }} />
            <span>{review.content || '买家没有写内容'}</span>
          </Flex>
          <Input.TextArea rows={3} maxLength={500} value={text} onChange={(e) => setText(e.target.value)} placeholder="例如：感谢支持，欢迎再来" />
          <Typography.Text type="secondary">回复会公开显示在店铺页，只能回复一次，提交后不能修改。</Typography.Text>
        </Flex>
      )}
    </Modal>
  )
}
