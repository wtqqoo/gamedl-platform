import { useCallback, useEffect, useState } from 'react'
import { App, Button, Card, DatePicker, Drawer, Flex, Form, Image, Input, InputNumber, Popconfirm, Radio, Space, Switch, Table, Tag, Typography } from 'antd'
import { PlusOutlined } from '@ant-design/icons'
import dayjs, { type Dayjs } from 'dayjs'
import { adminApi, type Announcement } from '../../api'
import { ImageUpload } from '../../components/ImageUpload'
import { errMsg, fullTime } from '../../format'

// 公告和横幅：横幅在买家 App 首页轮播；公告按对象显示在买家首页公告条或商家后台顶部。
const AUDIENCE: Record<Announcement['audience'], string> = { buyer: '买家', tenant: '商家', all: '买家和商家' }

function liveState(a: Announcement): { text: string; color: string } {
  const now = Date.now()
  if (!a.active) return { text: '已下线', color: 'default' }
  if (a.starts_at && new Date(a.starts_at).getTime() > now) return { text: '未开始', color: 'blue' }
  if (a.ends_at && new Date(a.ends_at).getTime() <= now) return { text: '已过期', color: 'default' }
  return { text: '显示中', color: 'green' }
}

export default function Announcements() {
  const { message } = App.useApp()
  const [list, setList] = useState<Announcement[]>([])
  const [loading, setLoading] = useState(true)
  const [editing, setEditing] = useState<Announcement | 'new' | null>(null)

  const load = useCallback(async () => {
    setLoading(true)
    try {
      setList(await adminApi.announcements())
    } catch (e) {
      message.error(errMsg(e))
    } finally {
      setLoading(false)
    }
  }, [message])
  useEffect(() => {
    load()
  }, [load])

  const toggle = async (a: Announcement, active: boolean) => {
    try {
      await adminApi.saveAnnouncement(a.id, { ...a, active })
      load()
    } catch (e) {
      message.error(errMsg(e))
    }
  }
  const remove = async (a: Announcement) => {
    try {
      await adminApi.deleteAnnouncement(a.id)
      message.success('已删除')
      load()
    } catch (e) {
      message.error(errMsg(e))
    }
  }

  return (
    <Card
      title="公告和横幅"
      extra={
        <Button type="primary" icon={<PlusOutlined />} onClick={() => setEditing('new')}>
          发布
        </Button>
      }
    >
      <Table
        rowKey="id"
        loading={loading}
        dataSource={list}
        pagination={false}
        locale={{ emptyText: '还没有公告和横幅' }}
        columns={[
          {
            title: '内容',
            render: (_, a) => (
              <Space>
                {a.kind === 'banner' && a.image_url && <Image src={a.image_url} width={96} height={40} style={{ objectFit: 'cover', borderRadius: 6 }} />}
                <Flex vertical>
                  <span>
                    <Tag color={a.kind === 'banner' ? 'purple' : 'cyan'}>{a.kind === 'banner' ? '横幅' : '公告'}</Tag>
                    {a.title}
                  </span>
                  {a.body && (
                    <Typography.Text type="secondary" ellipsis style={{ maxWidth: 360, fontSize: 12 }}>
                      {a.body}
                    </Typography.Text>
                  )}
                </Flex>
              </Space>
            ),
          },
          { title: '显示给', render: (_, a) => AUDIENCE[a.audience] },
          { title: '排序', dataIndex: 'sort', align: 'right' },
          {
            title: '时间',
            render: (_, a) => (
              <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                {a.starts_at || a.ends_at ? `${a.starts_at ? fullTime(a.starts_at) : '立即'} 至 ${a.ends_at ? fullTime(a.ends_at) : '不限'}` : '一直显示'}
              </Typography.Text>
            ),
          },
          {
            title: '状态',
            render: (_, a) => {
              const st = liveState(a)
              return <Tag color={st.color}>{st.text}</Tag>
            },
          },
          { title: '上线', render: (_, a) => <Switch checked={a.active} onChange={(v) => toggle(a, v)} /> },
          {
            title: '操作',
            render: (_, a) => (
              <Space size={0}>
                <Button type="link" size="small" onClick={() => setEditing(a)}>
                  编辑
                </Button>
                <Popconfirm title="删除后不能恢复。只是暂时不显示的话，关掉“上线”就行。" onConfirm={() => remove(a)}>
                  <Button type="link" size="small" danger>
                    删除
                  </Button>
                </Popconfirm>
              </Space>
            ),
          },
        ]}
      />
      <EditDrawer editing={editing} onClose={() => setEditing(null)} onDone={load} />
    </Card>
  )
}

