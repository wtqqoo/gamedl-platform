import { useCallback, useEffect, useMemo, useState } from 'react'
import { App, Button, Card, Drawer, Flex, Form, Input, InputNumber, Radio, Select, Space, Switch, Table, Tag, Typography } from 'antd'
import type { ColumnsType } from 'antd/es/table'
import { PlusOutlined } from '@ant-design/icons'
import { useTenant } from '../../layouts/TenantLayout'
import { api as publicApi, type BoostItem, type Game, type ItemKind, type Shop } from '../../api'
import { errMsg, kindName, yuan } from '../../format'

export default function Items() {
  const { api, can } = useTenant()
  const { message } = App.useApp()
  const [items, setItems] = useState<BoostItem[]>([])
  const [shops, setShops] = useState<Shop[]>([])
  const [games, setGames] = useState<Game[]>([])
  const [loading, setLoading] = useState(true)
  const [editing, setEditing] = useState<BoostItem | 'new' | null>(null)

  const load = useCallback(async () => {
    setLoading(true)
    try {
      const [i, s, g] = await Promise.all([api.items(), api.shops(), publicApi.games()])
      setItems(i)
      setShops(s)
      setGames(g)
    } catch (e) {
      message.error(errMsg(e))
    } finally {
      setLoading(false)
    }
  }, [api, message])

  useEffect(() => {
    load()
  }, [load])

  const shopName = useMemo(() => Object.fromEntries(shops.map((s) => [s.id, s.name])), [shops])
  const gameById = useMemo(() => Object.fromEntries(games.map((g) => [g.id, g])), [games])

  const toggle = async (it: BoostItem, active: boolean) => {
    try {
      // 接口是整条覆盖，带上商品现有的内容
      await api.updateItem(it.id, { ...it, active })
      setItems((list) => list.map((x) => (x.id === it.id ? { ...x, active } : x)))
    } catch (e) {
      message.error(errMsg(e))
    }
  }

  const columns: ColumnsType<BoostItem> = [
    {
      title: '商品',
      render: (_, it) => (
        <Flex vertical>
          <span>{it.title}</span>
          <Typography.Text type="secondary" style={{ fontSize: 12 }}>
            {it.description}
          </Typography.Text>
        </Flex>
      ),
    },
    { title: '类型', render: (_, it) => <Tag color={it.kind === 'companion' ? 'purple' : 'blue'}>{kindName(it.kind)}</Tag> },
    { title: '店铺', render: (_, it) => shopName[it.shop_id] },
    { title: '游戏', render: (_, it) => gameById[it.game_id]?.name },
    {
      title: '价格',
      render: (_, it) => {
        if (it.kind === 'companion')
          return (
            <span className="num">
              {yuan(it.hour_price_cents)} 每小时
              <Typography.Text type="secondary">，一次 {it.min_hours} 到 {it.max_hours} 小时</Typography.Text>
            </span>
          )
        const v = Object.values(it.step_prices || {})
        if (!v.length) return '未定价'
        return (
          <span className="num">
            {yuan(Math.min(...v))} 到 {yuan(Math.max(...v))}
            <Typography.Text type="secondary">，{v.length} 段可下单</Typography.Text>
          </span>
        )
      },
    },
    { title: '每段时长', render: (_, it) => (it.kind === 'companion' ? '' : `${it.hours_per_step} 小时`) },
    { title: '账号', render: (_, it) => (it.kind === 'companion' ? '' : it.require_account ? <Tag>需要买家账号</Tag> : <Tag>不需要</Tag>) },
    { title: '上架', render: (_, it) => <Switch checked={it.active} disabled={!can('admin')} onChange={(v) => toggle(it, v)} /> },
    {
      title: '操作',
      render: (_, it) =>
        can('admin') && (
          <Button type="link" size="small" onClick={() => setEditing(it)}>
            编辑价格
          </Button>
        ),
    },
  ]

  return (
    <Card
      title="代练和陪玩商品"
      extra={
        can('admin') && (
          <Button type="primary" icon={<PlusOutlined />} onClick={() => setEditing('new')} disabled={!shops.length}>
            发布商品
          </Button>
        )
      }
    >
      {!loading && !shops.length && <Typography.Paragraph type="secondary">还没有店铺，先在“店铺和游戏”里开店。</Typography.Paragraph>}
      <Table rowKey="id" columns={columns} dataSource={items} loading={loading} pagination={false} />
      <ItemDrawer item={editing} shops={shops} games={games} onClose={() => setEditing(null)} onSaved={load} />
    </Card>
  )
}

