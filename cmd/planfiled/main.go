// Command planfiled is the MonetaKit self-managed recurring engine: durable
// scheduler, idempotent ledger, dunning, webhook ingestion. Stateless-over-
// Postgres so the process is disposable; runs self-hosted or as the cloud tier.
package main

import "fmt"

func main() {
	fmt.Println("planfiled — MonetaKit recurring engine (scaffold)")
	// TODO: HTTP (webhooks + entitlement API), Postgres-backed durable queue
	// (SELECT … FOR UPDATE SKIP LOCKED), charge executor, dunning, invoicing.
}
