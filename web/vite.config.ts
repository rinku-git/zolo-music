import { defineConfig, loadEnv } from 'vite'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'

// En desarrollo el panel habla con la API a través del proxy de Vite, así no
// hace falta CORS. Apunta al staging con:
//   $env:VITE_PROXY_TARGET = "https://musicapp-api-production.up.railway.app"; npm run dev
export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, process.cwd(), '')
  const target = env.VITE_PROXY_TARGET || 'http://localhost:8080'
  return {
    base: mode === 'production' ? '/admin/' : '/',
    plugins: [react(), tailwindcss()],
    server: {
      port: 5173,
      proxy: {
        '/v1': { target, changeOrigin: true, secure: true },
      },
    },
    // El binario de Go embebe el panel y lo sirve en /admin, así el despliegue
    // es un solo servicio y no hace falta CORS.
    build: {
      outDir: '../internal/webui/dist',
      emptyOutDir: true,
    },
  }
})
