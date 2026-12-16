import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

export default defineConfig({
  plugins: [vue()],
  build: {
    outDir: 'dist',
    emptyOutDir: true,
    rollupOptions: {
      output: {
        manualChunks: {
          'vue-vendor': ['vue'],
          'ant-components': ['ant-design-vue'],
          'ant-icons': ['@ant-design/icons-vue'],
        },
      },
    },
  },
  server: {
    fs: { allow: ['.', '../assets'] },
    host: '0.0.0.0',
    proxy: {
      // Keep Host consistent with the browser Origin for local-only tools.
      '/api': { target: process.env.ZDS_API_URL || 'http://127.0.0.1:8080', changeOrigin: false },
    },
  },
})
