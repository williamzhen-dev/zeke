# Backend

## Domain rules

- **Double-booking:** prevent overlapping appointments for an artist with a
  database constraint. A check in Go alone lets two simultaneous requests both
  pass.
- **Time:** store instants as `timestamptz` and keep the artist's IANA time zone
  for display and reminder timing. Pass the current time into time-dependent
  logic so tests don't rely on the real clock.
- **Email:** never send inside a request or database transaction. Record the
  email in the same transaction as the change that caused it, then send it
  separately with retries. Sending must tolerate repeats, and a reminder must
  recheck that the appointment still stands.
- **Access:** scope every artist query by artist ID in the SQL, and test that one
  artist can't read or change another's data.
- **Privacy:** never log client contact details or inquiry text. The public
  inquiry endpoint needs input limits and abuse protection.

Where these apply, test overlapping bookings, daylight-saving changes, repeated
sends and cross-artist access.

## Code

- Features go in `internal/<feature>/`; `internal/auth` is the example. Each
  exposes `Routes`, passed to the server in `cmd/api`.
- Protect artist endpoints with `auth.RequireArtist` and read the caller with
  `auth.ArtistFrom`.
- Queue email through the outbox; `email.Worker` sends it.
- Handlers use `httpx.Handler`, `DecodeJSON`, `WriteJSON` and `httpx.Error`.
  Never expose internal errors. Pass the request context to every database and
  network call.
- Prefer small interfaces defined in the consuming package, like `server.Pinger`;
  the generated `sqlc.Querier` is for code that needs the full query set.
- Wrap errors with `%w` where that adds context.
- Never edit `internal/database/sqlc/` by hand, including during cleanup: change
  `queries/` or the migrations, then run `make generate`.
- Never edit a migration that has been merged.

## Tests

- Table-driven with `map[string]struct`, standard library only.
- Query tests use real Postgres from `internal/database/dbtest`, which skips
  them under `-short`.
