#!/usr/bin/env bash
# Vector-first guard — mechanizes conformance/README.md's rule "adding a behavior
# means adding a vector here first": fail if a change touches behavior-defining
# source without also touching conformance/. Reads changed paths on stdin, one
# per line (the CI step pipes `git diff --name-only` in).
#
# Escape hatch for a pure refactor / non-behavioral change: put [no-conformance]
# in a commit message, or add the `no-conformance` PR label — both handled by the
# caller (.github/workflows/ci.yml), which skips this script entirely.
set -euo pipefail

# Behavior-defining sources that have (or should have) conformance coverage.
# Test files are excluded below, so changing only tests never trips the guard.
guarded='^(rating/[^/]*\.go|engine/engine\.go|scheduler/scheduler\.go|store/[^/]*\.go|entitlements/entitlements\.go|adapters/stripe/stripe\.go|packages/engine/src/[^/]*\.ts|packages/sdk/src/(entitlements|webhook)\.ts)$'

files="$(cat)"
touched="$(printf '%s\n' "$files" | grep -E "$guarded" | grep -vE '(_test\.go|\.test\.ts)$' || true)"
conf="$(printf '%s\n' "$files" | grep -E '^conformance/' || true)"

if [ -n "$touched" ] && [ -z "$conf" ]; then
  echo "✗ vector-first guard: behavior-defining source changed with no conformance/ change:"
  printf '%s\n' "$touched" | sed 's/^/    /'
  echo
  echo "  Add or adjust a vector under conformance/ for the behavior change, or — if this"
  echo "  is a pure refactor with no behavior change — put [no-conformance] in the commit"
  echo "  message (or add the 'no-conformance' PR label)."
  exit 1
fi
echo "✓ vector-first guard: ok"
