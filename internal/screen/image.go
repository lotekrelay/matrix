package screen

import (
	"hash/maphash"
	"image"
	"slices"
	"time"

	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/internal/chroma"
	"github.com/lotekrelay/matrix/internal/pack"
	"github.com/lotekrelay/matrix/style"
)

// Image describes a pixel image placed over or under a frame's cell grid.
type Image struct {
	Pixels *graphics.Framebuffer
	// Hash identifies Pixels as returned by [Digest]. Images with the same Hash and
	// pixel dimensions are uploaded once. If zero, [Writer.Encode] hashes Pixels on each frame.
	Hash   uint64
	Opaque bool            // True if every pixel is fully opaque.
	Rect   style.Rect      // Destination cell rectangle; Pixels is stretched to fit.
	Source image.Rectangle // Source crop in pixels from top-left; empty uses the full image.
	// Under places the image below cell text and above cell backgrounds.
	// Supported only with [GraphicsKitty]; ignored on other protocols.
	Under bool
	// Cells indicates that the underlying cells already render equivalent content
	// when the image cannot be displayed natively. When false, the writer renders
	// the image into cells using half-block characters.
	Cells bool
}

var hashSeed = maphash.MakeSeed()

// Digest computes a process-local hash of fb's pixels and reports whether every
// pixel is fully opaque. It returns 0, false if fb is nil or empty.
func Digest(fb *graphics.Framebuffer) (hash uint64, opaque bool) {
	if !hasPixels(fb) {
		return 0, false
	}
	var h maphash.Hash
	h.SetSeed(hashSeed)
	width := fb.Rect.Dx() * 4
	opaque = true
	for y := range fb.Rect.Dy() {
		line := fb.Pix[y*fb.Stride:][:width]
		_, _ = h.Write(line)
		for i := 3; opaque && i < len(line); i += 4 {
			opaque = line[i] == 0xff
		}
	}
	return max(h.Sum64(), 1), opaque
}

func hasPixels(fb *graphics.Framebuffer) bool {
	return fb != nil && !fb.Rect.Empty() && fb.Stride >= fb.Rect.Dx()*4 &&
		len(fb.Pix) >= (fb.Rect.Dy()-1)*fb.Stride+fb.Rect.Dx()*4
}

// source returns the effective source pixel rectangle within img.Pixels.
func (img *Image) source() image.Rectangle {
	whole := image.Rectangle{Max: img.Pixels.Rect.Size()}
	if part := img.Source.Intersect(whole); !part.Empty() {
		return part
	}
	return whole
}

// Clip returns the portion of img intersecting r, adjusting Source to match,
// or false if the intersection is empty or img has no pixels.
func (img Image) Clip(r style.Rect) (Image, bool) {
	inside := img.Rect.Intersect(r)
	if inside.Empty() || !hasPixels(img.Pixels) {
		return Image{}, false
	}
	if inside != img.Rect {
		from := img.source()
		img.Source.Min.X, img.Source.Max.X = cutAxis(from.Min.X, from.Dx(), inside.X-img.Rect.X, inside.W, img.Rect.W)
		img.Source.Min.Y, img.Source.Max.Y = cutAxis(from.Min.Y, from.Dy(), inside.Y-img.Rect.Y, inside.H, img.Rect.H)
		img.Rect = inside
	}
	return img, true
}

// cutAxis maps cell range [skip, skip+n) out of all cells onto a non-empty pixel
// subrange within [start, start+size).
func cutAxis(start, size, skip, n, all int) (from, to int) {
	from = min(skip*size/all, size-1)
	to = max((skip+n)*size/all, from+1)
	return start + from, start + to
}

// Without subtracts hole from img and appends the remaining rectangular pieces
// (at most four) to dst.
func (img Image) Without(dst []Image, hole style.Rect) []Image {
	hole = hole.Intersect(img.Rect)
	if hole.Empty() {
		return append(dst, img)
	}
	r := img.Rect
	at := func(x, y, w, h int) style.Rect {
		return style.Rect{Point: style.Point{X: x, Y: y}, Size: style.Size{W: w, H: h}}
	}
	for _, part := range [...]style.Rect{
		at(r.X, r.Y, r.W, hole.Y-r.Y),
		at(r.X, hole.Y, hole.X-r.X, hole.H),
		at(hole.Right(), hole.Y, r.Right()-hole.Right(), hole.H),
		at(r.X, hole.Bottom(), r.W, r.Bottom()-hole.Bottom()),
	} {
		if piece, ok := img.Clip(part); ok {
			dst = append(dst, piece)
		}
	}
	return dst
}

// crop returns a framebuffer view of img's active source rectangle.
func (img *Image) crop() *graphics.Framebuffer {
	from := img.source()
	if from.Size() == img.Pixels.Rect.Size() {
		return img.Pixels
	}
	part := img.Pixels.SubImage(from.Add(img.Pixels.Rect.Min)).(*image.NRGBA)
	return &graphics.Framebuffer{NRGBA: *part}
}

