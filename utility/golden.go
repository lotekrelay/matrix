package utility

import (
	"image"

	"github.com/lotekrelay/matrix/internal/sim/golden"
)

// AssertGoldenText compares got against the golden file at path and fails tb on mismatch. When UPDATE_GOLDEN is set in
// the environment, it writes got to path instead.
func AssertGoldenText(tb TB, path string, got string) {
	tb.Helper()
	golden.Text(tb, path, got)
}

// AssertGoldenPNG compares got against the golden PNG at path and fails tb on mismatch, respecting UPDATE_GOLDEN like
// [AssertGoldenText].
func AssertGoldenPNG(tb TB, path string, got image.Image) {
	tb.Helper()
	golden.PNG(tb, path, got)
}
