// 平台名称还没定，先用占位名，定了以后只改这里和 manifest.json。
export const APP_NAME = '代练市场'

// H5 和后端同域部署时用相对路径；App 打包时在 .env 里配完整地址。
export const API_BASE = (import.meta.env.VITE_API_BASE || '/api/v1').replace(/\/$/, '')
