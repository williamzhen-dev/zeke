export default defineNuxtConfig({
  modules: ['@nuxt/eslint'],
  devtools: { enabled: true },
  compatibilityDate: '2025-07-15',
  eslint: {
    // @antfu/eslint-config registers the plugins; Nuxt only adds its project paths.
    config: { standalone: false },
  },
})
