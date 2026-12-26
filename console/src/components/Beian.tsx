import { useEffect, useState } from 'react'
import { Flex } from 'antd'
import { request } from '../api/client'

// 备案号（后端环境变量 ICP_NO、POLICE_NO），登录页底部显示。没配置时什么都不显示。
interface SiteInfo {
  icp_no: string
  police_no: string
  police_code: string
}

export default function Beian({ style }: { style?: React.CSSProperties }) {
  const [site, setSite] = useState<SiteInfo | null>(null)
  useEffect(() => {
    request<SiteInfo>('/site', { auth: false })
      .then(setSite)
      .catch(() => {})
  }, [])
  if (!site?.icp_no && !site?.police_no) return null
  const link = { color: 'rgba(0,0,0,0.45)', fontSize: 12 }
  return (
    <Flex className="beian" gap={16} wrap justify="center" style={style}>
      {site.icp_no && (
        <a href="https://beian.miit.gov.cn/" target="_blank" rel="noopener noreferrer" style={link}>
          {site.icp_no}
        </a>
      )}
      {site.police_no && (
        <a href={`https://beian.mps.gov.cn/#/query/webSearch?code=${site.police_code}`} target="_blank" rel="noopener noreferrer" style={link}>
          {site.police_no}
        </a>
      )}
    </Flex>
  )
}
