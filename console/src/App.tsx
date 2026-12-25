import { Navigate, Route, Routes, useLocation } from 'react-router'
import { Button, Result, Spin } from 'antd'
import { SessionProvider, useSession } from './session'
import Login from './pages/Login'
import TenantLayout, { TenantHome } from './layouts/TenantLayout'
import Orders from './pages/tenant/Orders'
import TenantDashboard from './pages/tenant/Dashboard'
import Items from './pages/tenant/Items'
import Shops from './pages/tenant/Shops'
import Boosters from './pages/tenant/Boosters'
import Payouts from './pages/tenant/Payouts'
import Members from './pages/tenant/Members'
import WalletPage from './pages/tenant/Wallet'
import NotifySettings from './pages/tenant/Notify'
import TenantAuditLogs from './pages/tenant/AuditLogs'
import Reviews from './pages/tenant/Reviews'
import AdminAuditLogs from './pages/admin/AuditLogs'
import AdminLayout from './layouts/AdminLayout'
import AdminDashboard from './pages/admin/Dashboard'
import AdminOrders from './pages/admin/Orders'
import Withdrawals from './pages/admin/Withdrawals'
import Tenants from './pages/admin/Tenants'
import Applications from './pages/admin/Applications'
import Games from './pages/admin/Games'
import Announcements from './pages/admin/Announcements'
import Ledger from './pages/admin/Ledger'
import type { ReactNode } from 'react'

function RequireLogin({ children }: { children: ReactNode }) {
  const { loggedIn } = useSession()
  const loc = useLocation()
  if (!loggedIn) return <Navigate to={'/login?redirect=' + encodeURIComponent(loc.pathname + loc.search)} replace />
  return children
}

// 登录后：平台管理员进平台后台，商家成员进第一个租户的后台
function Home() {
  const { loading, user, memberships, logout } = useSession()
  if (loading) return <Spin fullscreen />
  if (user?.role === 'platform_admin') return <Navigate to="/admin/dashboard" replace />
  if (memberships.length) return <Navigate to={`/t/${memberships[0].tenant.id}`} replace />
  return (
    <Result
      status="403"
      title="这个账号还没有加入任何商家"
      subTitle="请让店主在“成员”里添加你，或联系平台开通商家。"
      extra={<Button onClick={logout}>换个账号登录</Button>}
    />
  )
}

export default function App() {
  return (
    <SessionProvider>
      <Routes>
        <Route path="/login" element={<Login />} />
        <Route
          path="/"
          element={
            <RequireLogin>
              <Home />
            </RequireLogin>
          }
        />
        <Route
          path="/t/:tid"
          element={
            <RequireLogin>
              <TenantLayout />
            </RequireLogin>
          }
        >
          <Route index element={<TenantHome />} />
          <Route path="dashboard" element={<TenantDashboard />} />
          <Route path="orders" element={<Orders />} />
          <Route path="items" element={<Items />} />
          <Route path="reviews" element={<Reviews />} />
          <Route path="shops" element={<Shops />} />
          <Route path="boosters" element={<Boosters />} />
          <Route path="payouts" element={<Payouts />} />
          <Route path="members" element={<Members />} />
          <Route path="wallet" element={<WalletPage />} />
          <Route path="notify" element={<NotifySettings />} />
          <Route path="audit" element={<TenantAuditLogs />} />
        </Route>
        <Route
          path="/admin"
          element={
            <RequireLogin>
              <AdminLayout />
            </RequireLogin>
          }
        >
          <Route index element={<Navigate to="dashboard" replace />} />
          <Route path="dashboard" element={<AdminDashboard />} />
          <Route path="disputes" element={<AdminOrders disputes key="disputes" />} />
          <Route path="orders" element={<AdminOrders key="orders" />} />
          <Route path="withdrawals" element={<Withdrawals />} />
          <Route path="applications" element={<Applications />} />
          <Route path="tenants" element={<Tenants />} />
          <Route path="games" element={<Games />} />
          <Route path="announcements" element={<Announcements />} />
          <Route path="ledger" element={<Ledger />} />
          <Route path="audit" element={<AdminAuditLogs />} />
        </Route>
        <Route path="*" element={<Navigate to="/" replace />} />
      </Routes>
    </SessionProvider>
  )
}
