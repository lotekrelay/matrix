package paint

import (
	"image"
	"math"
	"slices"
	"time"

	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/internal/screen"
	pixel "github.com/lotekrelay/matrix/internal/surface"
	"github.com/lotekrelay/matrix/style"
)

// ringed are the states in which the edge of a surface is a ring that shows them.
const ringed = style.FocusVisible | style.Editing | style.DropTarget

// showsImages reports whether what is under theme is drawn as images where it can be.
func (b *brush) showsImages(theme *style.Theme) bool {
	return b.kind != NoImages && theme != nil && theme.Render == style.PixelMode
}

// isPictured reports whether s is drawn as images. It has to have a fill, and a shape that goes with it: a box without
// a material is no more than a background, unless its style gives it one.
//
// A frame of plain lines around all of it is what the rim of the picture shows, so the rim takes its place. With any
// other frame, or if the rim is turned off, the frame is made of characters. These only fit a surface that fills its
// cells, which is then drawn as in Text Mode.
func (b *brush) isPictured(s *surface) bool {
	if !b.showsImages(s.theme) || s.fill == style.NoColor || s.bounds.Empty() {
		return false
	}
	st := s.style
	if s.veils && (!isOpaque(s.fill) || st.Shadow != style.On && st.Pixel.Radius <= style.RadiusNone &&
		!isRippling(st.Pixel.Ripple)) {
		return false
	}
	if s.rim.sides == 0 || st.Border.Frame == style.FrameHidden && s.rim.sides == allSides {
		return true
	}
	switch st.Border.Frame {
	case style.FrameRounded, style.FrameSingle, style.FrameHalfBlock, style.FrameInnerHalfBlock, style.FrameBar,
		style.FrameHairline, style.FramePad:
		return s.rim.sides == allSides && st.Pixel.Rim != style.Off && len(st.Border.Gradient) == 0 &&
			s.lines == [4]style.Color{}
	}
	return false
}

func isRippling(r style.Ripple) bool { return r == style.RippleOut || r == style.RippleIn }

// radiusOf returns the rounding of s. Whatever has a material has round corners, those of a placeholder less so.
func radiusOf(s *surface) style.Radius {
	switch r := s.style.Pixel.Radius; {
	case r != style.RadiusAuto:
		return r
	case s.veils:
		return style.RadiusNone
	case s.style.Material == style.Skeleton:
		return style.RadiusSM
	}
	return style.RadiusMD
}

// lookOf returns what the picture of s depends on.
func (b *brush) lookOf(s *surface) pixel.Look {
	st, theme := s.style, s.theme
	page := s.ground
	if page == style.NoColor || page == style.DefaultColor {
		page = b.bg
	}
	look := pixel.Look{
		Size: s.bounds.Size, Cell: b.cell, Page: page, Fill: s.fill, Radius: radiusOf(s),
	}
	if st.Material == style.Skeleton {
		return look
	}
	look.Relief, look.Elevation = st.Pixel.Relief, s.level
	look.Glint = st.Material == style.Glass && s.level > 0 && s.state&ringed == 0
	if s.hasRim() {
		look.Rim = b.ink(s.line, s.dark)
	}
	look.Shadow, look.ShadowColor = st.Shadow == style.On, b.ground(s.cast, s.dark)
	look.Light, look.ShadowIntensity = theme.Light, theme.ShadowIntensity

	// The theme has its lights and shadows for the page. They are darker on what is darker, or they would glow there.
	dim := 1.0
	if base := b.ground(theme.BG, s.dark); isOpaque(base) && base != style.DefaultColor {
		if lit := brightness(base); lit > 0 {
			dim = min(brightness(page)/lit, 1)
		}
	}
	look.ShadowLight = style.Mix(style.Black, b.ground(theme.ShadowLight, s.dark), dim)
	look.ShadowDark = style.Mix(style.Black, b.ground(theme.ShadowDark, s.dark), dim)
	if isRippling(st.Pixel.Ripple) && !isStill(theme) {
		look.Ripple, look.Phase = st.Pixel.Ripple, b.phase
	}
	return look
}

// hasRim reports whether there is a line around s. Without a border, a surface of two rows has none, since a line
// takes up half of a row on each side.
func (s *surface) hasRim() bool {
	framed := s.rim.sides != 0
	switch {
	case s.veils && !framed, !framed && s.bounds.H == 2:
		return false
	case s.state&ringed != 0:
		return true
	}
	return s.style.Pixel.Rim != style.Off && s.line != s.fill // The edge of a solid surface is a part of its fill.
}

// brightness returns the sum of the channels of c.
func brightness(c style.Color) float64 {
	n := c.NRGBA()
	return float64(n.R) + float64(n.G) + float64(n.B)
}

// reach is how many cells of a surface beyond those that show have a say in how these look.
const reach = 8

// crop returns the part of a surface at bounds to draw a picture of if no more of it than clip shows. Its sides look
// the same all along but near the corners, so a long one that is mostly out of sight can as well be shorter.
func crop(bounds, clip style.Rect) style.Rect {
	along := func(at, size, from, to int) (int, int) {
		before, after := max(from-reach-at, 0), max(at+size-to-reach, 0)
		if before+after == 0 || size-before-after < 2*reach {
			return at, size
		}
		return at + before, size - before - after
	}
	bounds.X, bounds.W = along(bounds.X, bounds.W, clip.X, clip.Right())
	bounds.Y, bounds.H = along(bounds.Y, bounds.H, clip.Y, clip.Bottom())
	return bounds
}

