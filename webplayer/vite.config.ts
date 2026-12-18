import { defineConfig, loadEnv } from 'vite'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, process.cwd(), '')
  const target = env.VITE_PROXY_TARGET || 'https://musicapp-api-production.up.railway.app'
  return {
    base: mode === 'production' ? '/music/' : '/',
    plugins: [react(), tailwindcss()],
    server: {
      port: 5174,
      proxy: {
        '/v1': { target, changeOrigin: true, secure: true },
      },
    },
    build: {
      outDir: '../internal/webplayer/dist',
      emptyOutDir: true,
    },
  }
})
