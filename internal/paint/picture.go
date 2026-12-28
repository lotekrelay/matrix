package paint

import (
	"image"

	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/internal/mosaic"
	"github.com/lotekrelay/matrix/internal/screen"
	"github.com/lotekrelay/matrix/style"
)

// pictureData is what is kept about a node of the kind [dom.Drawing].
type pictureData struct {
	size   style.Size
	cell   image.Point // Size of a cell in pixels that it was fitted to.
	cells  graphics.Buffer
	pixels *graphics.Framebuffer // What cells shows, or nil if it was drawn in cells.
	under  style.Color           // The background that pixels were laid over.
	drawn  bool

	shown   screen.Image // The same as an image, for Pixel Mode.
	painted bool
}

// drawPicture draws what a node of the kind [dom.Drawing] shows.
func (b *brush) drawPicture(n *dom.Node, in around) {
	box, picture := n.Content(), n.Attrs().Drawing
	b.clipTo(n.Clip().Intersect(box))
	if b.clip.Empty() || picture == nil {
		return
	}
	data := dataOf(n)
	kept := data.picture
	if kept == nil {
		kept = new(pictureData)
		data.picture = kept
	}
	if n.Paint.Redraw || kept.size != box.Size || kept.cell != b.cell {
		kept.size, kept.cell = box.Size, b.cell
		kept.drawn, kept.painted, n.Paint.Redraw = false, false, false
	}
	theme := n.Theme()
	if b.showsImages(theme) && b.drawImage(kept, picture, box, n.Clip()) {
		return
	}
	if picture.Cells != nil {
		if !kept.drawn {
			resize(&kept.cells, box.Size)
			clear(kept.cells.Cells)
			picture.Cells(&kept.cells)
			kept.cells.Size, kept.pixels, kept.drawn = box.Size, nil, true
		}
	} else {
		b.drawPixels(kept, picture, box.Size, b.behindOf(in))
	}
	dark := isDark(theme)
	b.stamp(&kept.cells, box.Point, b.ink(textColor(in, theme), dark), dark)
}

// drawImage shows picture as an image at box. It reports false if it has no pixels, or if the terminal does not take
// them, and has drawn nothing then.
//
// Nothing is left in the cells for the image to be seen without. A terminal that turns out not to take it leaves a gap
// for the one frame until [Options.Rejected] knows, which spares any other to be sent the drawing twice.
func (b *brush) drawImage(kept *pictureData, picture *dom.Picture, box, clip style.Rect) bool {
	limit := maxDrawnPixels
	switch {
	case picture.Pixels != nil:
	case picture.Image != nil:
		limit = maxImagePixels
	default:
		return false
	}
	per := pixelsPerCell(box.Size, b.cell, limit)
	size := image.Pt(box.W*per.X, box.H*per.Y)
	if fb := kept.shown.Pixels; !kept.painted || fb.Rect.Size() != size {
		if fb == nil {
			fb = new(graphics.Framebuffer)
		}
		fb.Resize(size.X, size.Y)
		b.drawInto(fb, picture, per)
		kept.shown = screen.Image{Pixels: fb}
		kept.shown.Hash, kept.shown.Opaque = screen.Digest(fb)
		kept.painted = true
	}
	kept.shown.Rect, kept.shown.Under = box, b.kind == ImagesUnder
	if b.rejected != nil && b.rejected(&kept.shown) {
		return false
	}
	b.wipe(box)
	if kept.shown.Opaque {
		b.cutImages(box.Intersect(b.clip))
	}
	b.place(kept.shown, clip)
	return true
}

// drawInto draws picture on fb, which has per pixels for each cell.
func (b *brush) drawInto(fb *graphics.Framebuffer, picture *dom.Picture, per image.Point) {
	switch {
	case picture.Pixels != nil:
		picture.Pixels(fb)
	case picture.Image != nil:
		drawFitted(&fb.NRGBA, picture.Image, picture.Fit, b.cell, per)
	}
}

// drawPixels brings kept up to date with the pixels of picture, shown as characters in size cells over the background
// under.
func (b *brush) drawPixels(kept *pictureData, picture *dom.Picture, size style.Size, under style.Color) {
	if kept.drawn && kept.under == under {
		return
	}
	if !kept.drawn {
		per := mosaic.Subcells(picture.Detail)
		if kept.pixels == nil {
			kept.pixels = new(graphics.Framebuffer)
		}
		kept.pixels.Resize(size.W*per.X, size.H*per.Y)
		b.drawInto(kept.pixels, picture, per)
	}
	kept.under, kept.drawn = under, true
	resize(&kept.cells, size)
	mosaic.Render(&kept.cells, kept.pixels, picture.Detail, under)
	if under == style.NoColor {
		return
	}
	for i := range kept.cells.Cells {
		if cell := &kept.cells.Cells[i]; cell.BG == under {
			cell.BG = style.NoColor // It is there already.
		}
	}
}
