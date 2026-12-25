import { useCallback } from 'react'
import { Navigate } from 'react-router'
import { useTenant } from '../../layouts/TenantLayout'
import AuditLogs from '../../components/AuditLogs'

// 本店的操作日志：店里的人和平台对本店做过的退款、提现、成员和打手变动、改价格等
export default function TenantAuditLogs() {
  const { api, can } = useTenant()
  const load = useCallback((q: { action?: string }, before?: number) => api.auditLogs(q.action, before), [api])
  if (!can('admin')) return <Navigate to="../orders" replace />
  return <AuditLogs load={load} intro="店里的人和平台对本店做过的退款、提现、成员和打手变动、商品改价、群推送设置和导出对账表，都记在这里，不能修改或删除。" />
}
