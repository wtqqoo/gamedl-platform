import { useCallback, useEffect, useState } from 'react'
import { Navigate } from 'react-router'
import { Alert, App, Button, Card, Collapse, Descriptions, Flex, Form, Input, Popconfirm, Space, Switch, Table, Tag, Tooltip, Typography } from 'antd'
import { useTenant } from '../../layouts/TenantLayout'
import type { WebhookSettings } from '../../api'
import { errMsg, time } from '../../format'
import { playChime, setSoundEnabled, soundEnabled } from '../../components/NoticeBell'
import ShopGreetings from '../../components/ShopGreetings'

const PLATFORM = { wecom: '企业微信', dingtalk: '钉钉', feishu: '飞书' }

const PUSH_STATUS = {
  sent: { color: 'success', text: '已发送' },
  pending: { color: 'warning', text: '等待重试' },
  failed: { color: 'error', text: '发送失败' },
}

// 怎么拿到机器人地址。钉钉、飞书要加自定义关键词，消息里一定带着它。
function HowTo({ keyword }: { keyword: string }) {
  const steps = (list: string[]) => (
    <ol style={{ margin: 0, paddingInlineStart: 20, lineHeight: 1.9 }}>
      {list.map((s) => (
        <li key={s}>{s}</li>
      ))}
    </ol>
  )
  return (
    <Collapse
      size="small"
      items={[
        {
          key: 'wecom',
          label: '企业微信',
          children: steps([
            '在电脑版企业微信打开要接收提醒的群，点右上角的“…”',
            '选“消息推送”（有的版本叫“群机器人”），点“添加”，新建一个机器人',
            '复制机器人的 Webhook 地址，粘贴到上面',
          ]),
        },
        {
          key: 'dingtalk',
          label: '钉钉',
          children: steps([
            '打开要接收提醒的群，进入“群设置”，选“机器人”，添加一个“自定义”机器人',
            `安全设置选“自定义关键词”，填“${keyword}”；不要勾选“加签”和“IP 地址（段）”`,
            '完成后复制 Webhook 地址，粘贴到上面',
          ]),
        },
        {
          key: 'feishu',
          label: '飞书',
          children: steps([
            '打开要接收提醒的群，进入“设置”，选“群机器人”，添加“自定义机器人”',
            `如果要开安全设置，只开“自定义关键词”，填“${keyword}”；不要开“签名校验”和“IP 白名单”`,
            '复制 Webhook 地址，粘贴到上面',
          ]),
        },
      ]}
    />
  )
}

export default function NotifySettings() {
  const { can } = useTenant()
  return can('admin') ? <Settings /> : <Navigate to="../orders" replace />
}

