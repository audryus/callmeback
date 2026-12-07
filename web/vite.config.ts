import { paraglideVitePlugin } from '@inlang/paraglide-js'
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

// https://vite.dev/config/
export default defineConfig({
  plugins: [
    react(),
    // English at /, the other languages under a prefix: /pt-BR/…, /de/….
    // The language is always in the URL, so each has its own indexable page.
    paraglideVitePlugin({
      project: './project.inlang',
      outdir: './src/lib/paraglide',
      strategy: ['url', 'baseLocale'],
    }),
  ],
  server: {
    // In dev, Vite serves the UI and forwards API calls and captures to the
    // Go server.
    proxy: { '/api': 'http://localhost:8080', '/c/': 'http://localhost:8080', '/f/': 'http://localhost:8080' },
  },
})
