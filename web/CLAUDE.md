# Web

- Nuxt 4 layout: app code lives in `app/`. Use `<script setup lang="ts">` and
  Nuxt's auto-imports.
- All API calls go through `useApi`; components don't build API URLs or parse
  responses themselves.
- API errors are `application/problem+json` (`title`, `status`, `detail`,
  `request_id`). Show `detail` when present and handle it in that one place.
- Always show the time zone with appointment times.
- Validate forms with Regle and a Zod schema from `app/schemas/`; use
  `FormInput` for fields and `useSubmit` for the request.
- Add UI components with `pnpm dlx shadcn-vue@latest add <name>`.
- The content security policy (`nuxt-security`) blocks other origins and `eval`.
  Tests don't enforce it, so check new scripts or libraries in a browser.
- Component tests use `mountSuspended` from `@nuxt/test-utils/runtime`. Test
  behaviour a user would notice, starting with the inquiry form and scheduling
  flow.
- `pnpm lint:fix` handles formatting.
