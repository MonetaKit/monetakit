package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/monetakit/monetakit/adapterkit"
)

func TestWriteMigrations(t *testing.T) {
	dir := t.TempDir()
	migs := []adapterkit.Migration{
		{Key: "product:pro:price:US", FromID: "price_old", ToID: "price_new", Policy: "grandfather"},
	}
	writeMigrations(dir, "stripe", migs)
	writeMigrations(dir, "stripe", migs) // second run should increment the index

	mdir := filepath.Join(dir, "migrations")
	entries, err := os.ReadDir(mdir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("want 2 ledger files, got %d", len(entries))
	}

	data, err := os.ReadFile(filepath.Join(mdir, "0001_product_pro_price_US.json"))
	if err != nil {
		t.Fatal(err)
	}
	var rec migrationRecord
	if err := json.Unmarshal(data, &rec); err != nil {
		t.Fatal(err)
	}
	if rec.Index != 1 || rec.Provider != "stripe" || rec.FromID != "price_old" ||
		rec.ToID != "price_new" || rec.Policy != "grandfather" || rec.AppliedAt == "" {
		t.Errorf("bad ledger record: %+v", rec)
	}
	if _, err := os.Stat(filepath.Join(mdir, "0002_product_pro_price_US.json")); err != nil {
		t.Errorf("second run should append 0002_*: %v", err)
	}
}
