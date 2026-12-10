import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

// The pages, with every call sent on to the Kogo server.
export default defineConfig({
  plugins: [react()],
  server: { port: 5641, strictPort: true, proxy: { '/api': 'http://127.0.0.1:8641' } },
})
