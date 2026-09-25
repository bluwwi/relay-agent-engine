import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

// https://vite.dev/config/
export default defineConfig({
  plugins: [react(), tailwindcss()],
  server: {
    port: 5173,
    strictPort: true,
    proxy: {
      // The coordinator runs on 8080; Vite forwards API calls in development.
      '/cluster': 'http://127.0.0.1:8080',
      '/tasks': 'http://127.0.0.1:8080',
      '/deliveries': 'http://127.0.0.1:8090',
      '/runs': 'http://127.0.0.1:8080',
    },
  },
})
