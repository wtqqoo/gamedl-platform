import { ref } from 'vue'
import { request } from './request'

// 网站备案号（后端环境变量 ICP_NO、POLICE_NO）。网页底部显示，整个页面只取一次。

export interface SiteInfo {
  icp_no: string
  police_no: string
  police_code: string
}

export const site = ref<SiteInfo | null>(null)
let loading: Promise<void> | undefined

export function loadSite() {
  loading ??= request<SiteInfo>('/site', { auth: false })
    .then((s) => {
      site.value = s
    })
    .catch(() => {
      loading = undefined // 下次进页面再试
    })
  return loading
}
