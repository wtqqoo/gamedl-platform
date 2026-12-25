import { useCallback, useEffect, useState } from 'react'
import { App, Button, Card, Popconfirm, Table, Typography } from 'antd'
import { useTenant } from '../layouts/TenantLayout'
import type { BlockedBuyer } from '../api'
import { errMsg, fullTime } from '../format'

// 成员页下面的“拉黑的买家”：在订单详情里拉黑，这里查看和取消。
export default function BlockedBuyers() {
  const { api } = useTenant()
  const { message } = App.useApp()
  const [list, setList] = useState<BlockedBuyer[]>([])
  const [loading, setLoading] = useState(true)

  const load = useCallback(async () => {
    setLoading(true)
    try {
      setList(await api.blockedBuyers())
    } catch (e) {
      message.error(errMsg(e))
    } finally {
      setLoading(false)
    }
  }, [api, message])
  useEffect(() => {
    load()
  }, [load])

  const unblock = async (b: BlockedBuyer) => {
    try {
      await api.unblockBuyer(b.buyer_id)
      message.success('已取消拉黑')
      load()
    } catch (e) {
      message.error(errMsg(e))
    }
  }

  return (
    <Card title="拉黑的买家">
      <Typography.Paragraph type="secondary">
        在订单详情里可以拉黑买家。被拉黑的买家不能再在本店下单，看到的是“这家店暂时不接你的订单”；已有的订单照常进行。
      </Typography.Paragraph>
      <Table
        rowKey="buyer_id"
        loading={loading}
        dataSource={list}
        pagination={false}
        locale={{ emptyText: '没有拉黑的买家' }}
        columns={[
          {
            title: '买家',
            render: (_, b) => b.display_name || `买家 ${b.buyer_id}`,
          },
          {
            title: '拉黑时的订单',
            render: (_, b) => (
              <>
                <div>{b.order_title}</div>
                <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                  {b.order_no}
                </Typography.Text>
              </>
            ),
          },
          {
            title: '备注',
            render: (_, b) => b.note || <Typography.Text type="secondary">-</Typography.Text>,
          },
          { title: '拉黑时间', render: (_, b) => fullTime(b.created_at) },
          {
            title: '操作',
            render: (_, b) => (
              <Popconfirm title="取消拉黑后对方又能在本店下单。" onConfirm={() => unblock(b)}>
                <Button type="link" size="small">
                  取消拉黑
                </Button>
              </Popconfirm>
            ),
          },
        ]}
      />
    </Card>
  )
}
