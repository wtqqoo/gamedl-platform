import { useCallback, useRef, useState } from 'react'
import { Card, Flex, Select, Table, Tag, Typography } from 'antd'
import type { ColumnsType } from 'antd/es/table'
import type { AuditLog, AuditPage } from '../api'
import { fullTime } from '../format'
import { LoadMore, usePaged } from '../usePaged'

// 操作日志列表：商家后台和平台后台共用。平台多一列商家和 IP，可以按商家筛选。

const ROLE: Record<AuditLog['actor_role'], { text: string; color?: string }> = {
  platform: { text: '平台', color: 'blue' },
  owner: { text: '店主', color: 'gold' },
  admin: { text: '管理员' },
  staff: { text: '客服' },
}

export default function AuditLogs({
  load,
  tenants,
  intro,
}: {
  load: (q: { action?: string; tenant_id?: number }, before?: number) => Promise<AuditPage>
  tenants?: { id: number; name: string }[]
  intro: string
}) {
  const [action, setAction] = useState<string | undefined>()
  const [tenant, setTenant] = useState<number | undefined>()
  const [labels, setLabels] = useState<Record<string, string>>({})
  const platform = !!tenants
  const loadRef = useRef(load)
  loadRef.current = load

  const fetchPage = useCallback(
    async (before?: number) => {
      const p = await loadRef.current({ action, tenant_id: tenant }, before)
      setLabels(p.actions)
      return p
    },
    [action, tenant],
  )
  const list = usePaged(fetchPage)

  const columns: ColumnsType<AuditLog> = [
    {
      title: '时间',
      width: 170,
      render: (_, l) => (
        <span className="num" style={{ whiteSpace: 'nowrap' }}>
          {fullTime(l.created_at)}
        </span>
      ),
    },
    {
      title: '操作人',
      width: 160,
      render: (_, l) => (
        <Flex gap={6} align="center" wrap>
          <span>{l.actor_name}</span>
          <Tag color={ROLE[l.actor_role]?.color} style={{ marginInlineEnd: 0 }}>
            {ROLE[l.actor_role]?.text || l.actor_role}
          </Tag>
        </Flex>
      ),
    },
    ...(platform
      ? [{ title: '商家', width: 140, render: (_: unknown, l: AuditLog) => l.tenant_name || <Typography.Text type="secondary">平台</Typography.Text> }]
      : []),
    { title: '操作', width: 120, render: (_, l) => labels[l.action] || l.action },
    { title: '内容', render: (_, l) => l.summary },
    ...(platform ? [{ title: 'IP', width: 130, render: (_: unknown, l: AuditLog) => <span className="num">{l.ip}</span> }] : []),
  ]

  return (
    <Card
      title="操作日志"
      extra={
        <Flex gap={8} wrap>
          {tenants && (
            <Select
              allowClear
              showSearch={{ optionFilterProp: 'label' }}
              placeholder="全部商家"
              style={{ width: 180 }}
              value={tenant}
              onChange={setTenant}
              options={tenants.map((t) => ({ value: t.id, label: t.name }))}
            />
          )}
          <Select
            allowClear
            placeholder="全部操作"
            style={{ width: 160 }}
            value={action}
            onChange={setAction}
            options={Object.entries(labels)
              .filter(([, v], i, all) => all.findIndex(([, x]) => x === v) === i)
              .map(([k, v]) => ({ value: k, label: v }))}
          />
        </Flex>
      }
    >
      <Typography.Paragraph type="secondary">{intro}</Typography.Paragraph>
      <Table rowKey="id" size="small" loading={list.loading} dataSource={list.items} columns={columns} pagination={false} scroll={{ x: 760 }} />
      <LoadMore list={list} />
    </Card>
  )
}