// drawPicturedSurface draws s as images around an inside of cells. It reports false if the terminal does not take
// them, and has drawn nothing then.
func (b *brush) drawPicturedSurface(s *surface) bool {
	shows := s.clip.Intersect(b.whole())
	if shows.Empty() {
		return true
	}
	bounds := crop(s.bounds, shows)
	look := b.lookOf(s)
	look.Size = bounds.Size
	area, fill := look.Bounds()
	area, fill = area.Add(bounds.Point), fill.Add(bounds.Point)

	// Of a surface whose edge shows outside of the region, it is known from before whether the terminal takes its picture.
	was := s.data != nil && s.data.refused
	refused := was && area != fill
	unknown := b.rejected != nil && (s.data == nil || !hasMore(area.Intersect(shows), fill))
	var parts []pixel.Part
	if area != fill && (unknown || hasMore(area.Intersect(b.clip), fill)) {
		var behind *graphics.Buffer
		var at style.Point
		if b.kind == ImagesOver {
			// The images take in what is behind them, all around.
			b.require(area.Intersect(shows))
			behind, at = b.backgrounds(area, fill, shows), style.Point{X: bounds.X - area.X, Y: bounds.Y - area.Y}
		}
		parts = pixel.Draw(look, behind, at).Parts
		refused = slices.ContainsFunc(parts, b.isRejected)
	}
	// Taken or not, it looks different everywhere. Of an overlay, it is not known which it was before.
	if s.data == nil && b.rejected != nil || refused != was {
		all := style.Rect{ // With the shadow that it has in cells.
			Point: style.Point{X: s.bounds.X - 1, Y: s.bounds.Y - 1}, Size: style.Size{W: s.bounds.W + 2, H: s.bounds.H + 2},
		}
		b.require(all.Intersect(shows))
	}
	if s.data != nil {
		s.data.refused = refused
	}
	if refused {
		return false
	}

	b.wipe(s.bounds)
	if b.kind == ImagesOver {
		b.cutImages(area.Intersect(b.clip))
	}
	b.cover(fill, s.fill)
	for i := range parts {
		img := imageOf(&parts[i])
		img.Rect = img.Rect.Add(bounds.Point)
		if b.kind == ImagesOver {
			b.wipe(img.Rect)
		}
		b.place(img, s.clip)
	}
	if s.rim.sides&style.Top != 0 && s.style.Border.Title != "" {
		b.drawBorder(s)
	}
	return true
}

// hasMore reports whether any of r is outside of fill.
func hasMore(r, fill style.Rect) bool { return !r.Empty() && r.Intersect(fill) != r }

// backgrounds returns a buffer in which the cells of area that are not in fill have the background that is there now. It
// is good until the next call. What does not show has none.
func (b *brush) backgrounds(area, fill, shows style.Rect) *graphics.Buffer {
	resize(&b.behind, area.Size)
	for y := range area.H {
		row := b.behind.Cells[y*area.W : (y+1)*area.W]
		for x := 0; x < area.W; x++ {
			at := area.Add(style.Point{X: x, Y: y}).Point
			if fill.Contains(at) {
				x = fill.Right() - area.X - 1
				continue
			}
			row[x] = graphics.Cell{}
			if shows.Contains(at) {
				row[x].BG = b.row(at.Y)[at.X].BG
			}
		}
	}
	return &b.behind
}

func imageOf(part *pixel.Part) screen.Image {
	return screen.Image{Pixels: part.Pixels, Hash: part.Hash, Opaque: part.Opaque, Rect: part.Rect}
}

func (b *brush) isRejected(part pixel.Part) bool {
	if b.rejected == nil {
		return false
	}
	b.probe = imageOf(&part)
	b.probe.Under = b.kind == ImagesUnder
	return b.rejected(&b.probe)
}

// The waves of a ripple: how long one takes, and in how many steps.
const (
	rippleCycle = 6 * time.Second
	rippleSteps = 48
	rippleStep  = rippleCycle / rippleSteps
)

// rippleAt returns how far the waves have got at a time.
func rippleAt(now time.Duration) float64 {
	_, phase := math.Modf(float64(now/rippleStep) / rippleSteps)
	return phase
}

// untilRipple returns how long it takes until a ripple looks different.
func untilRipple(now time.Duration) time.Duration {
	return rippleStep - (now%rippleStep+rippleStep)%rippleStep
}

// Pixels of a drawing at the most. Those of one that is drawn by hand are likely to change with every frame. The
// terminal stretches an image that has fewer than its cells.
const (
	maxDrawnPixels = 640_000
	maxImagePixels = 2_560_000
)

// pixelsPerCell returns how many pixels a cell of a drawing of the given size has, if there may be limit of them.
func pixelsPerCell(size style.Size, cell image.Point, limit int) image.Point {
	total := size.W * cell.X * size.H * cell.Y
	if total <= limit {
		return cell
	}
	share := math.Sqrt(float64(limit) / float64(total))
	return image.Pt(max(int(float64(cell.X)*share), 1), max(int(float64(cell.Y)*share), 1))
}
