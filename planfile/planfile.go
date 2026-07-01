// Package planfile implements the open pricing-as-code format:
// parse/validate *.pf.hcl into the canonical IR, and decompile IR back to HCL.
// This Go package is the single HCL entry point; every other language consumes
// the emitted IR JSON (never HCL).
//
//   - Compile:    compile.go
//   - Decompile:  decompile.go
//   - ValidateIR: validate.go
//   - IR types:   ir.go
package planfile
