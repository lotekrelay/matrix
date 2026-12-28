package paint

import (
	"image"
	"math"

	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/internal/raster"
)

// drawFitted lays img over fb as fit says. The cells that fb is shown in are cell pixels large, and it has per pixels
// for each of them. So its own pixels need not be as wide as they are high, which the image makes up for.
func drawFitted(fb *image.NRGBA, img image.Image, fit graphics.Fit, cell, per image.Point) {
	if own, ok := img.(*graphics.Framebuffer); ok {
		if own == nil {
			return
		}
		img = &own.NRGBA // It is read faster as what it is made of.
	}
	room, size := fb.Rect.Size(), img.Bounds().Size()
	if room.X <= 0 || room.Y <= 0 || size.X <= 0 || size.Y <= 0 {
		return
	}
	if fit == graphics.FitFill || cell.X*per.Y == cell.Y*per.X {
		raster.DrawImage(fb, img, raster.Fit(fit))
		return
	}
	wide, high := float64(cell.X)/float64(per.X), float64(cell.Y)/float64(per.Y)
	w, h := float64(room.X)*wide, float64(room.Y)*high
	across, down := w/float64(size.X), h/float64(size.Y)
	if fit == graphics.FitCover {
		scale := max(across, down)
		img = cropped(img, middleOf(img.Bounds(), w/scale, h/scale))
	} else {
		scale := min(across, down)
		part := middleOf(fb.Rect, float64(size.X)*scale/wide, float64(size.Y)*scale/high)
		fb = fb.SubImage(part).(*image.NRGBA)
	}
	raster.DrawImage(fb, img, raster.FitFill)
}

// middleOf returns the middle of r that is w by h large, in whole pixels and at least one.
func middleOf(r image.Rectangle, w, h float64) image.Rectangle {
	within := func(v float64, limit int) int { return min(max(int(math.Round(v)), 1), limit) }
	size := image.Pt(within(w, r.Dx()), within(h, r.Dy()))
	at := r.Min.Add(r.Size().Sub(size).Div(2))
	return image.Rectangle{Min: at, Max: at.Add(size)}
}

// cropped returns the part r of img.
func cropped(img image.Image, r image.Rectangle) image.Image {
	if r == img.Bounds() {
		return img
	}
	if whole, ok := img.(interface {
		SubImage(r image.Rectangle) image.Image
	}); ok {
		return whole.SubImage(r)
	}
	all := new(image.NRGBA)
	raster.Copy(all, img)
	return all.SubImage(r.Sub(img.Bounds().Min))
}
