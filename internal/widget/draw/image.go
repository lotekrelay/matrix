package draw

import (
	"cmp"
	"image"
	"math"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// usualCell is the assumed cell size in pixels when the terminal does not report one.
var usualCell = image.Pt(10, 20)

// ImageProps configures [Image].
type ImageProps struct {
	widget.Props
	Source image.Image
	Fit    graphics.Fit
	Detail graphics.Detail
}

// Image implements component.Image.
func Image(p ImageProps) *element.Element { return widget.Render("Image", p.Key, renderImage, p) }

func renderImage(c *state.Ctx, p ImageProps) element.Node {
	th := widget.UseTheme(c)
	source := p.Source
	if fb, ok := source.(*graphics.Framebuffer); ok && fb == nil {
		source = nil
	}
	revision := widget.UseRevision(c, state.On(source))
	if source == nil || source.Bounds().Empty() {
		label := cmp.Or(p.Label, widget.UseWords(c).Image)
		return widget.Host("Image", p.As("img"), widget.Line(label, widget.Quiet(th)))
	}
	cell := state.Use(c, app.Current).Capabilities().Cell
	if cell.X <= 0 || cell.Y <= 0 {
		cell = usualCell
	}
	picture := dom.Picture{
		Image: source, Fit: p.Fit, Detail: cmp.Or(p.Detail, graphics.DetailColor),
		Size: ownSize(source.Bounds().Size(), cell, &p.Style), Revision: revision,
	}
	return widget.Drawing("Image", p.Dress(bounded(picture.Size, &p.Style)).As("img"), picture)
}

// ownSize returns an image's intrinsic size in cells. When own specifies only a
// fixed height, it scales the width proportionally to match that height.
func ownSize(size, cell image.Point, own *style.Style) style.Size {
	room := style.Size{W: (size.X + cell.X - 1) / cell.X, H: (size.Y + cell.Y - 1) / cell.Y}
	if own.Width == style.Auto && own.Height != style.Auto {
		if h, ok := fixed(own.Height); ok {
			room = style.Size{W: math.MaxInt32, H: max(1, h-frameOf(own).H)}
		}
	}
	return graphics.CellSize(size, cell, room)
}

// fixed resolves d to a cell count if it is independent of parent size.
func fixed(d style.Dimension) (cells int, ok bool) {
	const some, other = 1 << 10, 1 << 11
	cells, ok = d.Resolve(some)
	if again, _ := d.Resolve(other); again != cells {
		return 0, false
	}
	return cells, ok
}

// frameOf returns the total width and height added by own's padding and border.
func frameOf(own *style.Style) style.Size {
	const side = 1 << 10
	inside := style.Rect{Size: style.Size{W: side, H: side}}.Inset(own.Padding)
	frame := style.Size{W: side - inside.W, H: side - inside.H}
	if own.Border.Frame != "" && own.Border.Frame != style.FrameNone {
		sides := cmp.Or(own.Border.Sides, style.Top|style.Right|style.Bottom|style.Left)
		for _, s := range [...]style.Side{style.Left, style.Right} {
			if sides.Has(s) {
				frame.W++
			}
		}
		for _, s := range [...]style.Side{style.Top, style.Bottom} {
			if sides.Has(s) {
				frame.H++
			}
		}
	}
	return frame
}

// bounded returns default style constraints that allow shrinking an image while
// preventing parents from stretching it beyond size unless own requests it.
func bounded(size style.Size, own *style.Style) style.Style {
	look := style.Style{MinHeight: style.Zero}
	if own.Width != style.Auto || own.FlexGrow > 0 || own.FlexBasis != style.Auto || own.AlignSelf == style.Stretch {
		return look
	}
	frame := frameOf(own)
	look.MaxWidth = style.Cells(size.W + frame.W)
	if own.Height == style.Auto {
		look.MaxHeight = style.Cells(size.H + frame.H)
	}
	return look
}
