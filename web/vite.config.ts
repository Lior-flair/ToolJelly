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
  server: { proxy: { '/api': 'http://localhost:8080' } },
})
