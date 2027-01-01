---
name: github-pr
description: Branch, commit, open a pull request, get CI green and squash-merge for this repo. Use when the user asks to commit, push, open or update a PR, fix a failing PR check, or merge.
---

# Pull requests

Do only the steps the user asked for: "commit" is not "push", and "open a PR" is
not "merge".

## Branch

Never commit on `main`. Name branches `<type>/<issue>-<slug>`, such as
`fix/42-cancelled-reminder`; leave out the number if there is no issue.

    git fetch origin
    git switch -c <branch> origin/main

If uncommitted changes stop the switch, tell the user. Don't stash or discard
them.

## Commit

1. Meet the definition of done in the root `CLAUDE.md`.
2. Stage by path, never `git add -A`. Leave changes that belong to other work
   alone and mention them.
3. Read `git diff --cached`. The repo is public: no secrets or personal data.
4. Use the PR title format for the message. Commits are squashed, so they only
   need to help the reviewer.

## Open

1. One concern per PR. Propose a split if the diff has several.
2. Title: `<type>(<scope>): <summary>`, imperative, at most 72 characters, no
   trailing period. Types: `feat fix refactor perf docs test ci chore`. Scope is
   `backend` or `web`, left out when both or neither apply. Use `!` before the
   colon for a breaking change.
3. Body: fill in `.github/pull_request_template.md`. Title and body become the
   commit on `main`, so explain why, keep it short, and list only tests that
   were run. Remove the `Closes` line if there is no issue.
4. `git push -u origin HEAD`, then
   `gh pr create --title … --body-file <file>`.

## Get CI green

Run `gh pr checks --watch`; just after a push it can report no checks yet, so
retry. Read failures with `gh run view <run-id> --log-failed`, reproduce them
locally, fix the cause and push. Never skip a test, loosen a rule or change the
ruleset to get past a check.

## Merge

Only when the user asks for this PR to be merged:

1. `gh pr merge --squash --auto` merges once every required check passes.
2. If the branch is behind `main`, run `gh pr update-branch`; CI runs again.
3. Once `gh pr view --json state` says `MERGED`, run `git switch main`,
   `git pull --ff-only` and `git branch -D <branch>`. Squashing makes
   `git branch -d` refuse.
