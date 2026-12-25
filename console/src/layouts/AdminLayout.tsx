import { Navigate, Outlet, useLocation, useNavigate } from 'react-router'
import { Avatar, Button, Dropdown, Flex, Layout, Menu, Spin, Tag, Typography } from 'antd'
import {
  AccountBookOutlined,
  NotificationOutlined,
  AuditOutlined,
  AlertOutlined,
  AppstoreOutlined,
  BankOutlined,
  DashboardOutlined,
  ProfileOutlined,
  ShopOutlined,
  SolutionOutlined,
  UserOutlined,
} from '@ant-design/icons'
import { useSession } from '../session'

const MENU = [
  { key: 'dashboard', icon: <DashboardOutlined />, label: '运营看板' },
  { key: 'disputes', icon: <AlertOutlined />, label: '申诉处理' },
  { key: 'orders', icon: <ProfileOutlined />, label: '订单' },
  { key: 'withdrawals', icon: <BankOutlined />, label: '提现审核' },
  { key: 'applications', icon: <SolutionOutlined />, label: '入驻申请' },
  { key: 'tenants', icon: <ShopOutlined />, label: '商家' },
  { key: 'games', icon: <AppstoreOutlined />, label: '游戏目录' },
  { key: 'announcements', icon: <NotificationOutlined />, label: '公告和横幅' },
  { key: 'ledger', icon: <AccountBookOutlined />, label: '总账' },
  { key: 'audit', icon: <AuditOutlined />, label: '操作日志' },
]

export default function AdminLayout() {
  const nav = useNavigate()
  const loc = useLocation()
  const { user, memberships, loading, logout } = useSession()
  if (loading) return <Spin fullscreen />
  if (user?.role !== 'platform_admin') return <Navigate to="/" replace />
  const section = loc.pathname.split('/')[2] || 'dashboard'

  return (
    <Layout style={{ minHeight: '100vh' }}>
      <Layout.Sider theme="dark" width={208} breakpoint="md" collapsedWidth={0} zeroWidthTriggerStyle={{ top: 12 }} style={{ zIndex: 10 }}>
        <Flex align="center" style={{ height: 64, padding: '0 24px' }}>
          <Typography.Text strong style={{ fontSize: 16, color: '#fff' }}>
            平台后台
          </Typography.Text>
        </Flex>
        <Menu theme="dark" mode="inline" selectedKeys={[section]} items={MENU} onClick={(e) => nav(`/admin/${e.key}`)} />
      </Layout.Sider>
      <Layout>
        <Layout.Header className="shell-header" style={{ background: '#fff', padding: '0 24px', borderBottom: '1px solid #f0f0f0', height: 64 }}>
          <Flex align="center" justify="space-between" style={{ height: '100%' }}>
            <Flex align="center" gap={12}>
              <Tag color="blue">平台管理员</Tag>
              {memberships.length > 0 && (
                <Button type="link" onClick={() => nav(`/t/${memberships[0].tenant.id}`)}>
                  进入商家后台
                </Button>
              )}
            </Flex>
            <Dropdown menu={{ items: [{ key: 'logout', label: '退出登录' }], onClick: logout }}>
              <Flex align="center" gap={8} style={{ cursor: 'pointer' }}>
                <Avatar size="small" icon={<UserOutlined />} />
                <span>{user.display_name || user.phone || '管理员'}</span>
              </Flex>
            </Dropdown>
          </Flex>
        </Layout.Header>
        <Layout.Content className="shell-content" style={{ padding: 24 }}>
          <Outlet />
        </Layout.Content>
      </Layout>
    </Layout>
  )
}
