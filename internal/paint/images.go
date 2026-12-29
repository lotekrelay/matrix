package paint

import (
	"image/color"

	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/internal/screen"
	"github.com/lotekrelay/matrix/style"
)

// ImageKind describes how a terminal layers pixel images relative to text cells.
type ImageKind uint8

// ImageKind values describing terminal image placement capabilities.
const (
	NoImages    ImageKind = iota // Images unsupported; renders everything in Text Mode.
	ImagesUnder                  // Images render between cell backgrounds and text glyphs.
	ImagesOver                   // Images render above cells, obscuring underlying text.
)

// sheet holds the ordered list of terminal images (back to front) on a canvas.
// Later cell fills cut or tint underlying images; later text cuts images only
// when kind is [ImagesOver].
type sheet struct {
	kind   ImageKind
	images []screen.Image
	short  style.Rect // Union of placed images that extended beyond the active region.

	changes int            // Monotonic counter incremented on any image mutation.
	spare   []screen.Image // Reusable scratch buffer for image list updates.
	tinted  map[tintKey]tintedPixels
	bytes   int // Total pixel bytes cached in tinted.
}

// place clips img to clip and appends it if it intersects the active region.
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

// require records r for region expansion if r is not fully contained in c.region.
func (c *canvas) require(r style.Rect) {
	if r.Intersect(c.region) != r {
		c.short = c.short.Union(r)
	}
}

// touchesImage reports whether any active image intersects r.
func (c *canvas) touchesImage(r style.Rect) bool {
	for i := range c.images {
		if !c.images[i].Rect.Intersect(r).Empty() {
			return true
		}
	}
	return false
}

// around returns the union of r with every image that intersects r.
func (c *canvas) around(r style.Rect) style.Rect {
	for i := range c.images {
		if at := c.images[i].Rect; !at.Intersect(r).Empty() {
			r = r.Union(at)
		}
	}
	return r
}

// cutImages subtracts r from all intersecting images.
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

// tintImages composites translucent tint over the portions of images inside r.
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

// tintKey caches a tinted framebuffer by source image hash and tint color.
type tintKey struct {
	hash uint64
	tint style.Color
}

type tintedPixels struct {
	pixels *graphics.Framebuffer
	hash   uint64
}

// maxTinted caps the pixel byte size of the tinted image cache.
const maxTinted = 32 << 20

// tint blends tint over opaque pixels in img, leaving transparent pixels untouched
// because the underlying cells receive the tint separately.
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
