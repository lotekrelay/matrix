package utility

import (
	"image"
	"slices"

	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/internal/sim/kitty"
	"github.com/lotekrelay/matrix/style"
)

// KittyDialect selects which terminal's Kitty graphics protocol behavior a [KittySim] emulates.
type KittyDialect uint8

// Kitty graphics protocol dialects.
const (
	KittyDialectKitty   KittyDialect = iota // Standard Kitty behavior.
	KittyDialectKonsole                     // Konsole behavior, sharing one image store across screens.
)

// String returns "kitty" or "konsole".
func (d KittyDialect) String() string {
	return kitty.Dialect(d).String()
}

// KittySim emulates the terminal side of the Kitty graphics protocol and validates emitted sequences.
type KittySim struct {
	Dialect KittyDialect  // Emulated terminal dialect.
	Cell    image.Point   // Cell dimensions in pixels.
	Stats   KittySimStats // Cumulative protocol statistics.

	s *kitty.Sim
}

// KittySimPlacement describes an active image placement tracked by [KittySim].
type KittySimPlacement struct {
	ImageID     uint32          // Uploaded image ID.
	PlacementID int64           // Placement ID, or 0 / -1 when unassigned.
	Rect        style.Rect      // Covered cell rectangle.
	ZIndex      int32           // Stacking order relative to text and other images.
	Source      image.Rectangle // Cropped source region in pixels.
	ImageSize   image.Point     // Full uploaded image dimensions in pixels.

	pix []byte // Raw pixel buffer of the uploaded image.
}

// Pixels returns the visible cropped region of the placed image.
func (p KittySimPlacement) Pixels() *graphics.Framebuffer {
	return kitty.Crop(p.pix, p.ImageSize, p.Source)
}

// KittySimStats records protocol counters and high-water marks for a [KittySim].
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

// NewKittySim creates an empty [KittySim] configured for dialect.
func NewKittySim(dialect KittyDialect) *KittySim {
	s := &KittySim{Dialect: dialect}
	s.s = kitty.New(kitty.Settings{
		Dialect: (*kitty.Dialect)(&s.Dialect),
		Cell:    &s.Cell,
		Stats:   (*kitty.Stats)(&s.Stats),
	})
	return s
}

// Feed parses raw terminal output and updates simulator state.
func (s *KittySim) Feed(raw string) {
	s.s.Feed(raw)
}

// Err returns accumulated protocol violation errors, or nil if none occurred.
func (s *KittySim) Err() error {
	return s.s.Err()
}

// Require fails tb if s has recorded any protocol errors, annotating the failure with phase.
func (s *KittySim) Require(tb TB, phase string) {
	tb.Helper()
	s.s.Require(tb, phase)
}

// TakeReplies drains and returns all terminal reply sequences generated since the previous call.
func (s *KittySim) TakeReplies() string {
	return s.s.TakeReplies()
}

// AltScreen reports whether the alternate screen buffer is currently active.
func (s *KittySim) AltScreen() bool {
	return s.s.AltScreen()
}

// Placements returns active image placements ordered back to front.
func (s *KittySim) Placements() []KittySimPlacement {
	return kitty.PlacementsAs(s.s, func(p kitty.Placement) KittySimPlacement {
		return KittySimPlacement{p.ImageID, p.PlacementID, p.Rect, p.ZIndex, p.Source, p.ImageSize, p.Pix}
	})
}

// PlacementsAt returns active image placements overlapping rect.
func (s *KittySim) PlacementsAt(rect style.Rect) []KittySimPlacement {
	return slices.DeleteFunc(s.Placements(), func(p KittySimPlacement) bool { return p.Rect.Intersect(rect).Empty() })
}

// Shown returns a dialect-independent text summary of active placements for cross-dialect comparison.
func (s *KittySim) Shown() []string {
	return s.s.Shown()
}

// StoredImages returns the number of images currently stored in terminal memory.
func (s *KittySim) StoredImages() int {
	return s.s.StoredImages()
}

// StoredBytes returns total pixel bytes currently stored in terminal memory.
func (s *KittySim) StoredBytes() int {
	return s.s.StoredBytes()
}
