---
name: code-cleanup
description: Remove bloat from the current diff — unused code, needless abstractions, duplicated helpers and tests that can't fail. Use after implementing a feature or non-trivial change, before reporting it done, and whenever asked to clean up, simplify or de-bloat recent code.
---

# Code cleanup

Work on the current diff only (`git diff HEAD` plus untracked files). Behaviour
must not change.

## Never edit generated code

`backend/internal/database/sqlc/` is off limits, including to the
`comment-cleanup` pass below. Unused-looking code there (`Querier`, `WithTx`)
is not a finding.

If a query added in this diff has no callers, delete it from the hand-written
SQL in `backend/internal/database/queries/` and run `make generate`. That is the
only way this skill may change sqlc output.

## The pass

1. **Unused code.** In `backend/`, run
   `go run golang.org/x/tools/cmd/deadcode@v0.54.0 ./...` (without `-test`, so
   code reached only by tests shows up). In `web/`, run `pnpm knip`. Remove what
   the diff added or orphaned.
2. **Needless structure.** Inline single-use wrappers, drop options and
   parameters nothing varies, and replace new helpers that duplicate an existing
   one.
3. **Tests.** Delete or strengthen any test that no realistic bug could fail:
   testing a mock, a getter or the framework, or accepting any error.
4. **Comments.** Run the `comment-cleanup` skill if it is available; otherwise
   apply the Code Comments rules in the root `CLAUDE.md`.
5. **Verify.** `make check` in `backend/`, `pnpm check` in `web/`, for each side
   the diff touches.

## Keep

- sqlc's `emit_interface` and the generated `Querier`, kept for future use.
- `httpx.DecodeJSON`, `decodeError` and `NewError` until the first write
  endpoint uses them.

## Report

What was removed, and any judgment call worth overruling. Keep it short.
