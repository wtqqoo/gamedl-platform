import { defineConfig } from 'vite'
import uni from '@dcloudio/vite-plugin-uni'
import { legalPages } from './legal-pages'

// 开发时 H5 页面和后端不同端口，用代理转发 /api，避免跨域。
// 后端地址可以用环境变量 API_TARGET 覆盖，默认本机 8080。
export default defineConfig({
  plugins: [uni(), legalPages()],
  server: {
    port: 5173,
    proxy: {
      '/api': { target: process.env.API_TARGET || 'http://localhost:8080', changeOrigin: true },
    },
  },
})