// place is a clipped, z-ordered image scheduled for native terminal display.
type place struct {
	Image
	z int32 // Stacking order; negative values render below text.
}

// underZ is the base z-index for images rendered under text. In the Kitty graphics
// protocol, z-indices in [-1<<30, 0) draw above cell backgrounds and below text.
const underZ int32 = -1 << 20

// arrange populates w.back from f.Cells and w.places from images the terminal can
// display natively. Images that cannot be displayed natively are composited into
// w.back using half-block cells.
func (w *Writer) arrange(f *Frame, now time.Time) {
	w.back = *f.Cells
	mine := false // True once w.back points to w.composed rather than f.Cells.
	compose := func() {
		if !mine {
			mine = true
			w.composed.Size = w.back.Size
			w.composed.Cells = append(w.composed.Cells[:0], w.back.Cells...)
			w.back = w.composed
		}
	}
	if all := w.back.W * w.back.H; len(w.back.Cells) < all {
		compose()
		w.back.Cells = append(w.back.Cells, make([]graphics.Cell, all-len(w.back.Cells))...)
	}

	clear(w.places)
	w.places = w.places[:0]
	protocol := w.Graphics()
	screen := style.Rect{Size: w.back.Size}
	reach := style.Rect{Size: style.Size{W: screen.W, H: w.ImageRows(screen.H)}}
	draw := func(img *Image) {
		if !img.Under && !img.Cells && w.term.Profile < ProfileNone {
			compose()
			w.drawHalves(img)
		}
	}
	for i := range f.Images {
		img, ok := f.Images[i].Clip(screen)
		if !ok || img.Under && protocol != GraphicsKitty {
			continue
		}
		if img.Hash == 0 {
			img.Hash, img.Opaque = Digest(img.Pixels)
		}
		if protocol == GraphicsNone || protocol == GraphicsKitty && w.kitty.rejected(planUpload(&img).key, now) {
			draw(&img)
			continue
		}
		if img.Rect.Bottom() > reach.H {
			below := style.Rect{Point: style.Point{Y: reach.H}, Size: screen.Size}
			if part, ok := img.Clip(below); ok {
				draw(&part)
			}
			if img, ok = img.Clip(reach); !ok {
				continue
			}
		}
		w.places = append(w.places, place{Image: img})
	}
	w.stack()
	if mine {
		w.composed = w.back // Save slice header in case Cells grew.
	}
}

// stack assigns each place the lowest z-index above all earlier overlapping places
// in the same layer. Non-overlapping images do not affect each other's z-index, so
// adding or removing unrelated images does not trigger re-placement.
func (w *Writer) stack() {
	if len(w.places) == 0 {
		return
	}
	w.layers = slices.Grow(w.layers[:0], w.back.H)[:w.back.H]
	for y := range w.layers {
		w.layers[y] = w.layers[y][:0]
	}
	for i := range w.places {
		p := &w.places[i]
		if p.Under {
			p.z = underZ
		}
		for y := p.Rect.Y; y < p.Rect.Bottom(); y++ {
			for _, j := range w.layers[y] {
				q := &w.places[j]
				if q.Under == p.Under && q.z >= p.z && q.Rect.X < p.Rect.Right() && q.Rect.Right() > p.Rect.X {
					p.z = q.z + 1
				}
			}
			w.layers[y] = append(w.layers[y], int32(i))
		}
	}
}

// drawHalves renders img into w.back using half-block characters, leaving
// fully transparent pixels untouched.
func (w *Writer) drawHalves(img *Image) {
	r := img.Rect
	w.pixels.Resize(r.W, 2*r.H)
	w.pixels.DrawImage(&img.crop().NRGBA, graphics.FitFill)
	for y := range r.H {
		for x := range r.W {
			top, bottom := w.pixels.NRGBAAt(x, 2*y), w.pixels.NRGBAAt(x, 2*y+1)
			if top.A == 0 && bottom.A == 0 {
				continue
			}
			at := r.Add(style.Point{X: x, Y: y}).Point
			bg := w.back.At(at).BG
			ground := bg
			if kind := pack.KindOf(uint64(bg)); bg == style.NoColor || kind == pack.ColorDefault {
				if ground = w.term.BG; ground == style.NoColor {
					ground = style.Color(chroma.DarkPage)
				}
			}
			over := func(r, g, b, a uint8) style.Color {
				return style.Color(pack.WithOpacity(pack.RGB(r, g, b), a)).BlendOver(ground)
			}
			cell := graphics.Cell{Text: "▀", Width: 1}
			switch upper, lower := over(top.R, top.G, top.B, top.A), over(bottom.R, bottom.G, bottom.B, bottom.A); {
			case top.A == 0:
				cell.Text, cell.FG, cell.BG = "▄", lower, bg
			case bottom.A == 0:
				cell.FG, cell.BG = upper, bg
			case upper == lower:
				cell = graphics.Cell{Ink: style.Ink{BG: upper}}
			default:
				cell.FG, cell.BG = upper, lower
			}
			w.back.Set(at, cell)
		}
	}
}
