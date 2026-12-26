import { useEffect, useState } from 'react'
import { App, Button, Flex, InputNumber, Space, Typography } from 'antd'
import { useTenant } from '../layouts/TenantLayout'
import { errMsg } from '../format'

// 打手页上方的接单上限：每个打手同时最多做几单。只限打手自己接单，店铺派单不受限。
export default function BoosterLimit() {
  const { api, can } = useTenant()
  const { message } = App.useApp()
  const [saved, setSaved] = useState<number | null>(null)
  const [value, setValue] = useState<number | null>(0)
  const [editing, setEditing] = useState(false)
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    api
      .boosterSettings()
      .then((s) => {
        setSaved(s.max_active)
        setValue(s.max_active)
      })
      .catch((e) => message.error(errMsg(e)))
  }, [api, message])

  const save = async () => {
    setBusy(true)
    try {
      const s = await api.setBoosterSettings({ max_active: value || 0 })
      setSaved(s.max_active)
      setEditing(false)
      message.success(s.max_active ? `已设置：每人同时最多 ${s.max_active} 单` : '已取消接单上限')
    } catch (e) {
      message.error(errMsg(e))
    } finally {
      setBusy(false)
    }
  }

  if (saved === null) return null
  return (
    <Flex align="center" gap={8} wrap style={{ marginBottom: 16 }}>
      <Typography.Text>接单上限：</Typography.Text>
      {editing ? (
        <Space>
          <InputNumber min={0} max={50} value={value} onChange={setValue} suffix="单" style={{ width: 110 }} />
          <Button type="primary" size="small" loading={busy} onClick={save}>
            保存
          </Button>
          <Button size="small" onClick={() => (setEditing(false), setValue(saved))}>
            取消
          </Button>
        </Space>
      ) : (
        <>
          <Typography.Text strong>{saved ? `每人同时最多 ${saved} 单` : '不限'}</Typography.Text>
          {can('admin') && (
            <Button type="link" size="small" onClick={() => setEditing(true)}>
              修改
            </Button>
          )}
        </>
      )}
      <Typography.Text type="secondary" style={{ fontSize: 12 }}>
        打手手上代练中、陪玩中的单到了上限就不能再接新单；店铺派单不受限。填 0 表示不限。
      </Typography.Text>
    </Flex>
  )
}
