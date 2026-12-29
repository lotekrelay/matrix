// Package surface renders Pixel Mode surfaces (rounded corners, rims, relief,
// and shadows) as edge images surrounding an interior cell region, along with
// built-in vector icons.
package surface

import (
	"image"
	"math"

	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/internal/chroma"
	"github.com/lotekrelay/matrix/internal/pack"
	"github.com/lotekrelay/matrix/style"
)

// Look specifies all visual inputs for rendering a surface. Colors must already
// be resolved for the active light or dark scheme.
type Look struct {
	Size style.Size  // Element size in terminal cells.
	Cell image.Point // Cell dimensions in pixels; defaults to 10x20 if non-positive.

	Page style.Color // Dominant background color, used for unset cells.
	Fill style.Color // Surface fill color; translucent fills render as glass; zero or transparent omits fill.
	Rim  style.Color // Hairline border color; zero or transparent omits the rim.
	// Glint restricts the rim to edges facing the light source.
	Glint bool

	Radius style.Radius // Corner rounding; RadiusAuto behaves as RadiusMD.
	Relief style.Relief // Surface contour driven by Elevation; ReliefAuto renders raised surfaces flat.
	// Elevation is a [style.Elevation] value, or a fractional value during animation.
	Elevation float64

	Shadow          bool        // Enables outer drop shadows.
	ShadowColor     style.Color // Custom single-color shadow; zero uses ShadowLight and ShadowDark.
	Light           style.Side  // Corner from which light originates; defaults to top-left.
	ShadowLight     style.Color // Highlight color for lit edges.
	ShadowDark      style.Color // Shadow color for shaded edges.
	ShadowIntensity float64     // Theme shadow intensity; defaults to 0.06 if non-positive.

	Ripple style.Ripple // Direction of animated ripple rings around the surface.
	Phase  float64      // Ripple animation progress; only the fractional part is used.
}

// Picture is the rendered representation of a surface. All rectangles are in
// cell coordinates relative to the element's top-left corner.
type Picture struct {
	Area  style.Rect // Bounding cells occupied by the surface, including any 1-cell shadow halo.
	Fill  style.Rect // Interior cells painted with Look.Fill as their cell background.
	Parts []Part     // Non-overlapping edge images covering Area outside Fill.
}

// Part is one rendered edge image of a [Picture].
type Part struct {
	Rect   style.Rect
	Pixels *graphics.Framebuffer // Shared across cached draws; callers must treat it as read-only.
	Hash   uint64                // Non-zero content hash of Pixels.
	Opaque bool                  // True when every pixel in Pixels has alpha 255.
}

// Draw renders a surface described by look.
//
// By default, the returned edge images preserve alpha transparency where the
// background shows through. For terminals that cannot alpha-blend images over
// cells, pass the underlying screen buffer in behind with the element's position
// at; Draw then pre-composites the edge images against those cell backgrounds
// and produces opaque framebuffers.
//
// Rendered images are cached by appearance. Draw is safe for concurrent use.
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

// Bounds returns the [Picture.Area] and [Picture.Fill] rectangles for l without rendering images.
func (l Look) Bounds() (area, fill style.Rect) {
	l.settle()
	c := l.cut()
	return c.area, c.fill
}

const (
	referenceHeight = 16.0 // Reference cell height in pixels for scaling shadow and radius lengths.
	phaseSteps      = 240  // Quantization steps per ripple cycle for cache reuse.
	levelSteps      = 16   // Quantization steps per elevation unit for cache reuse.
)

var defaultCell = image.Pt(10, 20)

// settle applies defaults and canonicalizes l so visually identical inputs share a cache key.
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
	case !(l.Elevation > float64(style.Flat)): // Covers Flat and NaN.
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

// isUnset reports whether c has no concrete color (zero, default, or transparent).
func isUnset(c style.Color) bool {
	kind := pack.KindOf(uint64(c))
	return c == style.NoColor || kind == pack.ColorDefault || kind == pack.ColorTransparent
}

// shared strips fields from l that do not affect its rendered edge images.
func (l *Look) shared() Look {
	if l.Size.H > 1 {
		return *l
	}
	// Single-row surfaces only render rounded end caps using Fill, so strip other fields.
	return Look{
		Size: style.Size{W: min(l.Size.W, smallWidth+1), H: 1},
		Cell: l.Cell, Page: l.Page, Fill: l.Fill, Radius: l.Radius,
	}
}

func (l *Look) ripples() bool {
	return l.Ripple != style.RippleAuto && l.Size.H > 1
}

// casts reports whether l draws an outer shadow. Recessed surfaces cast one
// only when using ReliefWell.
func (l *Look) casts() bool {
	return l.Shadow && (l.Elevation >= 0 || l.Relief == style.ReliefWell)
}

// cut partitions a surface into its cell fill region and surrounding image
// strips, in element-relative cell coordinates.
type cut struct {
	area, fill style.Rect
	edged      bool // True when edge images are needed around fill.
	halo       int  // Extra cell ring around the element for outer shadows.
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

// isEdged reports whether the surface requires edge images rather than plain cell fills.
func (l *Look) isEdged() bool {
	rimmed := !isClear(l.Rim)
	rounded := !isClear(l.Fill) && l.Radius != style.RadiusNone
	switch {
	case l.Size.W < 2 || l.Size.H < 1:
		return false
	case l.Size.H == 1:
		return rounded
	case l.Size.H == 2:
		return rimmed // Only rimmed 2-row surfaces render edges; rounded fills and shadows need at least 3 rows.
	}
	return rimmed || rounded || l.Elevation != 0 || l.casts() || l.ripples()
}

func isClear(c style.Color) bool {
	return c == style.NoColor || pack.Opacity(uint64(c)) == 0
}

// grown expands r by x cells horizontally and y cells vertically on each side.
func grown(r style.Rect, x, y int) style.Rect {
	return style.Rect{
		Point: style.Point{X: r.X - x, Y: r.Y - y},
		Size:  style.Size{W: max(r.W+2*x, 0), H: max(r.H+2*y, 0)},
	}
}

// parts returns the top, bottom, left, and right strips between area and fill.
// Any strip may be empty.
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
