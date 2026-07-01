// Package planfile implements the open pricing-as-code format:
// parse/validate *.pf.hcl into the canonical IR, and decompile IR back to HCL.
// This Go package is the single HCL entry point; every other language consumes
// the emitted IR JSON (never HCL).
package planfile

import "errors"

// Compile parses one or more *.pf.hcl files (directory auto-merge) into an IR.
// TODO: parse with hashicorp/hcl/v2; resolve import blocks; expand shorthand
// (single-phase billing, trial); assign stable keys + content hashes.
func Compile(files []string) (IR, error) {
	return IR{}, notImplemented("Compile")
}

// Decompile renders an IR back into a *.pf.hcl Planfile. Drives `moneta import`
// (PSP read -> IR -> Planfile).
func Decompile(ir IR) (string, error) {
	return "", notImplemented("Decompile")
}

// ValidateIR checks an IR against schema/ir.schema.json.
// TODO: embed the schema and validate (santhosh-tekuri/jsonschema).
func ValidateIR(ir IR) error {
	return notImplemented("ValidateIR")
}

func notImplemented(fn string) error { return errors.New("planfile." + fn + ": not implemented") }
