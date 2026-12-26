import { useCallback, useEffect, useState } from 'react'
import { App, Avatar, Button, Card, Drawer, Flex, Form, Input, InputNumber, Select, Space, Switch, Table, Tag, Typography } from 'antd'
import { PlusOutlined } from '@ant-design/icons'
import { adminApi, type Game } from '../../api'
import { errMsg } from '../../format'
import { ImageUpload } from '../../components/ImageUpload'

type AdminGame = Game & { icon_url: string; active: boolean; sort: number }

export default function Games() {
  const { message } = App.useApp()
  const [list, setList] = useState<AdminGame[]>([])
  const [loading, setLoading] = useState(true)
  const [editing, setEditing] = useState<AdminGame | 'new' | null>(null)
  const [busy, setBusy] = useState(false)
  const [form] = Form.useForm()

  const load = useCallback(async () => {
    setLoading(true)
    try {
      setList(await adminApi.games())
    } catch (e) {
      message.error(errMsg(e))
    } finally {
      setLoading(false)
    }
  }, [message])
  useEffect(() => {
    load()
  }, [load])

  useEffect(() => {
    if (!editing) return
    form.resetFields()
    if (editing === 'new') form.setFieldsValue({ active: true, sort: 0, servers: [], ranks: [] })
    else form.setFieldsValue({ ...editing, servers: editing.attrs?.servers || [], ranks: editing.attrs?.ranks || [] })
  }, [editing, form])

  const save = async () => {
    const v = await form.validateFields()
    const body = { name: v.name, icon_url: v.icon_url || '', active: v.active, sort: v.sort || 0, attrs: { servers: v.servers, ranks: v.ranks } }
    setBusy(true)
    try {
      if (editing === 'new') await adminApi.createGame({ ...body, code: v.code })
      else await adminApi.updateGame((editing as AdminGame).id, body)
      message.success('已保存')
      setEditing(null)
      load()
    } catch (e) {
      message.error(errMsg(e))
    } finally {
      setBusy(false)
    }
  }

  return (
    <Card
      title="游戏目录"
      extra={
        <Button type="primary" icon={<PlusOutlined />} onClick={() => setEditing('new')}>
          新增游戏
        </Button>
      }
    >
      <Typography.Paragraph type="secondary">平台统一维护游戏、区服和段位，商家只能从这里选择游戏上架。段位从低到高排列，代练按段计价。</Typography.Paragraph>
      <Table
        rowKey="id"
        loading={loading}
        dataSource={list}
        pagination={false}
        columns={[
          {
            title: '游戏',
            render: (_, g) => (
              <Flex gap={12} align="center">
                <Avatar shape="square" size={36} src={g.icon_url || undefined}>
                  {g.name.slice(0, 1)}
                </Avatar>
                <Flex vertical>
                  <span>{g.name}</span>
                  <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                    {g.code}
                  </Typography.Text>
                </Flex>
              </Flex>
            ),
          },
          { title: '区服', render: (_, g) => (g.attrs?.servers || []).join('、') || '无' },
          { title: '段位（低到高）', render: (_, g) => <Flex wrap gap={4}>{(g.attrs?.ranks || []).map((r) => <Tag key={r}>{r}</Tag>)}</Flex> },
          { title: '排序', dataIndex: 'sort', align: 'right' },
          { title: '状态', render: (_, g) => (g.active ? <Tag color="success">上架</Tag> : <Tag>下架</Tag>) },
          {
            title: '操作',
            render: (_, g) => (
              <Button type="link" size="small" onClick={() => setEditing(g)}>
                编辑
              </Button>
            ),
          },
        ]}
      />
      <Drawer
        title={editing === 'new' ? '新增游戏' : '编辑游戏'}
        open={!!editing}
        onClose={() => setEditing(null)}
        size={520}
        extra={
          <Space>
            <Button onClick={() => setEditing(null)}>取消</Button>
            <Button type="primary" loading={busy} onClick={save}>
              保存
            </Button>
          </Space>
        }
      >
        <Form form={form} layout="vertical" requiredMark={false}>
          {editing === 'new' && (
            <Form.Item name="code" label="游戏代码" extra="用在买家端地址里，例如 wzry，新增后不能改" rules={[{ required: true, pattern: /^[a-z0-9-]{2,32}$/, message: '2 到 32 位小写字母、数字或短横线' }]}>
              <Input />
            </Form.Item>
          )}
          <Form.Item name="name" label="名称" rules={[{ required: true, message: '请填写游戏名称' }]}>
            <Input maxLength={30} />
          </Form.Item>
          <Form.Item name="icon_url" label="图标" extra="选填，方形图片，显示在买家首页的游戏名前">
            <ImageUpload />
          </Form.Item>
          <Form.Item name="servers" label="区服" extra="输入后按回车添加，没有区服可以不填">
            <Select mode="tags" open={false} placeholder="例如 微信区、QQ区" />
          </Form.Item>
          <Form.Item
            name="ranks"
            label="段位（从低到高）"
            extra="按从低到高的顺序输入，每个后按回车。商家按段名定价，改名会让已有定价失效，新增段位不影响已有定价。"
            rules={[{ required: true, type: 'array', min: 2, message: '至少两个段位' }]}
          >
            <Select mode="tags" open={false} placeholder="例如 青铜、白银、黄金" />
          </Form.Item>
          <Flex gap={16}>
            <Form.Item name="sort" label="排序（大的在前）" style={{ flex: 1 }}>
              <InputNumber style={{ width: '100%' }} />
            </Form.Item>
            <Form.Item name="active" label="上架" valuePropName="checked" style={{ flex: 1 }}>
              <Switch />
            </Form.Item>
          </Flex>
        </Form>
      </Drawer>
    </Card>
  )
}
