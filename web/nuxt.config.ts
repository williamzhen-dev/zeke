import { env } from 'node:process'
import tailwindcss from '@tailwindcss/vite'

// These need the session cookie or the link token, so they render in the browser.
const clientOnly = { ssr: false }

// Nuxt DevTools runs in a same-origin frame.
const isDev = env.NODE_ENV === 'development'

export default defineNuxtConfig({
  modules: [
    '@nuxt/eslint',
    'shadcn-nuxt',
    '@nuxt/fonts',
    'nuxt-security',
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
  security: {
    headers: {
      contentSecurityPolicy: {
        'connect-src': ['\'self\''],
        'font-src': ['\'self\'', 'data:'],
        'frame-ancestors': [
          isDev ? '\'self\'' : '\'none\'',
        ],
      },
      xFrameOptions: isDev ? 'SAMEORIGIN' : 'DENY',
    },
    // The same limit as the API, checked before the proxy reads the body.
    requestSizeLimiter: { maxRequestSizeInBytes: 1024 * 1024 },
    // The API limits rates by caller and account, and checks request origins.
    rateLimiter: false,
    corsHandler: false,
    // Would reject legitimate passwords that look like markup.
    xssValidator: false,
    // Has no effect with this Vite version and warns on every build.
    removeLoggers: false,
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
