package planfile

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// ir.schema.json is embedded so the binary is self-contained. It is a copy of
// ../schema/ir.schema.json, kept in sync by `make sync-schema` and enforced by
// TestSchemaInSync.
//
//go:embed ir.schema.json
var irSchemaJSON []byte

const irSchemaURL = "https://planfile.dev/schema/ir.schema.json"

// ValidateIR checks an IR against the embedded ir.schema.json.
func ValidateIR(ir IR) error {
	schemaDoc, err := jsonschema.UnmarshalJSON(bytes.NewReader(irSchemaJSON))
	if err != nil {
		return fmt.Errorf("load schema: %w", err)
	}
	c := jsonschema.NewCompiler()
	if err := c.AddResource(irSchemaURL, schemaDoc); err != nil {
		return fmt.Errorf("add schema: %w", err)
	}
	sch, err := c.Compile(irSchemaURL)
	if err != nil {
		return fmt.Errorf("compile schema: %w", err)
	}

	irBytes, err := json.Marshal(ir)
	if err != nil {
		return err
	}
	inst, err := jsonschema.UnmarshalJSON(bytes.NewReader(irBytes))
	if err != nil {
		return err
	}
	if err := sch.Validate(inst); err != nil {
		return fmt.Errorf("IR failed schema validation: %w", err)
	}
	return nil
}
