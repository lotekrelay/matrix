// Package raster draws on images: single pixels, shapes with smooth edges, and other images.
package raster

import (
	"image"
	"image/color"
	"math"

	"github.com/lotekrelay/matrix/style"
)

// Resize makes img w by h pixels and transparent, in the memory it has if that is enough.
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

// Blend lays c over the pixel at (x, y).
func Blend(fb *image.NRGBA, x, y int, c style.Color) {
	if (image.Point{X: x, Y: y}).In(fb.Rect) {
		over(run(fb, x, x+1, y), channels(c))
	}
}

// Copy makes dst a copy of img, with its top left corner at (0, 0). Without an img, dst is empty.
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

// copyPremultiplied fills dst from pixels whose channels are multiplied by their alpha.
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

// setRun sets every pixel of pix to c.
func setRun(pix []uint8, c color.NRGBA) {
	if len(pix) < 4 {
		return
	}
	pix[0], pix[1], pix[2], pix[3] = c.R, c.G, c.B, c.A
	for done := 4; done < len(pix); done *= 2 {
		copy(pix[done:], pix[:done])
	}
}

// overRun lays c over every pixel of pix.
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

// overRow lays the pixels of src over those of dst.
func overRow(dst, src []uint8) {
	for ; len(dst) >= 4 && len(src) >= 4; dst, src = dst[4:], src[4:] {
		over(dst, color.NRGBA{R: src[0], G: src[1], B: src[2], A: src[3]})
	}
}

// over lays c over the first pixel of pix.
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
		// The shares of both colors in the result, in units of 1/255 alpha.
		top, below := uint32(c.A)*255, uint32(px[3])*uint32(255-c.A)
		sum := top + below
		px[0] = uint8((uint32(c.R)*top + uint32(px[0])*below + sum/2) / sum)
		px[1] = uint8((uint32(c.G)*top + uint32(px[1])*below + sum/2) / sum)
		px[2] = uint8((uint32(c.B)*top + uint32(px[2])*below + sum/2) / sum)
		px[3] = uint8((sum + 127) / 255)
	}
}

// run returns the bytes of the pixels from x0 to x1 in row y, all of which have to be inside of fb.
func run(fb *image.NRGBA, x0, x1, y int) []uint8 {
	off := fb.PixOffset(x0, y)
	return fb.Pix[off : off+(x1-x0)*4]
}

// channels returns the channels of c, all zero for a color that is not set.
func channels(c style.Color) color.NRGBA {
	if c == style.NoColor {
		return color.NRGBA{}
	}
	return c.NRGBA()
}
