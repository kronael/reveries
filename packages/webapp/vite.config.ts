import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'
import injectAppState from './vite/inject-app-state'

const target = process.env.REVERIES_SERVER_URL || 'http://localhost:3000'
const proxy = Object.fromEntries(['/api', '/files'].map(prefix => [prefix, {target, changeOrigin: true}]))

export default defineConfig({
  base: '',
  build: {outDir: 'dist', sourcemap: true, minify: 'terser', terserOptions: {compress: {passes: 3}}},
  plugins: [react(), tailwindcss(), injectAppState({state: {sources: []}})],
  resolve: {extensions: ['.ts', '.tsx', '.json']},
  server: {proxy},
})
