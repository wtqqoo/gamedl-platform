import { createContext, useCallback, useContext, useEffect, useState, type ReactNode } from 'react'
import { api, type Membership, type User } from './api'
import { clearTokens, isLoggedIn, onAuthChange, refreshToken } from './api/client'

interface Session {
  loggedIn: boolean
  user: User | null
  memberships: Membership[]
  loading: boolean
  reload: () => Promise<void>
  logout: () => void
}

const Ctx = createContext<Session | null>(null)

export function SessionProvider({ children }: { children: ReactNode }) {
  const [loggedIn, setLoggedIn] = useState(isLoggedIn())
  const [user, setUser] = useState<User | null>(null)
  const [memberships, setMemberships] = useState<Membership[]>([])
  const [loading, setLoading] = useState(isLoggedIn())

  useEffect(() => onAuthChange(() => setLoggedIn(isLoggedIn())), [])

  const reload = useCallback(async () => {
    if (!isLoggedIn()) return
    setLoading(true)
    try {
      const [u, m] = await Promise.all([api.me(), api.myTenants()])
      setUser(u)
      setMemberships(m)
    } catch {
      // 令牌失效时请求层已经退出登录
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    if (loggedIn) reload()
    else {
      setUser(null)
      setMemberships([])
      setLoading(false)
    }
  }, [loggedIn, reload])

  const logout = useCallback(() => {
    const rt = refreshToken()
    clearTokens()
    if (rt) api.logout(rt).catch(() => {})
  }, [])

  return <Ctx.Provider value={{ loggedIn, user, memberships, loading, reload, logout }}>{children}</Ctx.Provider>
}

export function useSession() {
  const s = useContext(Ctx)
  if (!s) throw new Error('useSession outside SessionProvider')
  return s
}
