.PHONY: build test test-race cover cover-gate test-integration test-e2e lint fmt sync-schema fuzz-corpus tidy

build: ## compile the Go spine
	go build ./...

test: ## fast unit tests
	go test ./...

test-race:
	go test -race ./...

cover:
	go test -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out | tail -1

# Per-package coverage floor for the core logic packages (not global %, so CLI
# plumbing and stubs don't dilute the gate).
cover-gate:
	@bad=0; for pkg in planfile core adapterkit entitlements; do \
	  go test -coverprofile=/tmp/mk-cov-$$pkg.out ./$$pkg/... >/dev/null 2>&1; \
	  pct=$$(go tool cover -func=/tmp/mk-cov-$$pkg.out | awk '/^total:/{gsub(/%/,"",$$3); print $$3}'); \
	  awk -v p=$$pkg -v v=$$pct 'BEGIN{ if (v+0 < 75){ printf "FAIL %-10s %5.1f%% < 75%%\n", p, v; exit 1 } printf "ok   %-10s %5.1f%%\n", p, v }' || bad=1; \
	done; exit $$bad

test-integration: ## opt-in: needs PSP test keys / Postgres
	go test -tags integration ./...

test-e2e: ## opt-in: CLI end-to-end
	go test -tags e2e ./...

test-sdk: ## TS SDK + engine + planfile tests (Node type-stripping; no bun/vitest needed)
	node --experimental-strip-types --test packages/sdk/test/*.test.ts
	node --experimental-strip-types --experimental-sqlite --test packages/engine/test/*.test.ts
	node --experimental-strip-types --test packages/planfile/test/*.test.ts

lint:
	test -z "$$(gofmt -l .)" || (gofmt -l . && exit 1)
	go vet ./...

fmt:
	gofmt -w .

# Copy the canonical schema into packages that embed it (enforced by TestSchemaInSync).
sync-schema:
	cp schema/ir.schema.json planfile/ir.schema.json

# Regenerate the rating cross-fuzz corpus from the Go reference rater. Both raters
# replay it (rating/fuzz_test.go, packages/engine/test/fuzz.test.ts); rerun this
# after any intentional rating change, then commit the updated corpus.
fuzz-corpus:
	go run ./conformance/rating/fuzzgen

tidy:
	go mod tidy

webhook-e2e: ## opt-in: drive webhookd with real Stripe events (stripe listen + trigger)
	./scripts/webhook-e2e.sh
