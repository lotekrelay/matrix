package graphics

// Mode selects the pixel protocol or subcell glyph blitter for a pixel surface.
type Mode uint8

// Pixel rendering modes.
const (
	ModeAuto      Mode = iota // Choose the best supported mode automatically.
	ModeHalfBlock             // 1x2 subpixels per cell using half-block glyphs.
	ModeQuadrant              // 2x2 subpixels per cell using quadrant block glyphs.
	ModeSextant               // 2x3 subpixels per cell using sextant glyphs.
	ModeBraille               // 2x4 subpixels per cell using Braille patterns.
	ModeASCII                 // 1x1 luminance cells using ASCII characters.
	ModeSixel                 // Sixel pixel graphics.
	ModeKitty                 // Kitty pixel graphics.
)

// String returns the lowercase identifier for m.
func (m Mode) String() string {
	panic("not implemented")
}

// ObjectFit controls how a [Framebuffer] scales or crops to fill its container.
type ObjectFit uint8

// Image fit modes.
const (
	FitContain ObjectFit = iota // Scale to fit inside bounds while preserving aspect ratio.
	FitFill                     // Stretch to fill bounds without preserving aspect ratio.
	FitCover                    // Center-crop and scale to cover bounds completely.
)

// AspectFitCells returns cell dimensions within [1..maxW] x [1..maxH] that
// preserve the pixel aspect ratio of fb for a given cell pixel size.
func AspectFitCells(fb *Framebuffer, maxW, maxH, cellW, cellH int) (w, h int) {
	panic("not implemented")
}
