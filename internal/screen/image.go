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

// Image is an image over or under the cells of a frame.
type Image struct {
	Pixels *graphics.Framebuffer
	// Hash is that of the pixels, as [Digest] returns it. Pixels with the same hash and size are sent once. If it is 0
	// the writer computes it for every frame.
	Hash   uint64
	Opaque bool            // Whether every pixel is opaque.
	Rect   style.Rect      // The cells that it covers. It is stretched to them.
	Source image.Rectangle // The part of it that shows, in pixels from its top left corner. Empty for all of it.
	// Under puts it under the text, but over the backgrounds. Only GraphicsKitty can; elsewhere it does not show.
	Under bool
	// Cells says that the cells under it show the same in their way, and are to be seen where the image cannot be.
	// Otherwise it is drawn there with half blocks.
	Cells bool
}

var hashSeed = maphash.MakeSeed()

// Digest returns a hash of the pixels of fb and whether all of them are opaque. The hash is not the same in another
// process.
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

// source returns the part of img that shows, also where that is all of it.
func (img *Image) source() image.Rectangle {
	whole := image.Rectangle{Max: img.Pixels.Rect.Size()}
	if part := img.Source.Intersect(whole); !part.Empty() {
		return part
	}
	return whole
}

// Clip returns the part of img inside of r, or false if there is none.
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

// cutAxis returns which of the size pixels from start on belong to the n cells after the first skip of all. It is
// always at least one.
func cutAxis(start, size, skip, n, all int) (from, to int) {
	from = min(skip*size/all, size-1)
	to = max((skip+n)*size/all, from+1)
	return start + from, start + to
}

// Without appends the parts of img that hole leaves to dst, which are up to four.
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

// crop returns the pixels of img that show.
func (img *Image) crop() *graphics.Framebuffer {
	from := img.source()
	if from.Size() == img.Pixels.Rect.Size() {
		return img.Pixels
	}
	part := img.Pixels.SubImage(from.Add(img.Pixels.Rect.Min)).(*image.NRGBA)
	return &graphics.Framebuffer{NRGBA: *part}
}

// place is an image that the terminal is to show.
type place struct {
	Image
	z int32 // Order among images. Below 0 it is under the text.
}

// underZ is the lowest order of an image that is under text. The Kitty graphics protocol has those from -1<<30 on over
// backgrounds.
const underZ int32 = -1 << 20

// arrange sets back to the cells of f, and places to its images that the terminal can show. The others are drawn with
// cells.
func (w *Writer) arrange(f *Frame, now time.Time) {
	w.back = *f.Cells
	mine := false // Whether back is a copy.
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
		w.composed = w.back // It may have grown.
	}
}

// stack gives each place the lowest order that is over those before it that it overlaps. It does not depend on images
// elsewhere, so that these can come and go without anything to be sent for the others.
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

// drawHalves draws img into back with half blocks. What is transparent leaves the cell as it is.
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
