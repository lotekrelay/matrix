// Package sim is behind package utility: the clock, the terminals and the golden files that programs are tested with.
// Each has a package below this one, and here is what they share, such as how output is taken apart.
package sim

// TB is what the simulators need of a test. It is utility.TB.
type TB interface {
	Helper()
	Fatalf(format string, args ...any)
	Cleanup(func())
}
