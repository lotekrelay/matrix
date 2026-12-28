// Package surface draws surfaces for Pixel Mode: their round corners, rims, relief and shadows, as images around an
// inside that stays cells. It also draws the built-in icons.
package surface

import (
	"image"
	"math"

	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/internal/chroma"
	"github.com/lotekrelay/matrix/internal/pack"
	"github.com/lotekrelay/matrix/style"
)

// Look is everything that the picture of a surface depends on. Its colors must not depend on the scheme.
type Look struct {
	Size style.Size  // Cells that the element takes up.
	Cell image.Point // Size of a cell in pixels; not set, it is 10 by 20.

	Page style.Color // What the surface is on, for the most part. It counts as the color of cells without one.
	Fill style.Color // What it is filled with. One with alpha makes it glass; not set or transparent, it has none.
	Rim  style.Color // Hairline around it; not set or transparent, it has none.
	// Glint leaves only the sides of the rim that the light falls on.
	Glint bool

	Radius style.Radius // Rounding of its corners; RadiusAuto counts as RadiusMD.
	Relief style.Relief // Shape that Elevation gives it; with ReliefAuto it is flat where it is raised.
	// Elevation is a [style.Elevation], or a value in between two of them for a surface that is moving.
	Elevation float64

	Shadow          bool        // Whether it casts a shadow.
	ShadowColor     style.Color // Color of that; not set, it is a light and a shadow in the colors below.
	Light           style.Side  // Corner that light falls from; not set, it is the top left.
	ShadowLight     style.Color // Color of lit edges.
	ShadowDark      style.Color // Color of shaded edges.
	ShadowIntensity float64     // That of the theme. Not set, it is 0.06.

	Ripple style.Ripple // Rings that keep running from its edge or toward it.
	Phase  float64      // How far they have got, of which only the fraction counts.
}

// Picture is a surface as a terminal shows it. Its rectangles are in cells from the top left corner of the element.
type Picture struct {
	Area  style.Rect // All cells that it shows in. A shadow takes up one more on each side of the element.
	Fill  style.Rect // Cells to give Look.Fill as their background. The others keep that of what is behind them.
	Parts []Part     // Images for the cells of Area around Fill, none of which overlap.
}

// Part is an image that shows a part of a surface.
type Part struct {
	Rect   style.Rect
	Pixels *graphics.Framebuffer // Shared by all surfaces that look the same, so it must not be changed.
	Hash   uint64                // The same for the same pixels, and never 0.
	Opaque bool                  // Whether every pixel is opaque.
}

// Draw returns the picture of a surface.
//
// Its images are transparent where what is behind the surface shows. For terminals that cannot show it through an
// image, behind has the cells of the screen before the surface is drawn, and the element is at the given point in them:
// the images are then drawn over the backgrounds of these cells, and are opaque.
//
// Images are kept for the next time that a surface with the same look is drawn. Draw may be called from several
// goroutines.
func Draw(look Look, behind *graphics.Buffer, at style.Point) Picture {
	look.settle()
	c := look.cut()
	pic := Picture{Area: c.area, Fill: c.fill}
	if !c.edged {
		return pic
	}

	parts := c.parts()
	k := key{look: look.shared()}
	kept := &lasting
	b := builder{look: &look, cut: &c}
	if behind != nil {
		b.ground = newGround(behind, at, look.Page, parts[:])
		k.opaque, k.ground = true, b.ground.hash
		if !b.ground.even {
			kept = &passing
		}
	}
	if look.ripples() || look.Elevation != math.Trunc(look.Elevation) {
		kept = &passing
	}
	images := kept.get(k, func() (set imageSet) {
		draw := b.preparePart()
		for i, r := range parts {
			if !r.Empty() {
				set[i] = newDrawing(draw(r))
			}
		}
		return set
	})
	pic.Parts = make([]Part, 0, len(parts))
	for i, r := range parts {
		if !r.Empty() {
			img := images[i]
			pic.Parts = append(pic.Parts, Part{Rect: r, Pixels: img.pixels, Hash: img.hash, Opaque: img.opaque})
		}
	}
	return pic
}

// Bounds returns the Area and the Fill of the picture of a surface without drawing it.
func (l Look) Bounds() (area, fill style.Rect) {
	l.settle()
	c := l.cut()
	return c.area, c.fill
}

const (
	referenceHeight = 16.0 // Height of a cell that lengths are given for. For others, they are scaled.
	phaseSteps      = 240  // Different pictures of a ripple.
	levelSteps      = 16   // Different pictures between two levels.
)

var defaultCell = image.Pt(10, 20)

