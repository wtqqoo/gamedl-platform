import { useCallback, useEffect, useState } from 'react'
import { App, Badge, Button, Card, Descriptions, Drawer, Flex, Form, Image, Input, Modal, Radio, Segmented, Space, Table, Tag, Typography } from 'antd'
import { adminApi, type Report, type ReportAction } from '../../api'
import { errMsg, fullTime } from '../../format'
import { LoadMore, usePaged } from '../../usePaged'

// 举报处理：买家举报店铺、商品或评价，平台核实后处理（可下架商品、隐藏评价）或驳回。
// 同一个对象的待处理举报一起结案；举报人会收到结果，下架或隐藏时商家也会收到通知。

const TARGET: Record<Report['target_type'], string> = { shop: '店铺', item: '商品', review: '评价' }
const STATUS: Record<Report['status'], { text: string; color: string }> = {
  pending: { text: '待处理', color: 'orange' },
  resolved: { text: '已处理', color: 'green' },
  dismissed: { text: '已驳回', color: 'default' },
}
const ACTION: Record<string, string> = { item_off: '下架商品', review_hide: '隐藏评价' }

export default function Reports() {
  const [status, setStatus] = useState<'' | 'pending' | 'handled'>('pending')
  const [pending, setPending] = useState(0)
  const [reasons, setReasons] = useState<Record<string, string>>({})
  const [open, setOpen] = useState<Report | null>(null)
  const fetchPage = useCallback(
    async (before?: number) => {
      const r = await adminApi.reports(status, before)
      setPending(r.pending)
      setReasons(r.reasons)
      return r
    },
    [status],
  )
  const list = usePaged(fetchPage)

  return (
    <Card
      title="举报处理"
      extra={
        <Segmented
          value={status}
          onChange={(v) => setStatus(v as typeof status)}
          options={[
            {
              value: 'pending',
              label: (
                <Space size={4}>
                  待处理
                  <Badge count={pending} size="small" />
                </Space>
              ),
            },
            { value: 'handled', label: '已处理' },
            { value: '', label: '全部' },
          ]}
        />
      }
    >
      <Table
        rowKey="id"
        loading={list.loading}
        dataSource={list.items}
        pagination={false}
        locale={{ emptyText: status === 'pending' ? '没有待处理的举报' : '没有举报' }}
        columns={[
          {
            title: '举报对象',
            render: (_, r) => (
              <Space>
                <Tag>{TARGET[r.target_type]}</Tag>
                <Typography.Text ellipsis style={{ maxWidth: 280 }}>
                  {r.target_title}
                </Typography.Text>
              </Space>
            ),
          },
          { title: '店铺', dataIndex: 'shop_name' },
          { title: '原因', render: (_, r) => reasons[r.reason] || r.reason },
          { title: '举报人', dataIndex: 'reporter_phone', className: 'num' },
          { title: '时间', render: (_, r) => fullTime(r.created_at) },
          { title: '状态', render: (_, r) => <Tag color={STATUS[r.status].color}>{STATUS[r.status].text}</Tag> },
          {
            title: '操作',
            render: (_, r) => (
              <Button type="link" size="small" onClick={() => setOpen(r)}>
                {r.status === 'pending' ? '处理' : '查看'}
              </Button>
            ),
          },
        ]}
      />
      <LoadMore list={list} />
      <ReportDrawer report={open} reasons={reasons} onClose={() => setOpen(null)} onDone={list.reload} />
    </Card>
  )
}

