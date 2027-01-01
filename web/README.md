# Zeke web

Nuxt 4 front end for the Zeke booking system.

## Requirements

Node 24+ and pnpm (the version is pinned in `package.json`).

## Getting started

```sh
pnpm install
pnpm dev     # http://localhost:3000
```

## Checks

| Command          | Does                                              |
|------------------|---------------------------------------------------|
| `pnpm check`     | Everything below, as CI runs it                   |
| `pnpm lint`      | Lint and formatting (`pnpm lint:fix` to apply)    |
| `pnpm typecheck` | Type-check with `vue-tsc`                         |
| `pnpm test`      | Vitest in a Nuxt environment                      |
| `pnpm knip`      | Unused files, exports and dependencies            |

`pnpm build` makes the production build.
