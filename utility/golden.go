package utility

import (
	"image"

	"github.com/lotekrelay/matrix/internal/sim/golden"
)

// AssertGoldenText fails the test if got is not the text in the file at path. With UPDATE_GOLDEN set in the environment
// it writes the file.
func AssertGoldenText(tb TB, path string, got string) {
	tb.Helper()
	golden.Text(tb, path, got)
}

// AssertGoldenPNG fails the test if got is not the image in the file at path, under the terms of [AssertGoldenText].
func AssertGoldenPNG(tb TB, path string, got image.Image) {
	tb.Helper()
	golden.PNG(tb, path, got)
}
