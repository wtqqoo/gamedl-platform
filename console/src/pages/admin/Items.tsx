import { useCallback, useState } from 'react'
import { App, Button, Card, Flex, Form, Input, Modal, Segmented, Select, Table, Tag, Tooltip, Typography } from 'antd'
import { adminApi, type AdminItem, type AdminItemQuery } from '../../api'
import { errMsg, fullTime, kindName, yuan } from '../../format'
import { LoadMore, usePaged } from '../../usePaged'

const price = (it: AdminItem) => {
  if (it.kind === 'sale') return `${yuan(it.price_cents)} 一口价`
  if (it.kind !== 'boost') return `${yuan(it.hour_price_cents)} 每小时${it.kind === 'rental' ? `，押金 ${yuan(it.deposit_cents)}` : ''}`
  const v = Object.values(it.step_prices || {})
  return v.length ? `${yuan(Math.min(...v))} 到 ${yuan(Math.max(...v))}` : '未定价'
}

// 商品巡查：全平台的商品，可以下架违规商品并写明原因。下架后商家能看到原因、能修改，但不能自己重新上架；
// 改好后在这里恢复，恢复后商品仍是未上架，由商家自己打开。
export default function AdminItems() {
  const { message, modal } = App.useApp()
  const [q, setQ] = useState<AdminItemQuery>({ status: '' })
  const fetchPage = useCallback((before?: number) => adminApi.items(q, before), [q])
  const list = usePaged(fetchPage)
  const [blocking, setBlocking] = useState<AdminItem | null>(null)

  const unblock = (it: AdminItem) =>
    modal.confirm({
      title: `恢复“${it.title}”？`,
      content: '恢复后商品仍是未上架，商家确认改好后自己打开。',
      okText: '恢复',
      onOk: async () => {
        try {
          await adminApi.unblockItem(it.id)
          message.success('已恢复')
          list.reload()
        } catch (e) {
          message.error(errMsg(e))
        }
      },
    })

  return (
    <Card
      title="商品巡查"
      extra={
        <Flex gap={12} wrap>
          <Input.Search placeholder="搜商品标题" allowClear style={{ width: 200 }} onSearch={(keyword) => setQ((c) => ({ ...c, keyword }))} />
          <Select
            style={{ width: 110 }}
            value={q.kind || ''}
            onChange={(kind: AdminItemQuery['kind']) => setQ((c) => ({ ...c, kind }))}
            options={[{ value: '', label: '全部类型' }, ...(['boost', 'companion', 'rental', 'sale'] as const).map((k) => ({ value: k, label: kindName(k) }))]}
          />
          <Segmented
            value={q.status || ''}
            onChange={(v) => setQ((c) => ({ ...c, status: v as AdminItemQuery['status'] }))}
            options={[
              { label: '全部', value: '' },
              { label: '上架中', value: 'active' },
              { label: '已下架', value: 'blocked' },
            ]}
          />
        </Flex>
      }
    >
      <Table
        rowKey="id"
        loading={list.loading}
        dataSource={list.items}
        pagination={false}
        columns={[
          {
            title: '商品',
            render: (_, it) => (
              <Flex vertical>
                <span>{it.title}</span>
                <Typography.Text type="secondary" style={{ fontSize: 12 }} ellipsis={{ tooltip: it.description }}>
                  {it.description}
                </Typography.Text>
              </Flex>
            ),
          },
          { title: '类型', render: (_, it) => <Tag color={{ boost: 'blue', companion: 'purple', rental: 'gold', sale: 'cyan' }[it.kind]}>{kindName(it.kind)}</Tag> },
          {
            title: '商家和店铺',
            render: (_, it) => (
              <Flex vertical>
                <span>{it.tenant_name}</span>
                <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                  {it.shop_name} · {it.game_name}
                </Typography.Text>
              </Flex>
            ),
          },
          { title: '价格', render: (_, it) => <span className="num">{price(it)}</span> },
          { title: '发布时间', render: (_, it) => fullTime(it.created_at) },
          {
            title: '状态',
            render: (_, it) =>
              it.blocked ? (
                <Tooltip title={it.blocked_reason}>
                  <Tag color="red">已下架</Tag>
                </Tooltip>
              ) : it.sold ? (
                <Tag>已售出</Tag>
              ) : it.active ? (
                <Tag color="green">上架中</Tag>
              ) : (
                <Tag>商家未上架</Tag>
              ),
          },
          {
            title: '操作',
            render: (_, it) =>
              it.blocked ? (
                <Button type="link" size="small" onClick={() => unblock(it)}>
                  恢复
                </Button>
              ) : (
                <Button type="link" size="small" danger onClick={() => setBlocking(it)}>
                  下架
                </Button>
              ),
          },
        ]}
      />
      <LoadMore list={list} />
      <BlockModal
        item={blocking}
        onClose={() => setBlocking(null)}
        onDone={() => {
          setBlocking(null)
          list.reload()
        }}
      />
    </Card>
  )
}

function BlockModal({ item, onClose, onDone }: { item: AdminItem | null; onClose: () => void; onDone: () => void }) {
  const { message } = App.useApp()
  const [form] = Form.useForm<{ reason: string }>()
  const [busy, setBusy] = useState(false)
  const submit = async () => {
    const { reason } = await form.validateFields()
    setBusy(true)
    try {
      await adminApi.blockItem(item!.id, reason)
      message.success('已下架')
      form.resetFields()
      onDone()
    } catch (e) {
      message.error(errMsg(e))
    } finally {
      setBusy(false)
    }
  }
  return (
    <Modal title={item ? `下架“${item.title}”` : ''} open={!!item} onCancel={onClose} onOk={submit} okText="下架" okButtonProps={{ danger: true, loading: busy }} destroyOnHidden>
      <Typography.Paragraph type="secondary">
        下架后买家看不到这个商品，已经下的订单照常进行。商家能看到原因、能修改，但不能自己重新上架，改好后在这里恢复。
      </Typography.Paragraph>
      <Form form={form} layout="vertical" requiredMark={false}>
        <Form.Item name="reason" label="下架原因（商家能看到）" rules={[{ required: true, min: 2, message: '请写明下架原因' }]}>
          <Input.TextArea rows={3} maxLength={200} showCount placeholder="例如：标题夸大宣传，请删去“100% 不封号”后联系平台恢复" />
        </Form.Item>
      </Form>
    </Modal>
  )
}
