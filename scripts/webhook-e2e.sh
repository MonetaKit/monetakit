#!/usr/bin/env bash
# Integration: drive the webhook receiver with REAL Stripe test events.
# Requires the Stripe CLI logged in. Mutates the Stripe TEST account (trigger
# creates objects). Opt-in — run via `make webhook-e2e`.
set -euo pipefail

PORT="${PORT:-8788}"
LOG="$(mktemp)"
BIN="$(mktemp -d)/webhookd"
go build -o "$BIN" ./cmd/webhookd

echo "→ webhook signing secret from stripe listen"
SECRET="$(stripe listen --print-secret)"

echo "→ starting webhookd on :$PORT"
STRIPE_WEBHOOK_SECRET="$SECRET" "$BIN" --addr ":$PORT" >"$LOG" 2>&1 &
RECV=$!
echo "→ forwarding Stripe webhooks -> localhost:$PORT/webhooks/stripe"
stripe listen --forward-to "localhost:$PORT/webhooks/stripe" >/dev/null 2>&1 &
LISTEN=$!
trap 'kill $RECV $LISTEN 2>/dev/null || true' EXIT
sleep 4

for ev in customer.subscription.created invoice.payment_failed customer.subscription.deleted; do
  echo "→ stripe trigger $ev"
  stripe trigger "$ev" >/dev/null 2>&1 || echo "  (trigger $ev failed)"
  sleep 3
done
sleep 2

echo "=== received (verified + normalized) ==="
grep -E 'EVENT|REJECTED' "$LOG" || { echo "FAIL: no events received"; exit 1; }
grep -q REJECTED "$LOG" && { echo "FAIL: some events failed signature verification"; exit 1; }
grep -q 'type=canceled' "$LOG" && echo "PASS: real Stripe events verified + normalized"
