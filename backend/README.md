# Zeke API

Go + Chi backend for booking appointments with tattoo artists.

## Requirements

Go 1.27+, Docker with Compose, and Make. Other tools run at pinned versions
through `go run`, so the first use of each takes a while to compile.

## Getting started

```sh
cp .env.example .env
make db-up        # Postgres 18 on localhost:5433
make migrate-up
make dev          # http://localhost:8080
```

Run `make check` before pushing, and `make help` for all targets.

## Configuration

The API reads environment variables only; the Makefile loads `.env` for local use.

| Variable               | Default       | Notes                                        |
|------------------------|---------------|----------------------------------------------|
| `DATABASE_URL`         | required      | Postgres connection string; see [Database TLS](#database-tls) |
| `APP_ENV`              | `development` | `production` enables JSON logs and HSTS      |
| `PORT`                 | `8080`        |                                              |
| `LOG_LEVEL`            | `info`        | `debug`, `info`, `warn`, `error`             |
| `DB_MAX_CONNS`         | `10`          |                                              |
| `CORS_ALLOWED_ORIGINS` | none          | Comma-separated exact origins; no wildcards  |

## Endpoints

| Path       | Purpose                                                 |
|------------|---------------------------------------------------------|
| `/healthz` | Liveness: the process is up                             |
| `/readyz`  | Readiness: the database answers (503 otherwise)         |
| `/api/v1`  | Mount point for features (empty so far)                 |

Errors are returned as `application/problem+json` (RFC 9457). Every response
carries an `X-Request-Id` that also appears in the logs.

## Layout

```
cmd/api                  API entrypoint
cmd/migrate              migration runner: up | down | status
internal/config          environment configuration
internal/httpx           JSON, errors and request IDs
internal/server          HTTP server, middleware and routes
internal/database        connection pool, migrations, queries, sqlc output
```

Put each new feature in `internal/<feature>/` and mount its router in
`internal/server/routes.go`.

## Database changes

1. `make migrate-new name=add_something`, then write the up and down SQL.
2. Add queries under `internal/database/queries/`.
3. `make generate` and commit the generated code.
4. `make migrate-up`.

## Deployment

The image holds two binaries. Run `/migrate up` once per release, before
starting the new `/api`; the API never migrates on startup.

```sh
make docker-build
docker run --rm -e DATABASE_URL=... --entrypoint /migrate zeke-api up
docker run -p 8080:8080 -e DATABASE_URL=... zeke-api
```

HTTPS is expected to terminate at a proxy or platform load balancer in front.

### Shutdown

On SIGTERM the API drains requests for up to 25 seconds. Set the host's grace
period to at least 30 seconds, or it will cut requests off; Docker's default is
10 (`docker stop -t 30`).

### Database TLS

With `APP_ENV=production`, both binaries refuse to start if `DATABASE_URL` has
no `sslmode`, or uses `allow` or `prefer`, because those can silently fall back
to plaintext.

| `sslmode`     | Use when                                                         |
|---------------|------------------------------------------------------------------|
| `verify-full` | Recommended. Add `sslrootcert` if the provider has a private CA  |
| `verify-ca`   | The certificate's hostname can't match                           |
| `require`     | Last resort: encrypted, but the server's identity isn't checked  |
| `disable`     | Only over a trusted private network                              |
