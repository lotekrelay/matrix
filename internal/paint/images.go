package paint

import (
	"image/color"

	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/internal/screen"
	"github.com/lotekrelay/matrix/style"
)

// ImageKind is where a terminal can show images.
type ImageKind uint8

// Kinds of images.
const (
	NoImages    ImageKind = iota // Nowhere. Everything is drawn as in Text Mode.
	ImagesUnder                  // Under the text and over the backgrounds of its cells.
	ImagesOver                   // Only over the cells, so that they hide text.
)

// sheet is the images over or under the cells of a canvas, from the back to the front. All of them are of one kind.
//
// Whatever is painted on the cells later goes in front of them. A background hides the images behind it, so they are
// cut around it. Text does that only with images over the cells.
type sheet struct {
	kind   ImageKind
	images []screen.Image
	short  style.Rect // What of the images to place is outside of the region.

	changes int            // Counts up whenever an image comes, goes or changes.
	spare   []screen.Image // Memory for the next images.
	tinted  map[tintKey]tintedPixels
	bytes   int // Of the pixels in tinted.
}

// place adds an image, as far as it is in clip.
func (c *canvas) place(img screen.Image, clip style.Rect) {
	img, ok := img.Clip(clip.Intersect(c.whole()))
	if !ok || img.Rect.Intersect(c.region).Empty() {
		return
	}
	c.require(img.Rect)
	img.Under = c.kind == ImagesUnder
	c.images = append(c.images, img)
	c.changes++
}

// require has the region painted once more if r is not in it as a whole.
func (c *canvas) require(r style.Rect) {
	if r.Intersect(c.region) != r {
		c.short = c.short.Union(r)
	}
}

// touchesImage reports whether any image is in r.
func (c *canvas) touchesImage(r style.Rect) bool {
	for i := range c.images {
		if !c.images[i].Rect.Intersect(r).Empty() {
			return true
		}
	}
	return false
}

// around returns r together with all images that it touches.
func (c *canvas) around(r style.Rect) style.Rect {
	for i := range c.images {
		if at := c.images[i].Rect; !at.Intersect(r).Empty() {
			r = r.Union(at)
		}
	}
	return r
}

// cutImages takes the images out of r.
func (c *canvas) cutImages(r style.Rect) {
	if len(c.images) == 0 || !c.touchesImage(r) {
		return
	}
	next := c.spare[:0]
	for i := range c.images {
		next = c.images[i].Without(next, r)
	}
	c.swapImages(next)
}

func (c *canvas) swapImages(next []screen.Image) {
	clear(c.images)
	c.images, c.spare = next, c.images[:0]
	c.changes++
}

// tintImages lays tint, which lets something through, over the images in r.
func (c *canvas) tintImages(r style.Rect, tint style.Color) {
	if len(c.images) == 0 || !c.touchesImage(r) {
		return
	}
	next := c.spare[:0]
	for i := range c.images {
		inside, ok := c.images[i].Clip(r)
		if !ok {
			next = append(next, c.images[i])
			continue
		}
		next = c.images[i].Without(next, r)
		next = append(next, c.tint(inside, tint))
	}
	c.swapImages(next)
}

// tintKey is the hash of an image, and the color over it.
type tintKey struct {
	hash uint64
	tint style.Color
}

type tintedPixels struct {
	pixels *graphics.Framebuffer
	hash   uint64
}

// maxTinted is how many bytes of tinted pixels are kept.
const maxTinted = 32 << 20

// tint returns img with tint over it. What was transparent stays that way, since the cells there have the tint as well.
func (c *canvas) tint(img screen.Image, tint style.Color) screen.Image {
	key := tintKey{img.Hash, tint}
	made, ok := c.tinted[key]
	if !ok {
		made.pixels = tintPixels(img.Pixels, tint.NRGBA())
		made.hash, _ = screen.Digest(made.pixels)
		if c.bytes += len(made.pixels.Pix); c.tinted == nil || c.bytes > maxTinted {
			c.tinted, c.bytes = make(map[tintKey]tintedPixels), len(made.pixels.Pix)
		}
		c.tinted[key] = made
	}
	img.Pixels, img.Hash = made.pixels, made.hash
	return img
}

func tintPixels(from *graphics.Framebuffer, tint color.NRGBA) *graphics.Framebuffer {
	size := from.Rect.Size()
	to := graphics.NewFramebuffer(size.X, size.Y)
	var tables [3][256]uint8
	for i, channel := range [...]uint8{tint.R, tint.G, tint.B} {
		over := uint32(channel) * uint32(tint.A)
		for v := range tables[i] {
			tables[i][v] = uint8((over + uint32(v)*uint32(255-tint.A) + 127) / 255)
		}
	}
	for y := range size.Y {
		src, dst := from.Pix[y*from.Stride:][:size.X*4], to.Pix[y*to.Stride:][:size.X*4]
		for i := 0; i+3 < len(src); i += 4 {
			if src[i+3] == 0 {
				continue
			}
			dst[i], dst[i+1], dst[i+2] = tables[0][src[i]], tables[1][src[i+1]], tables[2][src[i+2]]
			dst[i+3] = src[i+3]
		}
	}
	return to
}
