package utility

import (
	"image"
	"slices"

	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/internal/sim/kitty"
	"github.com/lotekrelay/matrix/style"
)

// KittyDialect is a terminal whose reading of the Kitty graphics protocol a [KittySim] follows.
type KittyDialect uint8

// Kitty graphics dialects.
const (
	KittyDialectKitty   KittyDialect = iota // Kitty itself.
	KittyDialectKonsole                     // Konsole, which has one store for all screens.
)

// String returns "kitty" or "konsole".
func (d KittyDialect) String() string {
	return kitty.Dialect(d).String()
}

// KittySim is the terminal's side of the Kitty graphics protocol. It finds output that breaks the protocol.
type KittySim struct {
	Dialect KittyDialect  // Terminal that it acts like.
	Cell    image.Point   // Size of a cell in pixels.
	Stats   KittySimStats // What it has counted.

	s *kitty.Sim
}

// KittySimPlacement is an image where a [KittySim] shows it.
type KittySimPlacement struct {
	ImageID     uint32          // ID of the image.
	PlacementID int64           // ID of the placement, or 0 or -1 if it has none.
	Rect        style.Rect      // Cells that it covers.
	ZIndex      int32           // Place in front of or behind text and other images.
	Source      image.Rectangle // Part of the image that shows, in pixels.
	ImageSize   image.Point     // Size of the whole image, in pixels.

	pix []byte // Pixels of the whole image.
}

// Pixels returns the part of the image that shows.
func (p KittySimPlacement) Pixels() *graphics.Framebuffer {
	return kitty.Crop(p.pix, p.ImageSize, p.Source)
}

// KittySimStats is what a [KittySim] has counted.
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

// NewKittySim returns a blank simulator.
func NewKittySim(dialect KittyDialect) *KittySim {
	s := &KittySim{Dialect: dialect}
	s.s = kitty.New(kitty.Settings{
		Dialect: (*kitty.Dialect)(&s.Dialect),
		Cell:    &s.Cell,
		Stats:   (*kitty.Stats)(&s.Stats),
	})
	return s
}

// Feed has s take in raw.
func (s *KittySim) Feed(raw string) {
	s.s.Feed(raw)
}

// Err returns everything that has broken the protocol so far, or nil.
func (s *KittySim) Err() error {
	return s.s.Err()
}

// Require fails the test if there is an error, and says in which phase of it.
func (s *KittySim) Require(tb TB, phase string) {
	tb.Helper()
	s.s.Require(tb, phase)
}

// TakeReplies returns what the terminal has answered since the last call.
func (s *KittySim) TakeReplies() string {
	return s.s.TakeReplies()
}

// AltScreen reports whether the alternate screen is on.
func (s *KittySim) AltScreen() bool {
	return s.s.AltScreen()
}

// Placements returns the images on the screen, from the back to the front.
func (s *KittySim) Placements() []KittySimPlacement {
	return kitty.PlacementsAs(s.s, func(p kitty.Placement) KittySimPlacement {
		return KittySimPlacement{p.ImageID, p.PlacementID, p.Rect, p.ZIndex, p.Source, p.ImageSize, p.Pix}
	})
}

// PlacementsAt returns those of them that cover any of rect.
func (s *KittySim) PlacementsAt(rect style.Rect) []KittySimPlacement {
	return slices.DeleteFunc(s.Placements(), func(p KittySimPlacement) bool { return p.Rect.Intersect(rect).Empty() })
}

// Shown returns the images on the screen as text that does not depend on the dialect, to compare two simulators by.
func (s *KittySim) Shown() []string {
	return s.s.Shown()
}

// StoredImages returns how many images the terminal keeps.
func (s *KittySim) StoredImages() int {
	return s.s.StoredImages()
}

// StoredBytes returns how many bytes their pixels take up.
func (s *KittySim) StoredBytes() int {
	return s.s.StoredBytes()
}
