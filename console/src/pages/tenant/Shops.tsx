import { useCallback, useEffect, useState } from 'react'
import { Alert, App, Avatar, Button, Card, Empty, Flex, Form, Input, Modal, Popconfirm, QRCode, Radio, Select, Switch, Table, Tag, Typography } from 'antd'
import { PlusOutlined, ShareAltOutlined } from '@ant-design/icons'
import { useTenant } from '../../layouts/TenantLayout'
import { api as publicApi, type Game, type Shop, type ShopGame } from '../../api'
import { errMsg, fullTime } from '../../format'
import { ImageUpload } from '../../components/ImageUpload'

export default function Shops() {
  const { api, can } = useTenant()
  const { message } = App.useApp()
  const [shops, setShops] = useState<Shop[]>([])
  const [games, setGames] = useState<Game[]>([])
  const [loading, setLoading] = useState(true)
  const [editing, setEditing] = useState<Shop | 'new' | null>(null)
  const [buyerBase, setBuyerBase] = useState('')

  const load = useCallback(async () => {
    setLoading(true)
    try {
      const [s, g] = await Promise.all([api.shopList(), publicApi.games()])
      setShops(s.items || [])
      setBuyerBase(s.buyer_base_url || '')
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

  return (
    <Flex vertical gap={16}>
      <Card
        title="店铺和游戏"
        loading={loading}
        extra={
          can('admin') && (
            <Button type="primary" icon={<PlusOutlined />} onClick={() => setEditing('new')}>
              开新店
            </Button>
          )
        }
      >
        {!shops.length && <Empty description="还没有店铺" />}
        <Flex vertical gap={24}>
          {shops.map((s) => (
            <ShopBlock key={s.id} shop={s} games={games} buyerBase={buyerBase} onEdit={() => setEditing(s)} />
          ))}
        </Flex>
      </Card>
      <ShopModal shop={editing} onClose={() => setEditing(null)} onSaved={load} />
    </Flex>
  )
}

function ShopBlock({ shop, games, buyerBase, onEdit }: { shop: Shop; games: Game[]; buyerBase: string; onEdit: () => void }) {
  const { api, can } = useTenant()
  const { message } = App.useApp()
  const [list, setList] = useState<ShopGame[]>([])
  const [sharing, setSharing] = useState(false)

  const load = useCallback(() => {
    api.shopGames(shop.id).then(setList).catch((e) => message.error(errMsg(e)))
  }, [api, shop.id, message])
  useEffect(load, [load])

  const byGame = Object.fromEntries(list.map((g) => [g.game.id, g]))

  // 接口是整条覆盖，所以带上这条游戏现有的设置，只改要开关的那一项
  const setService = async (g: Game, change: Partial<Pick<ShopGame, 'boost_enabled' | 'companion_enabled' | 'rental_enabled' | 'sale_enabled'>>) => {
    const cur = byGame[g.id]
    try {
      await api.setShopGame(shop.id, g.id, {
        display_name: cur?.display_name || '',
        cover_url: cur?.cover_url || '',
        sort: cur?.sort || 0,
        boost_enabled: !!cur?.boost_enabled,
        companion_enabled: !!cur?.companion_enabled,
        rental_enabled: !!cur?.rental_enabled,
        sale_enabled: !!cur?.sale_enabled,
        ...change,
      })
      load()
    } catch (e) {
      message.error(errMsg(e))
    }
  }

  const remove = async (g: Game) => {
    try {
      await api.removeShopGame(shop.id, g.id)
      load()
    } catch (e) {
      message.error(errMsg(e))
    }
  }

  return (
    <Card type="inner">
      <Flex align="center" gap={16} style={{ marginBottom: 16 }}>
        <Avatar shape="square" size={48} src={shop.logo_url || undefined}>
          {shop.name.slice(0, 1)}
        </Avatar>
        <Flex vertical style={{ flex: 1 }}>
          <Flex align="center" gap={8}>
            <Typography.Text strong style={{ fontSize: 16 }}>
              {shop.name}
            </Typography.Text>
            <Tag color={shop.status === 'open' ? 'success' : 'default'}>{shop.status === 'open' ? '营业中' : '已打烊'}</Tag>
          </Flex>
          <Typography.Text type="secondary">
            店铺地址名 {shop.slug}，{fullTime(shop.created_at)} 开店。{shop.intro}
          </Typography.Text>
        </Flex>
        <Button icon={<ShareAltOutlined />} onClick={() => setSharing(true)}>
          分享店铺
        </Button>
        {can('admin') && <Button onClick={onEdit}>编辑店铺</Button>}
      </Flex>
      <ShareModal open={sharing} shop={shop} games={list} buyerBase={buyerBase} onClose={() => setSharing(false)} />
      <Table
        size="small"
        rowKey="id"
        pagination={false}
        dataSource={games}
        columns={[
          { title: '游戏', dataIndex: 'name' },
          { title: '段位数', render: (_, g) => g.attrs?.ranks?.length || 0 },
          {
            title: '状态',
            render: (_, g) => (byGame[g.id] ? <Tag color="blue">已上架</Tag> : <Typography.Text type="secondary">未上架</Typography.Text>),
          },
          {
            title: '代练',
            render: (_, g) => (
              <Switch checked={!!byGame[g.id]?.boost_enabled} disabled={!can('admin')} onChange={(v) => setService(g, { boost_enabled: v })} />
            ),
          },
          {
            title: '陪玩',
            render: (_, g) => (
              <Switch checked={!!byGame[g.id]?.companion_enabled} disabled={!can('admin')} onChange={(v) => setService(g, { companion_enabled: v })} />
            ),
          },
          {
            title: '租号',
            render: (_, g) => (
              <Switch checked={!!byGame[g.id]?.rental_enabled} disabled={!can('admin')} onChange={(v) => setService(g, { rental_enabled: v })} />
            ),
          },
          {
            title: '卖号',
            render: (_, g) => (
              <Switch checked={!!byGame[g.id]?.sale_enabled} disabled={!can('admin')} onChange={(v) => setService(g, { sale_enabled: v })} />
            ),
          },
          {
            title: '操作',
            render: (_, g) =>
              can('admin') &&
              byGame[g.id] && (
                <Popconfirm title="下架这个游戏？买家将看不到它的代练、陪玩和租号商品。" onConfirm={() => remove(g)}>
                  <Button type="link" size="small" danger>
                    下架
                  </Button>
                </Popconfirm>
              ),
          },
        ]}
      />
    </Card>
  )
}

function ShopModal({ shop, onClose, onSaved }: { shop: Shop | 'new' | null; onClose: () => void; onSaved: () => void }) {
  const { api } = useTenant()
  const { message } = App.useApp()
  const [form] = Form.useForm()
  const [busy, setBusy] = useState(false)
  const isNew = shop === 'new'

  useEffect(() => {
    if (!shop) return
    form.resetFields()
    if (shop !== 'new') form.setFieldsValue(shop)
    else form.setFieldsValue({ status: 'open' })
  }, [shop, form])

  const ok = async () => {
    const v = await form.validateFields()
    setBusy(true)
    try {
      if (isNew) await api.createShop(v)
      else await api.updateShop((shop as Shop).id, { name: v.name, intro: v.intro, logo_url: v.logo_url, status: v.status })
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
    <Modal title={isNew ? '开新店' : '编辑店铺'} open={!!shop} onCancel={onClose} onOk={ok} okButtonProps={{ loading: busy }}>
      <Form form={form} layout="vertical" requiredMark={false}>
        {isNew && (
          <Form.Item
            name="slug"
            label="店铺地址名"
            extra="买家访问店铺的地址，只能用小写字母、数字和短横线，开店后不能改"
            rules={[{ required: true, pattern: /^[a-z0-9-]{3,32}$/, message: '3 到 32 位小写字母、数字或短横线' }]}
          >
            <Input placeholder="例如 xingyao" />
          </Form.Item>
        )}
        <Form.Item name="name" label="店铺名称" rules={[{ required: true, message: '请填写店铺名称' }]}>
          <Input maxLength={30} />
        </Form.Item>
        <Form.Item name="intro" label="介绍">
          <Input.TextArea rows={2} maxLength={200} />
        </Form.Item>
        <Form.Item name="logo_url" label="店铺图标" extra="选填，建议正方形，买家在首页和店铺页看到">
          <ImageUpload />
        </Form.Item>
        <Form.Item name="status" label="营业状态">
          <Radio.Group
            options={[
              { value: 'open', label: '营业' },
              { value: 'closed', label: '打烊' },
            ]}
          />
        </Form.Item>
      </Form>
    </Modal>
  )
}

// ShareModal 给商家店铺链接和二维码：发到微信群、朋友圈，或者印在名片、宣传单上，买家扫码直接进店。
// 可以选一个游戏，买家打开时直接停在这个游戏。
function ShareModal({ open, shop, games, buyerBase, onClose }: { open: boolean; shop: Shop; games: ShopGame[]; buyerBase: string; onClose: () => void }) {
  const { message } = App.useApp()
  const [game, setGame] = useState('')
  const path = `/pages/shop/shop?slug=${encodeURIComponent(shop.slug)}` + (game ? `&game=${encodeURIComponent(game)}` : '')
  const url = buyerBase + path
  const qrId = `shop-qr-${shop.id}`

  const download = () => {
    const canvas = document.getElementById(qrId)?.querySelector('canvas')
    canvas?.toBlob((blob) => {
      if (!blob) return
      const a = document.createElement('a')
      a.download = `shop-${shop.slug}-qrcode.png` // 中文文件名在部分浏览器里会变成 download
      a.href = URL.createObjectURL(blob)
      document.body.appendChild(a) // 有的浏览器要放进页面里才认 download 文件名
      a.click()
      a.remove()
      setTimeout(() => URL.revokeObjectURL(a.href), 1000)
    }, 'image/png')
  }
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(url)
      message.success('链接已复制')
    } catch {
      message.error('复制失败，请手动选中链接复制')
    }
  }

  return (
    <Modal title={`分享店铺：${shop.name}`} open={open} onCancel={onClose} footer={null} width={480}>
      <Flex vertical gap={16}>
        {shop.status !== 'open' && <Alert type="warning" showIcon title="店铺打烊中，买家打开链接会看不到店铺。营业后再分享。" />}
        {!buyerBase && <Alert type="warning" showIcon title="服务器没有配置买家网页地址（PUBLIC_BASE_URL），下面只显示了路径。" />}
        {games.length > 1 && (
          <Flex align="center" gap={8}>
            <Typography.Text>打开后停在</Typography.Text>
            <Select
              style={{ flex: 1 }}
              value={game}
              onChange={setGame}
              options={[{ value: '', label: '店铺首页（第一个游戏）' }, ...games.map((g) => ({ value: g.game.code, label: g.display_name || g.game.name }))]}
            />
          </Flex>
        )}
        <Flex vertical align="center" gap={12}>
          <div id={qrId}>
            <QRCode value={url || path} size={200} type="canvas" bgColor="#ffffff" errorLevel="M" />
          </div>
          <Typography.Text type="secondary">买家用微信或手机相机扫码，直接进你的店</Typography.Text>
        </Flex>
        <Input.Search readOnly value={url} enterButton="复制链接" onSearch={copy} />
        <Flex gap={8} justify="flex-end">
          <Button onClick={download}>下载二维码图片</Button>
        </Flex>
        <Typography.Text type="secondary" style={{ fontSize: 12 }}>
          可以发到微信群、朋友圈，或者印在名片、宣传单上。买家在平台下单，钱由平台托管，验收后才结算给你。
        </Typography.Text>
      </Flex>
    </Modal>
  )
}
