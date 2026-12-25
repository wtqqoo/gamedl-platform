import { useCallback, useEffect, useState } from 'react'
import { App, Button, Card, Descriptions, Drawer, Flex, Form, Image, Input, InputNumber, Modal, Segmented, Table, Tag, Typography } from 'antd'
import { adminApi, type MerchantApplication } from '../../api'
import { errMsg, fullTime } from '../../format'
import { LoadMore, usePaged } from '../../usePaged'

const STATUS: Record<MerchantApplication['status'], { text: string; color: string }> = {
  pending: { text: '待审核', color: 'orange' },
  approved: { text: '已通过', color: 'green' },
  rejected: { text: '未通过', color: 'default' },
}
const KIND = { boost: '代练', companion: '陪玩', rental: '租号', sale: '卖号' } as const

// 商家入驻申请：用户在 App 里提交。通过时开通商家（申请人是店主），用商家代码建好第一个店铺并开通申请的游戏和业务。
export default function Applications() {
  const [status, setStatus] = useState<MerchantApplication['status'] | ''>('pending')
  const fetchPage = useCallback((before?: number) => adminApi.applications(status, before), [status])
  const list = usePaged(fetchPage)
  const [games, setGames] = useState<Record<number, string>>({})
  const [open, setOpen] = useState<MerchantApplication | null>(null)

  useEffect(() => {
    adminApi
      .games()
      .then((gs) => setGames(Object.fromEntries(gs.map((g) => [g.id, g.name]))))
      .catch(() => {})
  }, [])
  const gameNames = (a: MerchantApplication) => a.game_ids.map((id) => games[id] || `#${id}`).join('、')

  return (
    <Card
      title="入驻申请"
      extra={
        <Segmented
          value={status}
          onChange={(v) => setStatus(v as typeof status)}
          options={[
            { label: '待审核', value: 'pending' },
            { label: '已通过', value: 'approved' },
            { label: '未通过', value: 'rejected' },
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
        columns={[
          { title: '店铺名称', render: (_, a) => <b>{a.shop_name}</b> },
          { title: '联系人', render: (_, a) => `${a.contact_name} · ${a.phone}` },
          { title: '游戏', render: (_, a) => gameNames(a) },
          { title: '业务', render: (_, a) => a.kinds.map((k) => <Tag key={k}>{KIND[k]}</Tag>) },
          { title: '提交时间', render: (_, a) => fullTime(a.created_at) },
          { title: '状态', render: (_, a) => <Tag color={STATUS[a.status].color}>{STATUS[a.status].text}</Tag> },
          {
            title: '操作',
            render: (_, a) => (
              <Button type={a.status === 'pending' ? 'primary' : 'link'} size="small" onClick={() => setOpen(a)}>
                {a.status === 'pending' ? '审核' : '查看'}
              </Button>
            ),
          },
        ]}
      />
      <LoadMore list={list} />
      <ReviewDrawer
        app={open}
        gameNames={open ? gameNames(open) : ''}
        onClose={() => setOpen(null)}
        onDone={() => {
          setOpen(null)
          list.reload()
        }}
      />
    </Card>
  )
}

function ReviewDrawer({ app: a, gameNames, onClose, onDone }: { app: MerchantApplication | null; gameNames: string; onClose: () => void; onDone: () => void }) {
  const { message } = App.useApp()
  const [approving, setApproving] = useState(false)
  const [rejecting, setRejecting] = useState(false)
  const [busy, setBusy] = useState(false)
  const [form] = Form.useForm()
  const [reason, setReason] = useState('')

  const approve = async () => {
    if (!a) return
    const v = await form.validateFields()
    setBusy(true)
    try {
      await adminApi.approveApplication(a.id, {
        code: v.code,
        name: v.name || undefined,
        commission_bps: v.pct === undefined || v.pct === null ? undefined : Math.round(v.pct * 100),
      })
      message.success('已开通商家')
      setApproving(false)
      onDone()
    } catch (e) {
      message.error(errMsg(e))
    } finally {
      setBusy(false)
    }
  }
  const reject = async () => {
    if (!a) return
    setBusy(true)
    try {
      await adminApi.rejectApplication(a.id, reason)
      message.success('已拒绝，申请人会收到通知')
      setRejecting(false)
      setReason('')
      onDone()
    } catch (e) {
      message.error(errMsg(e))
    } finally {
      setBusy(false)
    }
  }

  return (
    <Drawer
      title={a ? `入驻申请：${a.shop_name}` : ''}
      open={!!a}
      onClose={onClose}
      size={600}
      extra={
        a?.status === 'pending' && (
          <Flex gap={8}>
            <Button danger onClick={() => setRejecting(true)}>
              不通过
            </Button>
            <Button
              type="primary"
              onClick={() => {
                form.resetFields()
                form.setFieldsValue({ name: a.shop_name })
                setApproving(true)
              }}
            >
              通过并开通
            </Button>
          </Flex>
        )
      }
    >
      {a && (
        <Flex vertical gap={16}>
          <Descriptions
            column={1}
            bordered
            size="small"
            items={[
              { label: '店铺名称', children: a.shop_name },
              { label: '联系人', children: a.contact_name },
              { label: '手机号', children: <Typography.Text copyable>{a.phone}</Typography.Text> },
              { label: '主营游戏', children: gameNames },
              { label: '业务', children: a.kinds.map((k) => <Tag key={k}>{KIND[k]}</Tag>) },
              { label: '介绍', children: a.intro || <Typography.Text type="secondary">没有填</Typography.Text> },
              { label: '提交时间', children: fullTime(a.created_at) },
              { label: '状态', children: <Tag color={STATUS[a.status].color}>{STATUS[a.status].text}</Tag> },
              ...(a.status === 'rejected' ? [{ label: '不通过理由', children: a.reject_reason }] : []),
              ...(a.status === 'approved' ? [{ label: '开通的商家', children: <a href={`/t/${a.tenant_id}`}>进入商家后台</a> }] : []),
            ]}
          />
          <div>
            <Typography.Title level={5}>资质图片</Typography.Title>
            {a.images.length ? (
              <Image.PreviewGroup>
                <Flex gap={8} wrap>
                  {a.images.map((src) => (
                    <Image key={src} src={src} width={96} height={96} style={{ objectFit: 'cover', borderRadius: 8 }} />
                  ))}
                </Flex>
              </Image.PreviewGroup>
            ) : (
              <Typography.Text type="secondary">没有上传</Typography.Text>
            )}
          </div>
        </Flex>
      )}

      <Modal title="通过并开通商家" open={approving} onCancel={() => setApproving(false)} onOk={approve} okText="开通" okButtonProps={{ loading: busy }}>
        <Form form={form} layout="vertical" requiredMark={false}>
          <Form.Item
            name="code"
            label="商家代码"
            extra="也是第一个店铺的地址，只能用小写字母、数字和短横线，开通后不能改"
            rules={[{ required: true, pattern: /^[a-z0-9][a-z0-9-]{2,31}$/, message: '3 到 32 位小写字母、数字和短横线' }]}
          >
            <Input placeholder="例如 xiaoli" maxLength={32} />
          </Form.Item>
          <Form.Item name="name" label="商家名称">
            <Input maxLength={128} />
          </Form.Item>
          <Form.Item name="pct" label="抽佣" extra="不填用平台默认抽佣">
            <InputNumber min={0} max={100} step={0.5} precision={2} suffix="%" style={{ width: 160 }} />
          </Form.Item>
        </Form>
      </Modal>
      <Modal title="不通过" open={rejecting} onCancel={() => setRejecting(false)} onOk={reject} okText="确定" okButtonProps={{ loading: busy, danger: true, disabled: !reason.trim() }}>
        <Input.TextArea value={reason} onChange={(e) => setReason(e.target.value)} maxLength={200} rows={3} placeholder="会发给申请人，例如：请补充身份证照片" />
      </Modal>
    </Drawer>
  )
}