function ItemDrawer({ item, shops, games, onClose, onSaved }: { item: BoostItem | 'new' | null; shops: Shop[]; games: Game[]; onClose: () => void; onSaved: () => void }) {
  const { api } = useTenant()
  const { message } = App.useApp()
  const [form] = Form.useForm()
  const [busy, setBusy] = useState(false)
  const [shopGames, setShopGames] = useState<number[]>([])
  const isNew = item === 'new'
  const shopId = Form.useWatch('shop_id', form)
  const gameId = Form.useWatch('game_id', form)
  const watchedKind = Form.useWatch('kind', form) as ItemKind | undefined
  const kind: ItemKind = isNew ? watchedKind || 'boost' : item?.kind || 'boost'
  const companion = kind === 'companion'
  const game = games.find((g) => g.id === (isNew ? gameId : item?.game_id))
  const ranks = game?.attrs?.ranks || []

  useEffect(() => {
    if (!item) return
    if (item === 'new') {
      form.resetFields()
      form.setFieldsValue({ kind: 'boost', shop_id: shops[0]?.id, hours_per_step: 12, require_account: true, active: true, prices: {}, hour_price: 30, min_hours: 1, max_hours: 6 })
    } else {
      const prices: Record<string, number> = {}
      Object.entries(item.step_prices || {}).forEach(([k, v]) => (prices[k] = v / 100))
      form.setFieldsValue({ ...item, prices, hour_price: item.hour_price_cents / 100 })
    }
  }, [item, form, shops])

  // 新发布时只能选店铺已开通这项业务的游戏
  useEffect(() => {
    if (!isNew || !shopId) return
    api
      .shopGames(shopId)
      .then((list) => setShopGames(list.filter((g) => (kind === 'companion' ? g.companion_enabled : g.boost_enabled)).map((g) => g.game.id)))
      .catch(() => setShopGames([]))
  }, [api, isNew, shopId, kind])

  const save = async () => {
    const v = await form.validateFields()
    if (companion) {
      if (v.min_hours > v.max_hours) return message.warning('最少小时数不能大于最多小时数')
      const body = {
        title: v.title,
        description: v.description || '',
        hour_price_cents: Math.round(v.hour_price * 100),
        min_hours: v.min_hours,
        max_hours: v.max_hours,
        active: v.active,
      }
      return submit(isNew ? { ...body, kind, shop_id: v.shop_id, game_id: v.game_id } : body)
    }
    const step_prices: Record<string, number> = {}
    for (const r of ranks.slice(0, -1)) {
      const y = v.prices?.[r]
      if (typeof y === 'number' && y > 0) step_prices[r] = Math.round(y * 100)
    }
    if (!Object.keys(step_prices).length) return message.warning('至少给一段定价')
    const body = { title: v.title, description: v.description || '', step_prices, hours_per_step: v.hours_per_step, require_account: v.require_account, active: v.active }
    return submit(isNew ? { ...body, kind, shop_id: v.shop_id, game_id: v.game_id } : body)
  }

  const submit = async (body: Partial<BoostItem>) => {
    setBusy(true)
    try {
      if (isNew) await api.createItem(body)
      else await api.updateItem((item as BoostItem).id, body)
      message.success('已保存')
      onClose()
      onSaved()
    } catch (e) {
      message.error(errMsg(e))
    } finally {
      setBusy(false)
    }
  }

  return (
    <Drawer
      title={isNew ? '发布商品' : `编辑${kindName(kind)}商品`}
      open={!!item}
      onClose={onClose}
      size={560}
      extra={
        <Space>
          <Button onClick={onClose}>取消</Button>
          <Button type="primary" loading={busy} onClick={save}>
            保存
          </Button>
        </Space>
      }
    >
      <Form form={form} layout="vertical" requiredMark={false}>
        {isNew && (
          <Form.Item name="kind" label="类型">
            <Radio.Group
              optionType="button"
              options={[
                { value: 'boost', label: '代练（按段位计价）' },
                { value: 'companion', label: '陪玩（按小时计价）' },
              ]}
              onChange={() => form.setFieldValue('game_id', undefined)}
            />
          </Form.Item>
        )}
        {isNew && (
          <Flex gap={16}>
            <Form.Item name="shop_id" label="店铺" rules={[{ required: true }]} style={{ flex: 1 }}>
              <Select options={shops.map((s) => ({ value: s.id, label: s.name }))} onChange={() => form.setFieldValue('game_id', undefined)} />
            </Form.Item>
            <Form.Item name="game_id" label="游戏" rules={[{ required: true, message: '请选择游戏' }]} style={{ flex: 1 }}>
              <Select
                options={games.filter((g) => shopGames.includes(g.id)).map((g) => ({ value: g.id, label: g.name }))}
                notFoundContent={`这个店铺还没有开通${kindName(kind)}的游戏，先在“店铺和游戏”里打开开关`}
              />
            </Form.Item>
          </Flex>
        )}
        <Form.Item name="title" label="标题" rules={[{ required: true, message: '请填写标题' }]}>
          <Input maxLength={60} placeholder={companion ? '例如：王者荣耀陪玩开黑' : '例如：王者荣耀排位代练'} />
        </Form.Item>
        <Form.Item name="description" label="介绍">
          <Input.TextArea rows={2} maxLength={300} placeholder={companion ? '例如：技术陪玩，语音开黑' : '例如：上星耀、冲王者，按段计价'} />
        </Form.Item>
        {companion && (
          <>
            <Flex gap={16}>
              <Form.Item name="hour_price" label="每小时价格" rules={[{ required: true, message: '请填写价格' }]} style={{ flex: 1 }}>
                <InputNumber min={0.01} max={1000} precision={2} prefix="¥" style={{ width: '100%' }} />
              </Form.Item>
              <Form.Item name="min_hours" label="一次最少（小时）" rules={[{ required: true }]} style={{ flex: 1 }}>
                <InputNumber min={1} max={12} precision={0} style={{ width: '100%' }} />
              </Form.Item>
              <Form.Item name="max_hours" label="一次最多（小时）" rules={[{ required: true }]} style={{ flex: 1 }}>
                <InputNumber min={1} max={12} precision={0} style={{ width: '100%' }} />
              </Form.Item>
              <Form.Item name="active" label="上架" valuePropName="checked">
                <Switch />
              </Form.Item>
            </Flex>
            <Typography.Paragraph type="secondary">
              买家选小时数下单，金额 = 每小时价格 × 小时数，不需要提供游戏账号，会在备注里留游戏昵称和方便的时间。陪玩师接单后 24 小时内约好时间陪完，开黑时点“开始陪玩”，陪完点“结束陪玩”；买家确认或 24 小时后自动确认，按抽佣比例结算。
            </Typography.Paragraph>
          </>
        )}
        {!companion && (
          <Flex gap={16}>
            <Form.Item name="hours_per_step" label="每段承诺时长（小时）" rules={[{ required: true }]} style={{ flex: 1 }}>
              <InputNumber min={1} max={240} style={{ width: '100%' }} />
            </Form.Item>
            <Form.Item name="require_account" label="需要买家提供账号" valuePropName="checked" style={{ flex: 1 }}>
              <Switch />
            </Form.Item>
            <Form.Item name="active" label="上架" valuePropName="checked" style={{ flex: 1 }}>
              <Switch />
            </Form.Item>
          </Flex>
        )}
        {!companion && (
          <Typography.Title level={5} style={{ marginTop: 0 }}>
            每段价格
          </Typography.Title>
        )}
        {!companion && <Typography.Paragraph type="secondary">不填的段不接单。买家下单金额是起止段位之间每段价格之和。</Typography.Paragraph>}
        {!companion && !ranks.length && <Typography.Text type="secondary">先选游戏</Typography.Text>}
        {(companion ? [] : ranks.slice(0, -1)).map((r, i) => (
          <Flex key={r} align="center" gap={12} style={{ marginBottom: 8 }}>
            <span style={{ width: 160 }}>
              {r} 到 {ranks[i + 1]}
            </span>
            <Form.Item name={['prices', r]} noStyle>
              <InputNumber min={0} precision={2} prefix="¥" placeholder="不接单" style={{ width: 180 }} />
            </Form.Item>
          </Flex>
        ))}
      </Form>
    </Drawer>
  )
}
