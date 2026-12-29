// Package gfx encodes framebuffers for terminal graphics protocols: the Kitty
// graphics protocol, Sixel, and iTerm2 inline images. Functions append encoded
// escape sequences to a byte slice and draw at the current cursor position.
package gfx

import (
	"sync"

	"github.com/lotekrelay/matrix/graphics"
)

// keepPixels is the maximum pixel buffer capacity retained in pixelPool.
const keepPixels = 4 << 20

var pixelPool = sync.Pool{New: func() any { return new([]byte) }}

// pixels holds tightly packed image rows with no stride padding.
type pixels struct {
	w, h   int
	pix    []byte
	pooled *[]byte // Backing buffer from pixelPool, or nil when pix aliases the source framebuffer.
}

// valid reports whether fb is non-empty and its pixel slice covers its bounds and stride.
func valid(fb *graphics.Framebuffer) bool {
	if fb == nil || fb.Rect.Empty() || fb.Stride < fb.Rect.Dx()*4 {
		return false
	}
	return len(fb.Pix) >= (fb.Rect.Dy()-1)*fb.Stride+fb.Rect.Dx()*4
}

// rgba returns tightly packed RGBA bytes for a valid framebuffer.
func rgba(fb *graphics.Framebuffer) pixels {
	p := pixels{w: fb.Rect.Dx(), h: fb.Rect.Dy()}
	if fb.Stride == p.w*4 {
		p.pix = fb.Pix[:p.w*p.h*4]
		return p
	}
	p.grab(p.w * p.h * 4)
	for y := range p.h {
		copy(p.pix[y*p.w*4:], fb.Pix[y*fb.Stride:][:p.w*4])
	}
	return p
}

// rgb strips the alpha channel from 4-channel RGBA pixels p.
func (p pixels) rgb() pixels {
	out := pixels{w: p.w, h: p.h}
	out.grab(p.w * p.h * 3)
	src, dst := p.pix, out.pix
	for len(src) >= 16 {
		s, d := src[:16:16], dst[:12:12]
		d[0], d[1], d[2] = s[0], s[1], s[2]
		d[3], d[4], d[5] = s[4], s[5], s[6]
		d[6], d[7], d[8] = s[8], s[9], s[10]
		d[9], d[10], d[11] = s[12], s[13], s[14]
		src, dst = src[16:], dst[12:]
	}
	for ; len(src) >= 4; src, dst = src[4:], dst[3:] {
		dst[0], dst[1], dst[2] = src[0], src[1], src[2]
	}
	return out
}

// opaque reports whether every pixel in 4-channel RGBA pixels p has alpha 255.
func (p pixels) opaque() bool {
	for i := 3; i < len(p.pix); i += 4 {
		if p.pix[i] != 0xff {
			return false
		}
	}
	return true
}

// grab borrows an n-byte buffer from pixelPool.
func (p *pixels) grab(n int) {
	p.pooled = pixelPool.Get().(*[]byte)
	if cap(*p.pooled) < n {
		*p.pooled = make([]byte, n)
	}
	p.pix = (*p.pooled)[:n]
}

// release returns any pooled buffer to pixelPool; p must not be used afterward.
func (p pixels) release() {
	if p.pooled != nil && cap(*p.pooled) <= keepPixels {
		pixelPool.Put(p.pooled)
	}
}
