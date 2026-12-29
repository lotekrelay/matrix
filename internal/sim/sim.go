// Package sim provides shared test-simulation primitives backing package utility,
// including terminal output tokenization and the minimal test interface used by
// its subpackages (clock, golden, harness, term, and vt).
package sim

// TB is the subset of [testing.TB] required by simulation helpers, matching utility.TB.
type TB interface {
	Helper()
	Fatalf(format string, args ...any)
	Cleanup(func())
}
