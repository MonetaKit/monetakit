.PHONY: build test test-race cover test-integration test-e2e lint fmt sync-schema tidy

build: ## compile the Go spine
	go build ./...

test: ## fast unit tests
	go test ./...

test-race:
	go test -race ./...

cover:
	go test -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out | tail -1

test-integration: ## opt-in: needs PSP test keys / Postgres
	go test -tags integration ./...

test-e2e: ## opt-in: CLI end-to-end
	go test -tags e2e ./...

lint:
	test -z "$$(gofmt -l .)" || (gofmt -l . && exit 1)
	go vet ./...

fmt:
	gofmt -w .

# Copy the canonical schema into packages that embed it (enforced by TestSchemaInSync).
sync-schema:
	cp schema/ir.schema.json planfile/ir.schema.json

tidy:
	go mod tidy
