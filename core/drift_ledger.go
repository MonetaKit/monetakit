package core

import (
	"encoding/json"
	"os"
	"strings"
	"time"

	"github.com/monetakit/monetakit/adapterkit"
)

// The drift ledger is an append-only JSONL timeline of out-of-band changes to
// managed objects (one DriftEntry per line, schema/drift.schema.json). Unlike
// Terraform's poll-time drift snapshot, it accumulates continuously from webhooks.

// AppendDrift records a detected drift as the next ledger entry and returns it.
// affected >= 0 records the active-subscription impact (the major-impact indicator
// for structural drift); pass affected < 0 when impact was not assessed.
func AppendDrift(ledgerPath, provider string, d adapterkit.Drift, affected int) (DriftEntry, error) {
	e := DriftEntry{
		FormatVersion: FormatVersion,
		Index:         nextDriftIndex(ledgerPath),
		DetectedAt:    time.Now().UTC().Format(time.RFC3339),
		Provider:      provider,
		Kind:          d.Kind,
		Key:           d.Key,
		Object:        d.Object,
		Field:         d.Field,
		Before:        d.Expected,
		After:         d.Actual,
		Reason:        d.Detail,
	}
	if affected >= 0 {
		e.Impact = &DriftImpact{AffectedSubscriptions: affected}
	}
	line, err := json.Marshal(e)
	if err != nil {
		return e, err
	}
	f, err := os.OpenFile(ledgerPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return e, err
	}
	defer f.Close()
	_, err = f.Write(append(line, '\n'))
	return e, err
}

// ReadDrift returns the ledger's entries in order (nil if the file is absent).
func ReadDrift(ledgerPath string) ([]DriftEntry, error) {
	b, err := os.ReadFile(ledgerPath)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []DriftEntry
	for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var e DriftEntry
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			return out, err
		}
		out = append(out, e)
	}
	return out, nil
}

func nextDriftIndex(path string) int {
	b, err := os.ReadFile(path)
	if err != nil {
		return 1
	}
	n := 0
	for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		if strings.TrimSpace(line) != "" {
			n++
		}
	}
	return n + 1
}
