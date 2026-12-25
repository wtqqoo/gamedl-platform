import { useState } from 'react'
import { App, Button, DatePicker, Flex, Modal, Select, Typography } from 'antd'
import { DownloadOutlined } from '@ant-design/icons'
import dayjs, { type Dayjs } from 'dayjs'
import { errMsg } from '../format'

// 导出对账表：选日期范围（北京时间，最多 366 天），下载 Excel。
// tenants 给了就能选只导出一个商家（平台后台用）。

type Range = [Dayjs, Dayjs]

const presets = (): { label: string; value: Range }[] => {
  const today = dayjs()
  const lastMonth = today.subtract(1, 'month')
  return [
    { label: '本月', value: [today.startOf('month'), today] },
    { label: '上月', value: [lastMonth.startOf('month'), lastMonth.endOf('month')] },
    { label: '近 30 天', value: [today.subtract(29, 'day'), today] },
    { label: '今年', value: [today.startOf('year'), today] },
  ]
}

export default function ExportButton({
  onExport,
  tenants,
}: {
  onExport: (from: string, to: string, tenantId?: number) => Promise<string>
  tenants?: { id: number; name: string }[]
}) {
  const { message } = App.useApp()
  const [open, setOpen] = useState(false)
  const [range, setRange] = useState<Range>(() => presets()[0].value)
  const [tenant, setTenant] = useState<number | undefined>()
  const [busy, setBusy] = useState(false)

  const tooLong = range[1].diff(range[0], 'day') >= 366

  const run = async () => {
    setBusy(true)
    try {
      const name = await onExport(range[0].format('YYYY-MM-DD'), range[1].format('YYYY-MM-DD'), tenant)
      message.success(`已下载 ${name}`)
      setOpen(false)
    } catch (e) {
      message.error(errMsg(e))
    } finally {
      setBusy(false)
    }
  }

  return (
    <>
      <Button icon={<DownloadOutlined />} onClick={() => setOpen(true)}>
        导出对账表
      </Button>
      <Modal
        title="导出对账表"
        open={open}
        onCancel={() => setOpen(false)}
        okText="下载 Excel"
        cancelText="取消"
        confirmLoading={busy}
        okButtonProps={{ disabled: tooLong }}
        onOk={run}
        destroyOnHidden
      >
        <Flex vertical gap={16} style={{ marginTop: 16 }}>
          <div>
            <Typography.Text type="secondary">日期范围（北京时间）</Typography.Text>
            <DatePicker.RangePicker
              style={{ width: '100%', marginTop: 4 }}
              value={range}
              allowClear={false}
              presets={presets()}
              disabledDate={(d) => d.isAfter(dayjs(), 'day')}
              onChange={(v) => v && v[0] && v[1] && setRange([v[0], v[1]])}
            />
            {tooLong && (
              <Typography.Text type="danger" style={{ fontSize: 12 }}>
                一次最多导出 366 天
              </Typography.Text>
            )}
          </div>
          {tenants && (
            <div>
              <Typography.Text type="secondary">商家</Typography.Text>
              <Select
                style={{ width: '100%', marginTop: 4 }}
                allowClear
                showSearch={{ optionFilterProp: 'label' }}
                placeholder="全部商家"
                value={tenant}
                onChange={setTenant}
                options={tenants.map((t) => ({ value: t.id, label: t.name }))}
              />
            </div>
          )}
          <Typography.Paragraph type="secondary" style={{ fontSize: 12, marginBottom: 0 }}>
            {tenants && !tenant ? '包含汇总、商家汇总、订单和提现四张表。' : '包含汇总（含期初、期末余额）、订单、资金流水和提现四张表。'}
            订单按付款时间算进这段时间；结算、抽佣、退款和提现按入账时间算。
          </Typography.Paragraph>
        </Flex>
      </Modal>
    </>
  )
}