function Settings() {
  const { api } = useTenant()
  const { message } = App.useApp()
  const [s, setS] = useState<WebhookSettings | null>(null)
  const [editing, setEditing] = useState(false)
  const [saving, setSaving] = useState(false)
  const [testing, setTesting] = useState(false)
  const [err, setErr] = useState('')
  const [sound, setSound] = useState(soundEnabled)
  const [form] = Form.useForm<{ url: string }>()

  const load = useCallback(async () => {
    try {
      setS(await api.webhook())
    } catch (e) {
      message.error(errMsg(e))
    }
  }, [api, message])
  useEffect(() => {
    load()
  }, [load])

  const save = async ({ url }: { url: string }) => {
    setSaving(true)
    setErr('')
    try {
      setS(await api.saveWebhook(url.trim()))
      setEditing(false)
      form.resetFields()
      message.success('已保存，群里应该收到了一条测试消息')
    } catch (e) {
      setErr(errMsg(e))
    } finally {
      setSaving(false)
    }
  }

  const test = async () => {
    setTesting(true)
    setErr('')
    try {
      await api.testWebhook()
      message.success('测试消息已发出，去群里看看')
    } catch (e) {
      setErr(errMsg(e))
    } finally {
      setTesting(false)
    }
  }

  const remove = async () => {
    try {
      await api.removeWebhook()
      message.success('已关闭群推送')
      load()
    } catch (e) {
      message.error(errMsg(e))
    }
  }

  const showForm = s && (!s.configured || editing)

  return (
    <Flex vertical gap={16}>
      <Card title="群机器人推送" loading={!s}>
        <Typography.Paragraph type="secondary">
          有新订单、买家申诉、退款、订单完成时，自动发消息到你的企业微信、钉钉或飞书群。店里的人在群里就能看到，不用一直开着后台。
        </Typography.Paragraph>

        {s?.configured && !editing && (
          <>
            <Descriptions
              size="small"
              column={1}
              style={{ marginBottom: 16 }}
              items={[
                { label: '状态', children: <Tag color="success">已开启</Tag> },
                { label: '群机器人', children: s.platform ? PLATFORM[s.platform] : '-' },
                { label: '地址', children: <span className="num">{s.url_masked}</span> },
                { label: '设置时间', children: time(s.updated_at) },
              ]}
            />
            <Space wrap>
              <Button loading={testing} onClick={test}>
                发测试消息
              </Button>
              <Button onClick={() => setEditing(true)}>更换地址</Button>
              <Popconfirm title="关闭后不再推送到群里，确定吗？" okText="关闭" cancelText="取消" onConfirm={remove}>
                <Button danger>关闭推送</Button>
              </Popconfirm>
            </Space>
          </>
        )}

        {showForm && (
          <Form form={form} layout="vertical" onFinish={save} style={{ maxWidth: 640 }}>
            <Form.Item
              name="url"
              label="机器人 Webhook 地址"
              rules={[
                { required: true, message: '请粘贴机器人地址' },
                { pattern: /^\s*https:\/\//, message: '地址以 https:// 开头' },
              ]}
              extra="保存时会先往群里发一条测试消息，发成功了才保存"
            >
              <Input placeholder="https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=..." allowClear autoComplete="off" />
            </Form.Item>
            <Space>
              <Button type="primary" htmlType="submit" loading={saving}>
                保存并发测试消息
              </Button>
              {editing && (
                <Button
                  onClick={() => {
                    setEditing(false)
                    setErr('')
                  }}
                >
                  取消
                </Button>
              )}
            </Space>
          </Form>
        )}

        {err && <Alert type="error" showIcon title={err} style={{ marginTop: 16, maxWidth: 640 }} />}

        {showForm && (
          <div style={{ marginTop: 24, maxWidth: 640 }}>
            <Typography.Text strong>怎么获取机器人地址</Typography.Text>
            <div style={{ marginTop: 8 }}>
              <HowTo keyword={s.keyword} />
            </div>
          </div>
        )}
      </Card>

      {s && s.recent.length > 0 && (
        <Card title="最近推送" styles={{ body: { paddingTop: 8 } }}>
          <Table
            rowKey="id"
            size="small"
            pagination={false}
            dataSource={s.recent}
            scroll={{ x: 560 }}
            columns={[
              { title: '时间', width: 110, render: (_, p) => <span className="num">{time(p.created_at)}</span> },
              {
                title: '内容',
                render: (_, p) => {
                  const [head, ...rest] = p.text.replace(/^【[^】]*】/, '').split('\n')
                  return (
                    <Tooltip title={<span style={{ whiteSpace: 'pre-line' }}>{rest.join('\n')}</span>}>
                      <span>{head}</span>
                    </Tooltip>
                  )
                },
              },
              {
                title: '状态',
                width: 120,
                render: (_, p) => {
                  const st = PUSH_STATUS[p.status]
                  const tag = <Tag color={st.color}>{st.text}</Tag>
                  return p.last_error ? <Tooltip title={`第 ${p.attempts} 次：${p.last_error}`}>{tag}</Tooltip> : tag
                },
              },
            ]}
          />
        </Card>
      )}

      <Card title="后台提醒">
        <Typography.Paragraph type="secondary">
          后台页面开着时，右上角的铃铛显示未读消息；来了新消息会在右下角弹出提示，浏览器标签页的标题前面也会显示未读数。关掉页面就收不到，所以建议同时开启群机器人推送。
        </Typography.Paragraph>
        <Space>
          <Switch
            checked={sound}
            onChange={(v) => {
              setSound(v)
              setSoundEnabled(v)
              if (v) playChime()
            }}
          />
          <span>新消息提示音</span>
          <Button type="link" onClick={playChime}>
            试听
          </Button>
        </Space>
        <Typography.Paragraph type="secondary" style={{ fontSize: 12, marginTop: 8, marginBottom: 0 }}>
          提示音只在这台电脑的这个浏览器上生效。浏览器要求先在页面上点一下才能出声。
        </Typography.Paragraph>
      </Card>
      <ShopGreetings />
    </Flex>
  )
}