function ReportDrawer({ report, reasons, onClose, onDone }: { report: Report | null; reasons: Record<string, string>; onClose: () => void; onDone: () => void }) {
  const { message } = App.useApp()
  const [mode, setMode] = useState<'resolved' | 'dismissed' | null>(null)
  const [busy, setBusy] = useState(false)
  const [form] = Form.useForm()
  useEffect(() => {
    if (mode) form.resetFields()
  }, [mode, form])

  const r = report
  const actions: { value: ReportAction; label: string }[] = [{ value: '', label: '只结案，不做处理' }]
  if (r?.target_type === 'item') actions.push({ value: 'item_off', label: '下架这个商品' })
  if (r?.target_type === 'review') actions.push({ value: 'review_hide', label: '隐藏这条评价' })

  const submit = async () => {
    if (!r || !mode) return
    const v = await form.validateFields().catch(() => null) // 校验没过时表单自己会提示
    if (!v) return
    setBusy(true)
    try {
      await adminApi.handleReport(r.id, { result: mode, action: mode === 'resolved' ? v.action || '' : '', note: (v.note || '').trim() })
      message.success(mode === 'resolved' ? '已处理，已通知举报人' : '已驳回，已通知举报人')
      setMode(null)
      onClose()
      onDone()
    } catch (e) {
      message.error(errMsg(e))
    } finally {
      setBusy(false)
    }
  }

  return (
    <Drawer
      open={!!r}
      onClose={onClose}
      size={560}
      title={r ? `举报${TARGET[r.target_type]}：${r.target_title}` : ''}
      extra={
        r?.status === 'pending' && (
          <Space>
            <Button onClick={() => setMode('dismissed')}>驳回</Button>
            <Button type="primary" onClick={() => setMode('resolved')}>
              处理
            </Button>
          </Space>
        )
      }
    >
      {r && (
        <Flex vertical gap={24}>
          <Descriptions
            column={1}
            bordered
            size="small"
            items={[
              { label: '举报对象', children: `${TARGET[r.target_type]} #${r.target_id}` },
              { label: '举报时的内容', children: r.target_title },
              { label: '店铺', children: r.shop_name },
              { label: '原因', children: reasons[r.reason] || r.reason },
              { label: '补充说明', children: r.detail || '—' },
              { label: '举报人', children: <Typography.Text copyable>{r.reporter_phone}</Typography.Text> },
              { label: '举报时间', children: fullTime(r.created_at) },
              { label: '状态', children: <Tag color={STATUS[r.status].color}>{STATUS[r.status].text}</Tag> },
              ...(r.status !== 'pending'
                ? [
                    { label: '处理', children: [ACTION[r.action], r.note].filter(Boolean).join('；') || '—' },
                    { label: '处理时间', children: fullTime(r.handled_at) },
                  ]
                : []),
            ]}
          />
          <Flex vertical gap={8}>
            <Typography.Text strong>截图</Typography.Text>
            {r.images.length ? (
              <Image.PreviewGroup>
                <Space wrap>
                  {r.images.map((u) => (
                    <Image key={u} src={u} width={96} height={96} style={{ objectFit: 'cover', borderRadius: 8 }} />
                  ))}
                </Space>
              </Image.PreviewGroup>
            ) : (
              <Typography.Text type="secondary">没有截图</Typography.Text>
            )}
          </Flex>
          {r.target_type === 'shop' && (
            <Typography.Text type="secondary">举报店铺不会自动关店。情节严重的，到“商家”里暂停这个商家。</Typography.Text>
          )}
        </Flex>
      )}
      <Modal
        open={!!mode}
        title={mode === 'resolved' ? '处理举报' : '驳回举报'}
        okText={mode === 'resolved' ? '确认处理' : '驳回'}
        onOk={submit}
        okButtonProps={{ loading: busy }}
        onCancel={() => setMode(null)}
      >
        <Form form={form} layout="vertical" requiredMark={false} initialValues={{ action: actions[actions.length - 1].value }}>
          {mode === 'resolved' && (
            <Form.Item name="action" label="处理方式">
              <Radio.Group options={actions} />
            </Form.Item>
          )}
          <Form.Item
            name="note"
            label={mode === 'resolved' ? '说明（选填，会告诉举报人和商家）' : '驳回原因（会告诉举报人）'}
            rules={mode === 'dismissed' ? [{ required: true, whitespace: true, message: '请写驳回原因' }] : []}
          >
            <Input.TextArea rows={3} maxLength={200} showCount />
          </Form.Item>
          <Typography.Text type="secondary">同一个对象的其他待处理举报会一起结案。</Typography.Text>
        </Form>
      </Modal>
    </Drawer>
  )
}