// settle gives everything in l that is not set its value, and one value to everything that looks the same.
func (l *Look) settle() {
	if l.Cell.X <= 0 || l.Cell.Y <= 0 {
		l.Cell = defaultCell
	}
	if isUnset(l.Page) {
		l.Page = style.Color(chroma.DarkPage)
	}
	for _, c := range [...]*style.Color{&l.Page, &l.Fill, &l.Rim, &l.ShadowLight, &l.ShadowDark, &l.ShadowColor} {
		if *c == style.DefaultColor {
			*c = l.Page
		} else if *c != style.NoColor {
			*c = style.Color(chroma.Flat(uint64(*c)))
		}
	}
	if l.Light&(style.Left|style.Right) == 0 {
		l.Light |= style.Left
	}
	if l.Light&(style.Top|style.Bottom) == 0 {
		l.Light |= style.Top
	}
	switch {
	case !(l.Elevation > float64(style.Flat)): // Also what is not a number.
		l.Elevation = 0
	default:
		l.Elevation = min(max(l.Elevation, float64(style.MinElevation)), float64(style.MaxElevation))
		l.Elevation = math.Round(l.Elevation*levelSteps) / levelSteps
	}
	if !(l.ShadowIntensity > 0) {
		l.ShadowIntensity = defaultDepth
	}
	if l.Ripple == style.RippleNone || math.IsNaN(l.Phase) || math.IsInf(l.Phase, 0) {
		l.Ripple = style.RippleAuto
	}
	if l.Ripple == style.RippleAuto {
		l.Phase = 0
	} else {
		l.Phase = math.Mod(math.Round((l.Phase-math.Floor(l.Phase))*phaseSteps), phaseSteps) / phaseSteps
	}
}

// isUnset reports whether c leaves the color to what is behind it, or to the terminal.
func isUnset(c style.Color) bool {
	kind := pack.KindOf(uint64(c))
	return c == style.NoColor || kind == pack.ColorDefault || kind == pack.ColorTransparent
}

// shared returns l without what its images do not depend on.
func (l *Look) shared() Look {
	if l.Size.H > 1 {
		return *l
	}
	// Only the ends of a single row are images, and nothing but its fill shows in them.
	return Look{
		Size: style.Size{W: min(l.Size.W, smallWidth+1), H: 1},
		Cell: l.Cell, Page: l.Page, Fill: l.Fill, Radius: l.Radius,
	}
}

func (l *Look) ripples() bool {
	return l.Ripple != style.RippleAuto && l.Size.H > 1
}

// casts reports whether the surface has a shadow. One that is sunk in has only if it has a raised rim.
func (l *Look) casts() bool {
	return l.Shadow && (l.Elevation >= 0 || l.Relief == style.ReliefWell)
}

// cut is how a surface is divided into images and cells, relative to its element.
type cut struct {
	area, fill style.Rect
	edged      bool // Whether there are images around the fill.
	halo       int  // Cells around the element that its shadow takes up.
}

func (l *Look) cut() (c cut) {
	c.area.Size = l.Size
	c.fill = c.area
	c.edged = l.isEdged()
	switch {
	case !c.edged:
	case l.Size.H == 1:
		c.fill = grown(c.area, -1, 0)
	default:
		c.fill = grown(c.area, -1, -1)
		if l.casts() && l.Size.W >= 3 && l.Size.H >= 3 {
			c.halo = 1
			c.area = grown(c.area, 1, 1)
		}
	}
	return c
}

// isEdged reports whether the edge of the surface is anything but the end of its fill.
func (l *Look) isEdged() bool {
	rimmed := !isClear(l.Rim)
	rounded := !isClear(l.Fill) && l.Radius != style.RadiusNone
	switch {
	case l.Size.W < 2 || l.Size.H < 1:
		return false
	case l.Size.H == 1:
		return rounded
	case l.Size.H == 2:
		return rimmed // An edge takes half a row on each side, which would leave only one of two.
	}
	return rimmed || rounded || l.Elevation != 0 || l.casts() || l.ripples()
}

func isClear(c style.Color) bool {
	return c == style.NoColor || pack.Opacity(uint64(c)) == 0
}

// grown returns r with x more cells to the left and right, and y above and below.
func grown(r style.Rect, x, y int) style.Rect {
	return style.Rect{
		Point: style.Point{X: r.X - x, Y: r.Y - y},
		Size:  style.Size{W: max(r.W+2*x, 0), H: max(r.H+2*y, 0)},
	}
}

// parts returns the rectangles between area and fill: above, below, to the left and to the right. Some may be empty.
func (c *cut) parts() [4]style.Rect {
	a, f := c.area, c.fill
	rect := func(x, y, w, h int) style.Rect {
		return style.Rect{Point: style.Point{X: x, Y: y}, Size: style.Size{W: w, H: h}}
	}
	return [4]style.Rect{
		rect(a.X, a.Y, a.W, f.Y-a.Y),
		rect(a.X, f.Bottom(), a.W, a.Bottom()-f.Bottom()),
		rect(a.X, f.Y, f.X-a.X, f.H),
		rect(f.Right(), f.Y, a.Right()-f.Right(), f.H),
	}
}
