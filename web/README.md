# Zeke web

Nuxt 4 front end for the Zeke booking system.

## Requirements

Node 24+ and pnpm (the version is pinned in `package.json`).

## Getting started

```sh
pnpm install
pnpm dev     # http://localhost:3000
```

The app forwards `/api/v1/**` to the API at `http://localhost:8080`. Set
`NUXT_API_BASE` to point it elsewhere.

[`nuxt-security`](https://nuxt-security.vercel.app) sets the security headers.
The content security policy blocks requests to other origins and `eval`, and
request bodies over 1 MB are rejected. In production, HSTS covers every
subdomain of the site's host.

## Checks

| Command          | Does                                              |
|------------------|---------------------------------------------------|
| `pnpm check`     | Everything below, as CI runs it                   |
| `pnpm lint`      | Lint and formatting (`pnpm lint:fix` to apply)    |
| `pnpm typecheck` | Type-check with `vue-tsc`                         |
| `pnpm test`      | Vitest in a Nuxt environment                      |
| `pnpm knip`      | Unused files, exports and dependencies            |

`pnpm build` makes the production build.
