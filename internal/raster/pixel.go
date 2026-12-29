// Package raster provides software rasterization for pixels, anti-aliased shapes, and scaled images.
package raster

import (
	"image"
	"image/color"
	"math"

	"github.com/lotekrelay/matrix/style"
)

// Resize resets img to a transparent w-by-h image, reusing its backing slice when capacity permits.
func Resize(img *image.NRGBA, w, h int) {
	if w <= 0 || h <= 0 || w > math.MaxInt/4/h {
		w, h = 0, 0
	}
	n := w * h * 4
	if cap(img.Pix) >= n {
		img.Pix = img.Pix[:n]
		clear(img.Pix)
	} else {
		img.Pix = make([]uint8, n)
	}
	img.Stride, img.Rect = w*4, image.Rect(0, 0, w, h)
}

// Clear sets every pixel of fb to c.
func Clear(fb *image.NRGBA, c style.Color) {
	px := channels(c)
	for y := fb.Rect.Min.Y; y < fb.Rect.Max.Y; y++ {
		setRun(run(fb, fb.Rect.Min.X, fb.Rect.Max.X, y), px)
	}
}

// Blend alpha-composites c over the pixel at (x, y) if it lies within fb.Rect.
func Blend(fb *image.NRGBA, x, y int, c style.Color) {
	if (image.Point{X: x, Y: y}).In(fb.Rect) {
		over(run(fb, x, x+1, y), channels(c))
	}
}

// Copy copies img into dst with origin (0, 0), or empties dst if img is nil.
func Copy(dst *image.NRGBA, img image.Image) {
	if img == nil {
		Resize(dst, 0, 0)
		return
	}
	from := img.Bounds()
	Resize(dst, from.Dx(), from.Dy())
	w := dst.Rect.Dx()
	for y := range dst.Rect.Dy() {
		row, sy := dst.Pix[y*dst.Stride:][:w*4], from.Min.Y+y
		switch src := img.(type) {
		case *image.NRGBA:
			copy(row, src.Pix[src.PixOffset(from.Min.X, sy):])
		case *image.RGBA:
			copyPremultiplied(row, src.Pix[src.PixOffset(from.Min.X, sy):])
		case *image.YCbCr:
			for x := range w {
				yi, ci := src.YOffset(from.Min.X+x, sy), src.COffset(from.Min.X+x, sy)
				px := row[x*4:][:4:4]
				px[0], px[1], px[2] = color.YCbCrToRGB(src.Y[yi], src.Cb[ci], src.Cr[ci])
				px[3] = 255
			}
		default:
			for x := range w {
				c := color.NRGBAModel.Convert(img.At(from.Min.X+x, sy)).(color.NRGBA)
				px := row[x*4:][:4:4]
				px[0], px[1], px[2], px[3] = c.R, c.G, c.B, c.A
			}
		}
	}
}

// copyPremultiplied un-premultiplies RGBA bytes from src into dst.
func copyPremultiplied(dst, src []uint8) {
	copy(dst, src)
	for ; len(dst) >= 4; dst = dst[4:] {
		a := uint32(dst[3])
		if a == 0 || a == 255 {
			continue
		}
		for i, v := range dst[:3] {
			dst[i] = uint8(min(255, (uint32(v)*255+a/2)/a))
		}
	}
}

// setRun fills pix with repeated copies of c.
func setRun(pix []uint8, c color.NRGBA) {
	if len(pix) < 4 {
		return
	}
	pix[0], pix[1], pix[2], pix[3] = c.R, c.G, c.B, c.A
	for done := 4; done < len(pix); done *= 2 {
		copy(pix[done:], pix[:done])
	}
}

// overRun composites c over every pixel in pix.
func overRun(pix []uint8, c color.NRGBA) {
	switch c.A {
	case 0:
	case 255:
		setRun(pix, c)
	default:
		for ; len(pix) >= 4; pix = pix[4:] {
			over(pix, c)
		}
	}
}

// overRow composites each pixel of src over the corresponding pixel of dst.
func overRow(dst, src []uint8) {
	for ; len(dst) >= 4 && len(src) >= 4; dst, src = dst[4:], src[4:] {
		over(dst, color.NRGBA{R: src[0], G: src[1], B: src[2], A: src[3]})
	}
}

// over composites c over the first pixel of pix using Porter-Duff source-over.
func over(pix []uint8, c color.NRGBA) {
	px := pix[:4:4]
	switch {
	case c.A == 0:
	case c.A == 255 || px[3] == 0:
		px[0], px[1], px[2], px[3] = c.R, c.G, c.B, c.A
	case px[3] == 255:
		a := uint32(c.A)
		px[0] = uint8((uint32(c.R)*a + uint32(px[0])*(255-a) + 127) / 255)
		px[1] = uint8((uint32(c.G)*a + uint32(px[1])*(255-a) + 127) / 255)
		px[2] = uint8((uint32(c.B)*a + uint32(px[2])*(255-a) + 127) / 255)
	default:
		// Source-over weights scaled by 255.
		top, below := uint32(c.A)*255, uint32(px[3])*uint32(255-c.A)
		sum := top + below
		px[0] = uint8((uint32(c.R)*top + uint32(px[0])*below + sum/2) / sum)
		px[1] = uint8((uint32(c.G)*top + uint32(px[1])*below + sum/2) / sum)
		px[2] = uint8((uint32(c.B)*top + uint32(px[2])*below + sum/2) / sum)
		px[3] = uint8((sum + 127) / 255)
	}
}

// run returns the pixel byte slice for columns [x0, x1) on row y within fb.
func run(fb *image.NRGBA, x0, x1, y int) []uint8 {
	off := fb.PixOffset(x0, y)
	return fb.Pix[off : off+(x1-x0)*4]
}

// channels converts c to color.NRGBA, returning zero for [style.NoColor].
func channels(c style.Color) color.NRGBA {
	if c == style.NoColor {
		return color.NRGBA{}
	}
	return c.NRGBA()
}
