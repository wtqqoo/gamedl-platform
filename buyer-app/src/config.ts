export { APP_NAME } from './brand'

// H5 和后端同域部署时用相对路径；App 打包时在 .env 里配完整地址。
export const API_BASE = (import.meta.env.VITE_API_BASE || '/api/v1').replace(/\/$/, '')
