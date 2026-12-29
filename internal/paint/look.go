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

// ringed lists interaction states that draw a focus or highlight ring around a surface.
const ringed = style.FocusVisible | style.Editing | style.DropTarget

// showsImages reports whether theme and terminal capabilities allow Pixel Mode images.
func (b *brush) showsImages(theme *style.Theme) bool {
	return b.kind != NoImages && theme != nil && theme.Render == style.PixelMode
}

// isPictured reports whether s renders as Pixel Mode surface images.
// A pictured surface requires a fill and either a material or an explicit shape
// (shadow, corner radius, or ripple).
//
// Standard full-perimeter border frames are replaced by the image's pixel rim.
// Non-standard frames, partial borders, border gradients, per-side border colors,
// or a disabled rim render in Text Mode so character borders align with the fill.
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

// radiusOf resolves s's corner radius. Material surfaces default to rounded corners
// (smaller for skeleton placeholders), while plain surfaces default to square.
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

// lookOf builds the Pixel Mode surface specification for s.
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

	// Scale theme highlight and shadow tints down on darker backgrounds so they do not glow.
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

// hasRim reports whether the pictured surface draws a pixel rim. Borderless
// 2-row surfaces omit the rim because it consumes half a row on each edge.
func (s *surface) hasRim() bool {
	framed := s.rim.sides != 0
	switch {
	case s.veils && !framed, !framed && s.bounds.H == 2:
		return false
	case s.state&ringed != 0:
		return true
	}
	return s.style.Pixel.Rim != style.Off && s.line != s.fill // Skip rim when its color matches the fill.
}

// brightness returns the sum of c's RGB channels.
func brightness(c style.Color) float64 {
	n := c.NRGBA()
	return float64(n.R) + float64(n.G) + float64(n.B)
}

// reach is the cell margin around the clip rect that can affect corner rounding and shadows.
const reach = 8

// crop shrinks bounds along axes that extend far past clip, keeping a [reach]
// margin around the visible portion so corners and shadows render identically.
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

// drawPicturedSurface renders s using Pixel Mode edge images around a cell-filled
// interior. It returns false without drawing if the terminal rejects any part.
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

	// Reuse the previous rejection status when only the interior is being repainted.
	was := s.data != nil && s.data.refused
	refused := was && area != fill
	unknown := b.rejected != nil && (s.data == nil || !hasMore(area.Intersect(shows), fill))
	var parts []pixel.Part
	if area != fill && (unknown || hasMore(area.Intersect(b.clip), fill)) {
		var behind *graphics.Buffer
		var at style.Point
		if b.kind == ImagesOver {
			// ImagesOver composites the backdrop into the image, so expand the region to cover it.
			b.require(area.Intersect(shows))
			behind, at = b.backgrounds(area, fill, shows), style.Point{X: bounds.X - area.X, Y: bounds.Y - area.Y}
		}
		parts = pixel.Draw(look, behind, at).Parts
		refused = slices.ContainsFunc(parts, b.isRejected)
	}
	// Switching between Pixel Mode and Text Mode changes the full footprint, including cell shadows.
	if s.data == nil && b.rejected != nil || refused != was {
		all := style.Rect{ // Include the 1-cell shadow perimeter.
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

// hasMore reports whether r extends outside fill.
func hasMore(r, fill style.Rect) bool { return !r.Empty() && r.Intersect(fill) != r }

// backgrounds snapshots current canvas backgrounds for cells in area outside fill.
// Off-screen cells remain empty. The returned buffer is reused on the next call.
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

// Ripple animation cycle parameters.
const (
	rippleCycle = 6 * time.Second
	rippleSteps = 48
	rippleStep  = rippleCycle / rippleSteps
)

// rippleAt returns the normalized ripple animation phase in [0, 1) at now.
func rippleAt(now time.Duration) float64 {
	_, phase := math.Modf(float64(now/rippleStep) / rippleSteps)
	return phase
}

// untilRipple returns the duration until the next ripple animation step.
func untilRipple(now time.Duration) time.Duration {
	return rippleStep - (now%rippleStep+rippleStep)%rippleStep
}

// Pixel budgets for terminal images. Custom pixel drawings use a lower cap
// because they may redraw every frame; terminals scale smaller images to fit.
const (
	maxDrawnPixels = 640_000
	maxImagePixels = 2_560_000
)

// pixelsPerCell scales cell pixel dimensions down uniformly so a drawing of size
// stays within limit total pixels.
func pixelsPerCell(size style.Size, cell image.Point, limit int) image.Point {
	total := size.W * cell.X * size.H * cell.Y
	if total <= limit {
		return cell
	}
	share := math.Sqrt(float64(limit) / float64(total))
	return image.Pt(max(int(float64(cell.X)*share), 1), max(int(float64(cell.Y)*share), 1))
}
