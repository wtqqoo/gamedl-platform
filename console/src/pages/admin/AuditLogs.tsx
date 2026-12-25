import { useEffect, useState } from 'react'
import { adminApi, type Tenant } from '../../api'
import AuditLogs from '../../components/AuditLogs'

export default function AdminAuditLogs() {
  const [tenants, setTenants] = useState<Tenant[]>([])
  useEffect(() => {
    adminApi
      .tenants()
      .then((r) => setTenants(r.items))
      .catch(() => {})
  }, [])
  return <AuditLogs load={adminApi.auditLogs} tenants={tenants} intro="平台管理员和各商家在后台做过的动钱、改权限、改设置和导出数据的操作，不能修改或删除。" />
}
