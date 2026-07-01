// Package planfile implements the open pricing-as-code format:
// parse/validate *.pf.hcl into the canonical IR, and decompile IR back to HCL.
// This Go package is the single HCL entry point; every other language consumes
// the emitted IR JSON (never HCL).
//
//   - Compile:    compile.go
//   - ValidateIR: validate.go
//   - IR types:   ir.go
package planfile

import "errors"

// Decompile renders an IR back into a *.pf.hcl Planfile. Drives `moneta import`
// (PSP read -> IR -> Planfile).
func Decompile(ir IR) (string, error) {
	return "", errors.New("planfile.Decompile: not implemented")
}
