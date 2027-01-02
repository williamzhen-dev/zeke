import tailwindcss from '@tailwindcss/vite'

// These need the session cookie or the link token, so they render in the browser.
const clientOnly = { ssr: false }

export default defineNuxtConfig({
  modules: [
    '@nuxt/eslint',
    'shadcn-nuxt',
    '@nuxt/fonts',
  ],
  devtools: { enabled: true },
  compatibilityDate: '2025-07-15',
  runtimeConfig: {
    // Where the Go API listens; set NUXT_API_BASE when deploying.
    apiBase: 'http://localhost:8080',
  },
  routeRules: {
    '/': { redirect: '/dashboard' },
    '/dashboard': clientOnly,
    '/forgot-password': clientOnly,
    '/login': clientOnly,
    '/set-password': clientOnly,
  },
  eslint: {
    // @antfu/eslint-config registers the plugins; Nuxt only adds its project paths.
    config: { standalone: false },
  },
  css: ['~/assets/css/tailwind.css'],
  vite: {
    plugins: [
      tailwindcss(),
    ],
  },
  shadcn: {
    prefix: '',
    componentDir: '@/components/ui',
  },
})
