import optimizeLocales from '@react-aria/optimize-locales-plugin'
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vitest/config'

// Адрес API для прокси /api в dev. Порт — из API_PORT: make dev-web берёт его из того же
// .env, что и make dev-api, поэтому разойтись они не могут. На сервере то же делает nginx
// (deploy/web/nginx.conf.template): сайт и API всегда на одном адресе, CORS не нужен.
const apiUrl = process.env.API_URL ?? `http://127.0.0.1:${process.env.API_PORT ?? '8080'}`
const proxy = { '/api': apiUrl }

export default defineConfig({
  plugins: [
    react(),
    // Из встроенных строк React Aria (подписи для экранных дикторов, даты) — только русские.
    { ...optimizeLocales.vite({ locales: ['ru-RU'] }), enforce: 'pre' },
  ],
  resolve: { tsconfigPaths: true },
  server: { port: 5173, strictPort: true, proxy },
  preview: { port: 4173, strictPort: true, proxy },
  // Почти весь основной файл — React и React Aria; 180 КБ в gzip для внутреннего сайта приемлемо.
  build: { chunkSizeWarningLimit: 700 },
  test: {
    environment: 'jsdom',
    include: ['src/**/*.test.{ts,tsx}'],
    setupFiles: ['./vitest.setup.ts'],
  },
})
