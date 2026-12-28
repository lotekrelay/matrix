package utility

import "github.com/lotekrelay/matrix/graphics"

// AssertGoldenText compares got against the text snapshot at path, or updates it when UPDATE_GOLDEN is set.
func AssertGoldenText(tb TB, path string, got string) {
	panic("not implemented")
}

// AssertGoldenPNG compares fb pixel by pixel against the PNG at path, or updates it when UPDATE_GOLDEN is set.
func AssertGoldenPNG(tb TB, path string, fb *graphics.Framebuffer) {
	panic("not implemented")
}

// AssertGolden compares h.PlainText() against the golden text snapshot at path.
func (h *Harness) AssertGolden(path string) {
	panic("not implemented")
}

// AssertGoldenPNG renders h's framebuffer and compares it against the golden PNG at path.
func (h *Harness) AssertGoldenPNG(path string, cellW, cellH int) {
	panic("not implemented")
}
