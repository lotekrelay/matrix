package utility

import (
	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/style"
)

// KittyDialect selects which terminal's Kitty graphics protocol rules [KittySim] enforces.
type KittyDialect uint8

// Kitty graphics protocol dialects.
const (
	KittyDialectKitty   KittyDialect = iota // Standard Kitty semantics.
	KittyDialectKonsole                     // Konsole shared-store semantics.
)

// String returns "kitty" or "konsole".
func (d KittyDialect) String() string {
	panic("not implemented")
}

// PixelRect is a pixel-space crop rectangle inside a stored Kitty image.
type PixelRect struct {
	X int // Left pixel offset.
	Y int // Top pixel offset.
	W int // Crop width in pixels.
	H int // Crop height in pixels.
}

// KittySimPlacement describes one active image placement inside [KittySim].
type KittySimPlacement struct {
	ImageID     uint32     // Stored Kitty image ID.
	PlacementID int64      // Placement ID, or 0/-1 when unnumbered.
	Rect        style.Rect // Cell rectangle covered by the placement.
	ZIndex      int32      // Stacking z-index.
	Src         PixelRect  // Visible source pixel crop.
	ImageWidth  int        // Full stored image width in pixels.
	ImageHeight int        // Full stored image height in pixels.
}

// Pixels copies the visible Src pixel crop into a new [graphics.Framebuffer].
func (p KittySimPlacement) Pixels() *graphics.Framebuffer {
	panic("not implemented")
}

// KittySimStats records cumulative graphics protocol counters in [KittySim].
type KittySimStats struct {
	Uploads           int
	CompressedUploads int
	UploadRawBytes    int
	UploadWireBytes   int
	Puts              int
	Deletes           int
	DeleteAlls        int
	SixelImages       int
	Frames            int
	FailedPuts        int
	RejectedUploads   int
	ErrorReplies      int
	MaxImageID        uint32
	PeakStoredImages  int
	PeakStoredBytes   int
	PeakPlacements    int
}

// KittySim simulates terminal-side Kitty graphics state and checks protocol invariants.
type KittySim struct {
	Dialect      KittyDialect  // Enforced protocol dialect.
	CellWidthPx  int           // Simulated cell width in pixels.
	CellHeightPx int           // Simulated cell height in pixels.
	Stats        KittySimStats // Cumulative protocol telemetry.
}

// NewKittySim returns a blank [KittySim] configured for dialect.
func NewKittySim(dialect KittyDialect) *KittySim {
	panic("not implemented")
}

// Feed parses Kitty graphics, Sixel, and cursor sequences from raw and updates simulator state.
func (s *KittySim) Feed(raw string) {
	panic("not implemented")
}

// Consume calls Feed(raw) followed by Require(tb, phase).
func (s *KittySim) Consume(tb TB, phase, raw string) {
	panic("not implemented")
}

// Require fails tb if any protocol violation has been recorded.
func (s *KittySim) Require(tb TB, phase string) {
	panic("not implemented")
}

// Err returns all recorded protocol violations joined as a single error, or nil when clean.
func (s *KittySim) Err() error {
	panic("not implemented")
}

// TakeReplies returns and clears all queued terminal reply bytes.
func (s *KittySim) TakeReplies() string {
	panic("not implemented")
}

// AltScreen reports whether the simulator is currently in the alternate screen buffer.
func (s *KittySim) AltScreen() bool {
	panic("not implemented")
}

// Placements returns active placements on the current screen, bottom-most first.
func (s *KittySim) Placements() []KittySimPlacement {
	panic("not implemented")
}

// PlacementsAt returns active placements covering rect.
func (s *KittySim) PlacementsAt(rect style.Rect) []KittySimPlacement {
	panic("not implemented")
}

// Shown returns sorted canonical placement descriptions for dialect-independent comparisons.
func (s *KittySim) Shown() []string {
	panic("not implemented")
}

// PlacementCount returns the number of active placements on the current screen.
func (s *KittySim) PlacementCount() int {
	panic("not implemented")
}

// StoredImages returns the number of images currently held in the active store.
func (s *KittySim) StoredImages() int {
	panic("not implemented")
}

// StoredBytes returns the total decoded RGBA bytes across all stored images.
func (s *KittySim) StoredBytes() int {
	panic("not implemented")
}
