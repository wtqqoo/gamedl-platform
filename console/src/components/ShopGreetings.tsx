import { useCallback, useEffect, useState } from 'react'
import { App, Button, Card, Flex, Input, Typography } from 'antd'
import { useTenant } from '../layouts/TenantLayout'
import type { ShopGreeting } from '../api'
import { errMsg, time } from '../format'

const EXAMPLE = '感谢下单！接单后我们会在这里联系你，需要登录验证码时也会在这里说。有问题随时留言。'

// 消息提醒页里的“下单欢迎语”：买家付款后自动以店铺身份发到订单消息。
export default function ShopGreetings() {
  const { api } = useTenant()
  const { message } = App.useApp()
  const [list, setList] = useState<ShopGreeting[] | null>(null)

  const load = useCallback(async () => {
    try {
      setList(await api.greetings())
    } catch (e) {
      message.error(errMsg(e))
    }
  }, [api, message])
  useEffect(() => {
    load()
  }, [load])

  return (
    <Card title="下单欢迎语" loading={!list}>
      <Typography.Paragraph type="secondary">
        买家付款后，自动以店铺身份在订单消息里发这段话，告诉买家接下来怎么沟通。留空就不发。不能写手机号、微信号、QQ 号。
      </Typography.Paragraph>
      <Flex vertical gap={20}>
        {list?.map((g) => (
          <GreetingRow key={g.shop_id} greeting={g} multi={list.length > 1} onSaved={load} />
        ))}
        {list && !list.length && <Typography.Text type="secondary">还没有店铺</Typography.Text>}
      </Flex>
    </Card>
  )
}

function GreetingRow({ greeting, multi, onSaved }: { greeting: ShopGreeting; multi: boolean; onSaved: () => void }) {
  const { api } = useTenant()
  const { message } = App.useApp()
  const [text, setText] = useState(greeting.content)
  const [busy, setBusy] = useState(false)
  useEffect(() => setText(greeting.content), [greeting.content])

  const save = async (content: string) => {
    setBusy(true)
    try {
      await api.setGreeting(greeting.shop_id, content)
      message.success(content.trim() ? '已保存，之后付款的订单会自动发' : '已关闭欢迎语')
      onSaved()
    } catch (e) {
      message.error(errMsg(e))
    } finally {
      setBusy(false)
    }
  }

  return (
    <div>
      {multi && <Typography.Text strong>{greeting.shop_name}</Typography.Text>}
      <Input.TextArea
        value={text}
        onChange={(e) => setText(e.target.value)}
        maxLength={300}
        showCount
        rows={3}
        placeholder={`例如：${EXAMPLE}`}
        style={{ marginTop: multi ? 8 : 0, marginBottom: 20 }}
      />
      <Flex gap={8} align="center">
        <Button type="primary" loading={busy} disabled={text.trim() === greeting.content} onClick={() => save(text)}>
          保存
        </Button>
        {!greeting.content && !text && (
          <Button type="link" onClick={() => setText(EXAMPLE)}>
            用示例
          </Button>
        )}
        {greeting.content && (
          <Button danger type="text" loading={busy} onClick={() => save('')}>
            关闭
          </Button>
        )}
        {greeting.updated_at && (
          <Typography.Text type="secondary" style={{ fontSize: 12 }}>
            {time(greeting.updated_at)} 更新
          </Typography.Text>
        )}
      </Flex>
    </div>
  )
}
