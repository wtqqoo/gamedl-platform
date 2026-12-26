import { useEffect, useState } from 'react'
import { App, Button, Flex, Popconfirm, Skeleton, Typography } from 'antd'
import { useTenant } from '../layouts/TenantLayout'
import { errMsg } from '../format'

// 打手邀请码：发给打手，对方在 App“我的 → 加入店铺当打手”里输入就加入本店，不用先注册再填手机号。
export default function BoosterInvite() {
  const { api } = useTenant()
  const { message } = App.useApp()
  const [code, setCode] = useState('')
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    api
      .boosterInvite()
      .then((r) => setCode(r.code))
      .catch((e) => message.error(errMsg(e)))
  }, [api, message])

  const reset = async () => {
    setBusy(true)
    try {
      setCode((await api.resetBoosterInvite()).code)
      message.success('已换新码，旧码不能再用')
    } catch (e) {
      message.error(errMsg(e))
    } finally {
      setBusy(false)
    }
  }

  return (
    <Flex vertical gap={8}>
      <Typography.Text strong>邀请码</Typography.Text>
      {code ? (
        <Flex align="center" gap={12} wrap>
          <Typography.Text className="num invite-code" copyable={{ text: code }} style={{ fontSize: 24, letterSpacing: 4 }}>
            {code}
          </Typography.Text>
          <Popconfirm title="换新码后旧码马上作废，已经加入的打手不受影响。" onConfirm={reset}>
            <Button size="small" loading={busy}>
              换新码
            </Button>
          </Popconfirm>
        </Flex>
      ) : (
        <Skeleton.Input active size="small" />
      )}
      <Typography.Text type="secondary">
        把邀请码发给打手，对方在 App“我的 → 加入店铺当打手”里输入就加入本店。码被外传了就换新码，再把不认识的人暂停。
      </Typography.Text>
    </Flex>
  )
}
