import antfu from '@antfu/eslint-config'
import withNuxt from './.nuxt/eslint.config.mjs'

export default withNuxt(
  antfu({
    type: 'app',
    antislop: true,
    // Editor, CLI and CI must apply the same fixes.
    isInEditor: false,
  }, {
    // Demands pnpm install settings, such as trustPolicy, that aren't a lint concern.
    rules: { 'pnpm/yaml-enforce-settings': 'off' },
  }, {
    files: ['**/*.{ts,tsx,vue}'],
    rules: { 'ts/no-explicit-any': 'error' },
  }),
)
