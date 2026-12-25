import { createContext, useContext, useEffect, useMemo, useState } from 'react'
import { Navigate, Outlet, useLocation, useNavigate, useParams } from 'react-router'
import { Avatar, Button, Dropdown, Flex, Layout, Menu, Result, Select, Spin, Tag, Typography } from 'antd'
import {
  AccountBookOutlined,
  AuditOutlined,
  DashboardOutlined,
  NotificationOutlined,
  ProfileOutlined,
  ShopOutlined,
  StarOutlined,
  TagsOutlined,
  TeamOutlined,
  ThunderboltOutlined,
  UserOutlined,
  WalletOutlined,
} from '@ant-design/icons'
import { tenantApi, type Role, type TenantApi, type Tenant } from '../api'
import { useSession } from '../session'
import { ROLE } from '../format'
import NoticeBell from '../components/NoticeBell'
import TenantNotices from '../components/TenantNotices'

const RANK: Record<Role, number> = { staff: 1, admin: 2, owner: 3 }

interface TenantCtx {
  tid: number
  tenant: Tenant
  role: Role
  commissionBps: number
  api: TenantApi
  // 当前角色是否至少是 min（owner > admin > staff）
  can: (min: Role) => boolean
}

const Ctx = createContext<TenantCtx | null>(null)

export function useTenant() {
  const c = useContext(Ctx)
  if (!c) throw new Error('useTenant outside TenantLayout')
  return c
}

const MENU = [
  { key: 'dashboard', icon: <DashboardOutlined />, label: '经营看板', min: 'admin' as Role },
  { key: 'orders', icon: <ProfileOutlined />, label: '订单' },
  { key: 'items', icon: <TagsOutlined />, label: '商品' },
  { key: 'reviews', icon: <StarOutlined />, label: '评价' },
  { key: 'shops', icon: <ShopOutlined />, label: '店铺和游戏' },
  { key: 'boosters', icon: <ThunderboltOutlined />, label: '打手' },
  { key: 'payouts', icon: <AccountBookOutlined />, label: '打手结算', min: 'admin' as Role },
  { key: 'members', icon: <TeamOutlined />, label: '成员' },
  { key: 'wallet', icon: <WalletOutlined />, label: '钱包和提现', min: 'admin' as Role },
  { key: 'notify', icon: <NotificationOutlined />, label: '消息提醒', min: 'admin' as Role },
  { key: 'audit', icon: <AuditOutlined />, label: '操作日志', min: 'admin' as Role },
]

// 商家后台首页：管理员以上先看经营看板，客服直接进订单
export function TenantHome() {
  const { can } = useTenant()
  return <Navigate to={can('admin') ? 'dashboard' : 'orders'} replace />
}

export default function TenantLayout() {
  const { tid: tidParam } = useParams()
  const tid = Number(tidParam)
  const nav = useNavigate()
  const loc = useLocation()
  const { user, memberships, loading, logout } = useSession()
  const api = useMemo(() => tenantApi(tid), [tid])
  const [info, setInfo] = useState<{ tenant: Tenant; role: Role; commissionBps: number } | null>(null)
  const [failed, setFailed] = useState(false)

  useEffect(() => {
    setInfo(null)
    setFailed(false)
    api
      .info()
      .then((r) => setInfo({ tenant: r.tenant, role: r.my_role, commissionBps: r.effective_commission_bps }))
      .catch(() => setFailed(true))
  }, [api])

  if (!tid) return <Navigate to="/" replace />
  if (failed) return <Result status="404" title="找不到这个商家，或你没有权限" />
  if (!info || loading) return <Spin fullscreen />

  const ctx: TenantCtx = { tid, ...info, api, can: (min) => RANK[info.role] >= RANK[min] }
  const section = loc.pathname.split('/')[3] || 'orders'
  const name = user?.display_name || user?.phone || '我'

  return (
    <Ctx.Provider value={ctx}>
      <Layout style={{ minHeight: '100vh' }}>
        <Layout.Sider
          theme="light"
          width={208}
          breakpoint="md"
          collapsedWidth={0}
          zeroWidthTriggerStyle={{ top: 12 }}
          style={{ zIndex: 10, borderRight: '1px solid #f0f0f0' }}
        >
          <Flex align="center" gap={8} style={{ height: 64, padding: '0 24px' }}>
            <Typography.Text strong style={{ fontSize: 16 }}>
              商家后台
            </Typography.Text>
          </Flex>
          <Menu
            mode="inline"
            selectedKeys={[section]}
            style={{ borderInlineEnd: 0 }}
            items={MENU.filter((m) => !m.min || ctx.can(m.min)).map(({ key, icon, label }) => ({ key, icon, label }))}
            onClick={(e) => nav(`/t/${tid}/${e.key}`)}
          />
        </Layout.Sider>
        <Layout>
          <Layout.Header className="shell-header" style={{ background: '#fff', padding: '0 24px', borderBottom: '1px solid #f0f0f0', height: 64 }}>
            <Flex align="center" justify="space-between" style={{ height: '100%' }}>
              <Flex align="center" gap={12}>
                {memberships.length > 1 && memberships.some((m) => m.tenant.id === tid) ? (
                  <Select
                    value={tid}
                    style={{ minWidth: 200 }}
                    options={memberships.map((m) => ({ value: m.tenant.id, label: m.tenant.name }))}
                    onChange={(v) => nav(`/t/${v}/${section}`)}
                  />
                ) : (
                  <Typography.Text strong>{info.tenant.name}</Typography.Text>
                )}
                <Tag>{user?.role === 'platform_admin' && !memberships.some((m) => m.tenant.id === tid) ? '平台管理员代管' : ROLE[info.role]}</Tag>
                {info.tenant.status === 'suspended' && <Tag color="red">已被平台暂停</Tag>}
                {user?.role === 'platform_admin' && (
                  <Button type="link" onClick={() => nav('/admin/tenants')}>
                    返回平台后台
                  </Button>
                )}
              </Flex>
              <Flex align="center" gap={16}>
                <NoticeBell tid={tid} />
                <Dropdown menu={{ items: [{ key: 'logout', label: '退出登录' }], onClick: logout }}>
                  <Flex align="center" gap={8} style={{ cursor: 'pointer' }}>
                    <Avatar size="small" icon={<UserOutlined />} />
                    <span>{name}</span>
                  </Flex>
                </Dropdown>
              </Flex>
            </Flex>
          </Layout.Header>
          <Layout.Content className="shell-content" style={{ padding: 24 }}>
            <TenantNotices tid={tid} />
            <Outlet />
          </Layout.Content>
        </Layout>
      </Layout>
    </Ctx.Provider>
  )
}
