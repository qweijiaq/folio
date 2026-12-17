import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

export default defineConfig({
  plugins: [vue()],
  build: {
    rollupOptions: {
      output: {
        manualChunks(id) {
          if (id.includes('/node_modules/highlight.js/')) return 'syntax-highlight'
        }
      }
    }
  },
  worker: { format: 'es', rollupOptions: { output: {
    entryFileNames: 'assets/diagram-[name]-[hash].js',
    chunkFileNames: 'assets/diagram-[name]-[hash].js'
  } } },
  server: {
    port: 5173,
    strictPort: true,
    proxy: {
      '/api': {
        target: 'http://127.0.0.1:8080',
        changeOrigin: true,
        ws: true
      },
      '/uploads': {
        target: 'http://127.0.0.1:8080',
        changeOrigin: true
      },
      '/feed.xml': {
        target: 'http://127.0.0.1:8080',
        changeOrigin: true
      },
      '/sitemap.xml': {
        target: 'http://127.0.0.1:8080',
        changeOrigin: true
      },
      '/robots.txt': {
        target: 'http://127.0.0.1:8080',
        changeOrigin: true
      }
    }
  }
})
