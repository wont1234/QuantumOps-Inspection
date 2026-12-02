import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import tailwindcss from '@tailwindcss/vite'
import { fileURLToPath, URL } from 'node:url'

// https://vite.dev/config/
export default defineConfig({
  plugins: [vue(), tailwindcss()],
  resolve: {
    alias: {
      '@': fileURLToPath(new URL('./src', import.meta.url))
    }
  },
  optimizeDeps: {
    include: ['js-yaml']
  },
  build: {
    rollupOptions: {
      output: {
        manualChunks(id) {
          if (id.includes('node_modules/three')) return 'vendor-three'
          if (id.includes('node_modules/echarts')) return 'vendor-echarts'
          if (id.includes('node_modules/xterm')) return 'vendor-xterm'
        }
      }
    }
  },
  server: {
    port: 5173,
    host: "0.0.0.0",
    proxy: {
      '/api/v1/logs': {
        target: process.env.VITE_LOG_GATEWAY_URL || 'http://127.0.0.1:9880',
        changeOrigin: true,
        xfwd: true
      },
      '/api': {
        target: process.env.VITE_API_BASE_URL || 'http://127.0.0.1:9876',
        changeOrigin: true,
        xfwd: true,
        ws: true,  // 启用 WebSocket 代理
        cookieDomainRewrite: '',  // 重写 cookie domain
        cookiePathRewrite: '/'    // 重写 cookie path
      },
      '/oauth2': {
        target: process.env.VITE_API_BASE_URL || 'http://127.0.0.1:9876',
        changeOrigin: true,
        cookieDomainRewrite: '',  // 重写 cookie domain
        cookiePathRewrite: '/'    // 重写 cookie path
      }
    }
  }
})
