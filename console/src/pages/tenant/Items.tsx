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
  // 复制：按这个商品预填一个新商品（账号密码不复制）
  const [template, setTemplate] = useState<BoostItem | null>(null)
  const copy = (it: BoostItem) => {
    setTemplate(it)
    setEditing('new')
  }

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
    { title: '类型', render: (_, it) => <Tag color={{ boost: 'blue', companion: 'purple', rental: 'gold', sale: 'cyan' }[it.kind]}>{kindName(it.kind)}</Tag> },
    { title: '店铺', render: (_, it) => shopName[it.shop_id] },
    { title: '游戏', render: (_, it) => gameById[it.game_id]?.name },
    {
      title: '价格',
      render: (_, it) => {
        if (it.kind === 'sale') return <span className="num">{yuan(it.price_cents)} 一口价</span>
        if (it.kind !== 'boost')
          return (
            <span className="num">
              {yuan(it.hour_price_cents)} 每小时
              <Typography.Text type="secondary">
                ，一次 {it.min_hours} 到 {it.max_hours} 小时{it.kind === 'rental' ? `，押金 ${yuan(it.deposit_cents)}` : ''}
              </Typography.Text>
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
    { title: '每段时长', render: (_, it) => (it.kind === 'boost' ? `${it.hours_per_step} 小时` : '') },
    {
      title: '账号',
      render: (_, it) => {
        if (it.kind === 'rental') return it.rented ? <Tag color="orange">出租中</Tag> : <Tag color="green">空闲</Tag>
        if (it.kind === 'sale') return it.sold ? <Tag color="orange">已售出</Tag> : <Tag color="green">在售</Tag>
        if (it.kind === 'companion') return ''
        return it.require_account ? <Tag>需要买家账号</Tag> : <Tag>不需要</Tag>
      },
    },
    { title: '上架', render: (_, it) => <Switch checked={it.active} disabled={!can('admin') || it.sold} onChange={(v) => toggle(it, v)} /> },
    {
      title: '操作',
      render: (_, it) =>
        can('admin') && (
          <>
            {!it.sold && (
              <Button type="link" size="small" onClick={() => setEditing(it)}>
                编辑价格
              </Button>
            )}
            <Button type="link" size="small" onClick={() => copy(it)}>
              复制
            </Button>
          </>
        ),
    },
  ]

  return (
    <Card
      title="代练、陪玩、租号和卖号商品"
      extra={
        can('admin') && (
          <Button
            type="primary"
            icon={<PlusOutlined />}
            onClick={() => {
              setTemplate(null)
              setEditing('new')
            }}
            disabled={!shops.length}
          >
            发布商品
          </Button>
        )
      }
    >
      {!loading && !shops.length && <Typography.Paragraph type="secondary">还没有店铺，先在“店铺和游戏”里开店。</Typography.Paragraph>}
      <Table rowKey="id" columns={columns} dataSource={items} loading={loading} pagination={false} />
      <ItemDrawer item={editing} template={template} shops={shops} games={games} onClose={() => setEditing(null)} onSaved={load} />
    </Card>
  )
}

function ItemDrawer({
  item,
  template,
  shops,
  games,
  onClose,
  onSaved,
}: {
  item: BoostItem | 'new' | null
  template?: BoostItem | null // 新发布时按它预填（复制商品）
  shops: Shop[]
  games: Game[]
  onClose: () => void
  onSaved: () => void
}) {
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
  const rental = kind === 'rental'
  const sale = kind === 'sale'
  const hourly = companion || rental
  const withAccount = rental || sale
  const maxHours = rental ? 168 : 12
  const game = games.find((g) => g.id === (isNew ? gameId : item?.game_id))
  const ranks = game?.attrs?.ranks || []

  useEffect(() => {
    if (!item) return
    const fromItem = (it: BoostItem) => {
      const prices: Record<string, number> = {}
      Object.entries(it.step_prices || {}).forEach(([k, v]) => (prices[k] = v / 100))
      return { ...it, prices, hour_price: it.hour_price_cents / 100, deposit: it.deposit_cents / 100, price: it.price_cents / 100, acc: '', pwd: '', acc_note: '' }
    }
    if (item === 'new') {
      form.resetFields()
      if (template) {
        // 复制：价格、时长、介绍都带过来，标题加“副本”，账号密码要重新填，默认先不上架
        const v = fromItem(template)
        form.setFieldsValue({
          kind: v.kind,
          shop_id: v.shop_id,
          game_id: v.game_id,
          title: `${v.title}（副本）`.slice(0, 60),
          description: v.description,
          prices: v.prices,
          hours_per_step: v.hours_per_step,
          require_account: v.require_account,
          hour_price: v.hour_price,
          min_hours: v.min_hours,
          max_hours: v.max_hours,
          deposit: v.deposit,
          price: v.price,
          active: false,
        })
      } else {
        form.setFieldsValue({ kind: 'boost', shop_id: shops[0]?.id, hours_per_step: 12, require_account: true, active: true, prices: {}, hour_price: 30, min_hours: 1, max_hours: 6, deposit: 50, price: 500 })
      }
    } else {
      form.setFieldsValue(fromItem(item))
    }
  }, [item, template, form, shops])

  // 新发布时只能选店铺已开通这项业务的游戏
  useEffect(() => {
    if (!isNew || !shopId) return
    api
      .shopGames(shopId)
      .then((list) => setShopGames(list.filter((g) => ({ boost: g.boost_enabled, companion: g.companion_enabled, rental: g.rental_enabled, sale: g.sale_enabled })[kind]).map((g) => g.game.id)))
      .catch(() => setShopGames([]))
  }, [api, isNew, shopId, kind])

  const save = async () => {
    const v = await form.validateFields()
    // 账号密码：发布时必填；修改时都留空表示不改。null 表示填得不对
    const account = (): BoostItem['account'] | null => {
      if (v.acc || v.pwd) {
        if (!v.acc || !v.pwd) {
          message.warning('账号和密码要一起填')
          return null
        }
        return { account: v.acc, password: v.pwd, note: v.acc_note || '' }
      }
      if (isNew) {
        message.warning(sale ? '请填写要卖的账号和密码' : '请填写出租的账号和密码')
        return null
      }
      return undefined
    }
    if (sale) {
      const body: Partial<BoostItem> = { title: v.title, description: v.description || '', price_cents: Math.round(v.price * 100), active: v.active }
      const acc = account()
      if (acc === null) return
      if (acc) body.account = acc
      return submit(isNew ? { ...body, kind, shop_id: v.shop_id, game_id: v.game_id } : body)
    }
    if (hourly) {
      if (v.min_hours > v.max_hours) return message.warning('最少小时数不能大于最多小时数')
      const body: Partial<BoostItem> = {
        title: v.title,
        description: v.description || '',
        hour_price_cents: Math.round(v.hour_price * 100),
        min_hours: v.min_hours,
        max_hours: v.max_hours,
        active: v.active,
      }
      if (rental) {
        body.deposit_cents = Math.round((v.deposit || 0) * 100)
        const acc = account()
        if (acc === null) return
        if (acc) body.account = acc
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
      title={isNew ? (template ? `复制${kindName(kind)}商品` : '发布商品') : `编辑${kindName(kind)}商品`}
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
                { value: 'rental', label: '租号（按小时计价加押金）' },
                { value: 'sale', label: '卖号（一口价）' },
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
          <Input maxLength={60} placeholder={sale ? '例如：王者荣耀王者 50 星账号' : rental ? '例如：王者荣耀星耀号出租' : companion ? '例如：王者荣耀陪玩开黑' : '例如：王者荣耀排位代练'} />
        </Form.Item>
        <Form.Item name="description" label="介绍">
          <Input.TextArea rows={2} maxLength={300} placeholder={sale ? '例如：QQ 区，全英雄，120 个皮肤，可换绑手机和实名' : rental ? '例如：微信区星耀二，全英雄，50 个皮肤' : companion ? '例如：技术陪玩，语音开黑' : '例如：上星耀、冲王者，按段计价'} />
        </Form.Item>
        {hourly && (
          <>
            <Flex gap={16}>
              <Form.Item name="hour_price" label="每小时价格" rules={[{ required: true, message: '请填写价格' }]} style={{ flex: 1 }}>
                <InputNumber min={0.01} max={1000} precision={2} prefix="¥" style={{ width: '100%' }} />
              </Form.Item>
              <Form.Item name="min_hours" label="一次最少（小时）" rules={[{ required: true }]} style={{ flex: 1 }}>
                <InputNumber min={1} max={maxHours} precision={0} style={{ width: '100%' }} />
              </Form.Item>
              <Form.Item name="max_hours" label="一次最多（小时）" rules={[{ required: true }]} style={{ flex: 1 }}>
                <InputNumber min={1} max={maxHours} precision={0} style={{ width: '100%' }} />
              </Form.Item>
              <Form.Item name="active" label="上架" valuePropName="checked">
                <Switch />
              </Form.Item>
            </Flex>
            {rental && (
              <>
                <Form.Item name="deposit" label="押金" style={{ maxWidth: 200 }}>
                  <InputNumber min={0} max={5000} precision={2} prefix="¥" style={{ width: '100%' }} />
                </Form.Item>
              </>
            )}
            <Typography.Paragraph type="secondary">
              {rental
                ? '买家选小时数付款（租金 + 押金），付款后马上能在订单里看到账号密码，同一时间只租给一个人。到期自动收回，也可以提前归还。归还后请在 24 小时内登录检查并修改密码：没问题点“验号通过”退押金；有问题“申请扣押金”交平台裁定；超时不处理会自动退押金。租金和被扣的押金按抽佣比例结算。'
                : null}
              {companion && '买家选小时数下单，金额 = 每小时价格 × 小时数，不需要提供游戏账号，会在备注里留游戏昵称和方便的时间。陪玩师接单后 24 小时内约好时间陪完，开黑时点“开始陪玩”，陪完点“结束陪玩”；买家确认或 24 小时后自动确认，按抽佣比例结算。'}
            </Typography.Paragraph>
          </>
        )}
        {sale && (
          <Flex gap={16}>
            <Form.Item name="price" label="一口价" rules={[{ required: true, message: '请填写售价' }]} style={{ flex: 1 }}>
              <InputNumber min={0.01} max={100000} precision={2} prefix="¥" style={{ width: '100%' }} />
            </Form.Item>
            <Form.Item name="active" label="上架" valuePropName="checked">
              <Switch />
            </Form.Item>
          </Flex>
        )}
        {withAccount && (
          <>
            <Typography.Title level={5} style={{ marginTop: 0 }}>
              {sale ? '要卖的账号' : '出租的账号'}
            </Typography.Title>
            {!isNew && (
              <Typography.Paragraph type="secondary">
                账号密码已加密保存，不会显示。要换账号或改了密码才填，留空表示不改；{sale ? '卖出后不能再改。' : '出租中不能改。'}
              </Typography.Paragraph>
            )}
            <Flex gap={16}>
              <Form.Item name="acc" label="账号" style={{ flex: 1 }}>
                <Input maxLength={128} placeholder={isNew ? '微信号或 QQ 号' : '不改就留空'} autoComplete="off" />
              </Form.Item>
              <Form.Item name="pwd" label="密码" style={{ flex: 1 }}>
                <Input.Password maxLength={128} placeholder={isNew ? '游戏登录密码' : '不改就留空'} autoComplete="new-password" />
              </Form.Item>
            </Flex>
            <Form.Item name="acc_note" label={sale ? '换绑说明' : '给租客的说明'}>
              <Input maxLength={200} placeholder={sale ? '例如：登录后到安全中心换绑手机，再改密码' : '例如：请勿修改密码和绑定，不要分解皮肤'} />
            </Form.Item>
          </>
        )}
        {sale && (
          <Typography.Paragraph type="secondary">
            一个商品就是一个账号，只卖一次。买家付款后马上能在订单里看到账号密码和换绑说明，自己改密码、换绑手机和实名。买家确认收货后按抽佣比例结算；72 小时内不确认也不申诉会自动确认。这段时间货款由平台托管，买家发现账号不符、登不上或被找回可以申诉，由平台裁定退款。卖出后商品自动从店铺消失，留在平台的账号密码会删除。
          </Typography.Paragraph>
        )}
        {!hourly && !sale && (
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
        {kind === 'boost' && (
          <Typography.Title level={5} style={{ marginTop: 0 }}>
            每段价格
          </Typography.Title>
        )}
        {kind === 'boost' && <Typography.Paragraph type="secondary">不填的段不接单。买家下单金额是起止段位之间每段价格之和。</Typography.Paragraph>}
        {kind === 'boost' && !ranks.length && <Typography.Text type="secondary">先选游戏</Typography.Text>}
        {(kind === 'boost' ? ranks.slice(0, -1) : []).map((r, i) => (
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
