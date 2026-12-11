import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

// 开发时 /api 转发给本机后端，后端地址可以用 API_TARGET 覆盖
export default defineConfig({
  plugins: [react()],
  server: {
    port: 5174,
    proxy: {
      '/api': { target: process.env.API_TARGET || 'http://localhost:8080', changeOrigin: true },
    },
  },
})
