# Web

- Nuxt 4 layout: app code lives in `app/`. Use `<script setup lang="ts">` and
  Nuxt's auto-imports.
- Keep typed API access in one place; components don't build API URLs or parse
  responses themselves.
- API errors are `application/problem+json` (`title`, `status`, `detail`,
  `request_id`). Show `detail` when present and handle it in that one place.
- Always show the time zone with appointment times.
- Add UI components with `pnpm dlx shadcn-vue@latest add <name>`.
- Component tests use `mountSuspended` from `@nuxt/test-utils/runtime`. Test
  behaviour a user would notice, starting with the inquiry form and scheduling
  flow.
- `pnpm lint:fix` handles formatting.