interface FormValues {
  kind: Announcement['kind']
  audience: Announcement['audience']
  title: string
  body?: string
  image_url?: string
  link?: string
  sort?: number
  active: boolean
  range?: [Dayjs | null, Dayjs | null] | null
}

function EditDrawer({ editing, onClose, onDone }: { editing: Announcement | 'new' | null; onClose: () => void; onDone: () => void }) {
  const { message } = App.useApp()
  const [form] = Form.useForm<FormValues>()
  const [busy, setBusy] = useState(false)
  const kind = Form.useWatch('kind', form)

  useEffect(() => {
    if (!editing) return
    if (editing === 'new') {
      form.setFieldsValue({ kind: 'notice', audience: 'buyer', title: '', body: '', image_url: '', link: '', sort: 0, active: true, range: null })
    } else {
      form.setFieldsValue({
        ...editing,
        range: editing.starts_at || editing.ends_at ? [editing.starts_at ? dayjs(editing.starts_at) : null, editing.ends_at ? dayjs(editing.ends_at) : null] : null,
      })
    }
  }, [editing, form])

  const save = async () => {
    const v = await form.validateFields().catch(() => null)
    if (!v) return
    setBusy(true)
    try {
      await adminApi.saveAnnouncement(editing === 'new' || !editing ? 0 : editing.id, {
        kind: v.kind,
        audience: v.kind === 'banner' ? 'buyer' : v.audience,
        title: v.title.trim(),
        body: (v.body || '').trim(),
        image_url: v.kind === 'banner' ? v.image_url || '' : '',
        link: (v.link || '').trim(),
        sort: v.sort || 0,
        active: v.active,
        starts_at: v.range?.[0] ? v.range[0].toISOString() : null,
        ends_at: v.range?.[1] ? v.range[1].toISOString() : null,
      })
      message.success('已保存')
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
      open={!!editing}
      onClose={onClose}
      size={520}
      title={editing && editing !== 'new' ? '编辑' : '发布公告或横幅'}
      extra={
        <Button type="primary" loading={busy} onClick={save}>
          保存
        </Button>
      }
    >
      <Form form={form} layout="vertical" requiredMark={false}>
        <Form.Item name="kind" label="类型">
          <Radio.Group
            options={[
              { value: 'notice', label: '文字公告' },
              { value: 'banner', label: '首页横幅' },
            ]}
          />
        </Form.Item>
        {kind === 'banner' ? (
          <Form.Item name="image_url" label="横幅图片" extra="建议 2:1 左右的横图，买家 App 首页顶部轮播" rules={[{ required: true, message: '请上传横幅图片' }]}>
            <ImageUpload purpose="shop" />
          </Form.Item>
        ) : (
          <Form.Item name="audience" label="显示给">
            <Radio.Group
              options={[
                { value: 'buyer', label: '买家（首页公告条）' },
                { value: 'tenant', label: '商家（后台顶部）' },
                { value: 'all', label: '都显示' },
              ]}
            />
          </Form.Item>
        )}
        <Form.Item name="title" label="标题" rules={[{ required: true, whitespace: true, message: '请填写标题' }]}>
          <Input maxLength={64} showCount />
        </Form.Item>
        <Form.Item name="body" label="内容（选填）">
          <Input.TextArea rows={4} maxLength={1000} showCount />
        </Form.Item>
        <Form.Item name="link" label="链接（选填）" extra="App 里的页面以 /pages/ 开头，例如 /pages/shop/shop?slug=xingyao；也可以填 https 网址">
          <Input maxLength={255} placeholder="/pages/... 或 https://..." />
        </Form.Item>
        <Flex gap={16}>
          <Form.Item name="sort" label="排序" extra="大的在前" style={{ flex: 1 }}>
            <InputNumber min={-999} max={999} style={{ width: '100%' }} />
          </Form.Item>
          <Form.Item name="active" label="上线" valuePropName="checked" style={{ flex: 1 }}>
            <Switch />
          </Form.Item>
        </Flex>
        <Form.Item name="range" label="显示时间（选填）" extra="不填就一直显示，直到手动下线">
          <DatePicker.RangePicker showTime allowEmpty={[true, true]} style={{ width: '100%' }} />
        </Form.Item>
      </Form>
    </Drawer>
  )
}
