import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

// https://vite.dev/config/
export default defineConfig({
  plugins: [react()],
  server: {
    proxy: {
      '/api/': process.env.GO_API_PROXY ?? 'http://localhost:8080',
      '/s/': process.env.GO_API_PROXY ?? 'http://localhost:8080',
    },
  },
})
