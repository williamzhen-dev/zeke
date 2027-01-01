#!/usr/bin/env bash
# Stop hook: keeps Claude working while a changed side of the repo fails its checks.
set -uo pipefail

MAX_ATTEMPTS=3

input=$(cat)
field() { jq -r "$1 // empty" <<<"$input"; }

[[ $(field .permission_mode) == plan ]] && exit 0

# cwd, not CLAUDE_PROJECT_DIR, so that worktrees check their own files.
cd "$(field .cwd)" 2>/dev/null
root=$(git rev-parse --show-toplevel 2>/dev/null)
[[ -f $root/.claude/hooks/verify.sh ]] || root=$CLAUDE_PROJECT_DIR
cd "$root" || exit 0

state="$(git rev-parse --absolute-git-dir)/claude-verify"
mkdir -p "$state"
attempts_file="$state/attempts-$(field .session_id)"
# Claude Code's own block cap resets on every tool call, so it can't end a fix loop.
[[ $(field .stop_hook_active) == true ]] || rm -f "$attempts_file"

tree_hash() {
  {
    git rev-parse HEAD
    git diff HEAD --binary -- "$1"
    git ls-files --others --exclude-standard -z -- "$1" | xargs -0 -r sha256sum
  } | sha256sum | cut -d' ' -f1
}

failures=""
for side in backend web; do
  [[ -n $(git status --porcelain -- "$side") ]] || continue
  [[ $(tree_hash "$side") == "$(cat "$state/$side.passed" 2>/dev/null)" ]] && continue

  case $side in
    backend) format=(make -s fmt) check=(make -s check) ;;
    web) format=(pnpm -s lint:fix) check=(pnpm -s check) ;;
  esac
  # Whatever can't be auto-fixed is reported by the check.
  (cd "$side" && "${format[@]}") >/dev/null 2>&1
  if output=$(cd "$side" && "${check[@]}" 2>&1); then
    tree_hash "$side" >"$state/$side.passed"
  else
    failures+="== $side: '${check[*]}' failed =="$'\n'
    failures+="$(grep -v 'deprecated rule' <<<"$output" | tail -n 60)"$'\n'
  fi
done

if [[ -z $failures ]]; then
  rm -f "$attempts_file"
  exit 0
fi

attempts=$(($(cat "$attempts_file" 2>/dev/null || echo 0) + 1))
if ((attempts > MAX_ATTEMPTS)); then
  jq -n --arg message "Checks still fail after $MAX_ATTEMPTS attempts. Run them yourself before relying on this change." \
    '{systemMessage: $message}'
  exit 0
fi
echo "$attempts" >"$attempts_file"
printf '%s' "$failures" >&2
exit 2
