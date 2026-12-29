package start

import (
	"bytes"
	_ "embed"
	"image"
	"image/draw"
	_ "image/jpeg" // The picture is one.
	"sync"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/style"
)

//go:embed morpheus.jpg
var morpheusFile []byte

// morpheusPicture is the picture, which is read once.
var morpheusPicture = sync.OnceValue(func() *image.RGBA {
	decoded, _, err := image.Decode(bytes.NewReader(morpheusFile))
	if err != nil {
		return image.NewRGBA(image.Rect(0, 0, 1, 1))
	}
	picture := image.NewRGBA(decoded.Bounds())
	draw.Draw(picture, picture.Bounds(), decoded, decoded.Bounds().Min, draw.Src)
	return picture
})

// The point of the picture that stays in view when it is cut to
// fit: the face, as shares of the width and the height.
const (
	morpheusFaceX = 0.53
	morpheusFaceY = 0.37
	morpheusLeast = 0.62 // The share of a side that is never cut.
)

// morpheusDark is the color of the room around the picture.
var morpheusDark = style.RGB(0x0A, 0x0E, 0x0A)

// Morpheus is the picture on the first page of the guide: a still
// of the film that the library has its name from. It is shown in
// blocks, two of them to a character, and fills the room that it
// gets: the picture is scaled to cover it, and cut around the face.
func Morpheus() element.Node {
	return component.Canvas(component.CanvasProps{
		Label: "Morpheus", FlexGrow: 1, MinHeight: 10,
		Cells: drawMorpheus,
	})
}

// drawMorpheus fills b with the picture. A block is half a
// character high, which is about as high as it is wide.
func drawMorpheus(b *graphics.Buffer) {
	picture := morpheusPicture()
	size := picture.Bounds().Size()
	across, down := b.W, 2*b.H
	if across <= 0 || down <= 0 {
		return
	}
	// The picture covers the blocks: it is scaled until both of its
	// sides reach, and what is too much of the other side is cut. Of
	// that side at least morpheusLeast stays, so that a room which
	// is very wide or very high still shows who it is. The rest of
	// such a room is as dark as what is behind him.
	scale := max(float64(across)/float64(size.X), float64(down)/float64(size.Y))
	scale = min(scale,
		float64(across)/(morpheusLeast*float64(size.X)),
		float64(down)/(morpheusLeast*float64(size.Y)))
	left, before := morpheusPlace(float64(size.X), float64(across)/scale, morpheusFaceX)
	top, above := morpheusPlace(float64(size.Y), float64(down)/scale, morpheusFaceY)

	block := func(x, y int) style.Color {
		at := image.Rect(
			int(left+(float64(x)-before*scale)/scale), int(top+(float64(y)-above*scale)/scale),
			int(left+(float64(x+1)-before*scale)/scale), int(top+(float64(y+1)-above*scale)/scale),
		)
		if !at.Min.In(picture.Bounds()) {
			return morpheusDark
		}
		return morpheusMean(picture, at)
	}
	for y := range b.H {
		for x := range b.W {
			b.Set(style.Point{X: x, Y: y}, graphics.Cell{
				Text: "▀", Width: 1,
				Ink: style.Ink{FG: block(x, 2*y), BG: block(x, 2*y+1)},
			})
		}
	}
}

// morpheusPlace returns where along one side the part of the
// picture begins that shows, if room for shown of its pixels is
// there, and how many pixels stay free before it. A side that is
// too long is cut around the face, and one that is too short is in
// the middle of the room.
func morpheusPlace(length, shown, face float64) (from, free float64) {
	if shown >= length {
		return 0, (shown - length) / 2
	}
	return min(max(face*length-shown/2, 0), length-shown), 0
}

// morpheusMean returns the color that a part of the picture has on
// the whole, which is the color of the block that stands for it.
func morpheusMean(picture *image.RGBA, part image.Rectangle) style.Color {
	// A block that is smaller than a pixel has the one that it is in.
	part.Max.X, part.Max.Y = max(part.Max.X, part.Min.X+1), max(part.Max.Y, part.Min.Y+1)
	part = part.Intersect(picture.Bounds())
	var r, g, bl, n int
	for y := part.Min.Y; y < part.Max.Y; y++ {
		row := picture.Pix[picture.PixOffset(part.Min.X, y):]
		for x := range part.Dx() {
			r, g, bl = r+int(row[4*x]), g+int(row[4*x+1]), bl+int(row[4*x+2])
		}
		n += part.Dx()
	}
	if n == 0 {
		return style.Black
	}
	return style.RGB(uint8(r/n), uint8(g/n), uint8(bl/n))
}
