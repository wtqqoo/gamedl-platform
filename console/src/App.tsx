import { Navigate, Route, Routes, useLocation } from 'react-router'
import { Button, Result, Spin } from 'antd'
import { SessionProvider, useSession } from './session'
import Login from './pages/Login'
import TenantLayout from './layouts/TenantLayout'
import Orders from './pages/tenant/Orders'
import Items from './pages/tenant/Items'
import Shops from './pages/tenant/Shops'
import Boosters from './pages/tenant/Boosters'
import Members from './pages/tenant/Members'
import WalletPage from './pages/tenant/Wallet'
import type { ReactNode } from 'react'

function RequireLogin({ children }: { children: ReactNode }) {
  const { loggedIn } = useSession()
  const loc = useLocation()
  if (!loggedIn) return <Navigate to={'/login?redirect=' + encodeURIComponent(loc.pathname + loc.search)} replace />
  return children
}

// 登录后进入第一个租户的后台
function Home() {
  const { loading, memberships, logout } = useSession()
  if (loading) return <Spin fullscreen />
  if (memberships.length) return <Navigate to={`/t/${memberships[0].tenant.id}/orders`} replace />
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
          <Route index element={<Navigate to="orders" replace />} />
          <Route path="orders" element={<Orders />} />
          <Route path="items" element={<Items />} />
          <Route path="shops" element={<Shops />} />
          <Route path="boosters" element={<Boosters />} />
          <Route path="members" element={<Members />} />
          <Route path="wallet" element={<WalletPage />} />
        </Route>
        <Route path="*" element={<Navigate to="/" replace />} />
      </Routes>
    </SessionProvider>
  )
}
