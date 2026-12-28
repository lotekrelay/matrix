package gfx

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"image"
	"strconv"
	"sync"

	"github.com/lotekrelay/matrix/graphics"
)

const (
	// kittyChunk is how many bytes go into one command, which are 4096 as base64, the most that is allowed.
	kittyChunk = 4096 / 4 * 3
	// keepZlib is the largest compressed image whose buffer to keep for the next one.
	keepZlib = 2 << 20
)

const stringEnd = "\x1b\\"

// KittyPlacement is where and how an image of the Kitty graphics protocol shows. Its top left corner is where the
// cursor is, which does not move.
type KittyPlacement struct {
	Image  uint32          // ID of the image.
	ID     uint32          // ID of the placement among those of the image. One with the same ID is replaced.
	Cols   int             // Width in cells, or 0 for that of the image.
	Rows   int             // Height in cells, or 0 for that of the image.
	Source image.Rectangle // Part to show, in pixels from its top left corner. Empty for all of it.
	Z      int32           // Order among images. Below 0 it is behind text, below -1<<30 behind backgrounds as well.
}

// zlibEncoder is a writer and what it writes to.
type zlibEncoder struct {
	buf bytes.Buffer
	w   *zlib.Writer
}

var zlibPool = sync.Pool{New: func() any {
	enc := new(zlibEncoder)
	enc.w, _ = zlib.NewWriterLevel(&enc.buf, zlib.BestSpeed)
	return enc
}}

// compress returns data compressed, or false if that does not make it smaller.
func (e *zlibEncoder) compress(data []byte) ([]byte, bool) {
	e.buf.Reset()
	e.w.Reset(&e.buf)
	_, writeErr := e.w.Write(data)
	closeErr := e.w.Close()
	return e.buf.Bytes(), writeErr == nil && closeErr == nil && e.buf.Len() < len(data)
}

func (e *zlibEncoder) release() {
	if e.buf.Cap() <= keepZlib {
		zlibPool.Put(e)
	}
}

// AppendKittyImage appends the commands that give the terminal fb under an ID, which must not be 0, without showing it.
// It replaces an image with the same ID. The terminal replies only if it fails.
func AppendKittyImage(dst []byte, fb *graphics.Framebuffer, id uint32) []byte {
	if id == 0 || !valid(fb) {
		return dst
	}
	px := rgba(fb)
	format := 32
	if px.opaque() {
		full := px
		px, format = px.rgb(), 24
		full.release()
	}
	defer px.release()
	enc := zlibPool.Get().(*zlibEncoder)
	defer enc.release()
	data, smaller := enc.compress(px.pix)
	if !smaller {
		data = px.pix
	}

	dst = append(dst, "\x1b_Ga=t"...)
	dst = appendKey(dst, 'f', int64(format))
	dst = appendKey(dst, 's', int64(px.w))
	dst = appendKey(dst, 'v', int64(px.h))
	dst = appendKey(dst, 'i', int64(id))
	if smaller {
		dst = append(dst, ",o=z"...)
	}
	dst = append(dst, ",q=1,"...)
	for {
		chunk := data[:min(len(data), kittyChunk)]
		data = data[len(chunk):]
		if len(data) == 0 {
			dst = append(dst, "m=0;"...)
			dst = base64.StdEncoding.AppendEncode(dst, chunk)
			return append(dst, stringEnd...)
		}
		dst = append(dst, "m=1;"...)
		dst = base64.StdEncoding.AppendEncode(dst, chunk)
		dst = append(dst, stringEnd+"\x1b_G"...)
	}
}

// AppendKittyPlacement appends the command that shows an image the terminal has. The terminal replies only if it fails.
func AppendKittyPlacement(dst []byte, p KittyPlacement) []byte {
	if p.Image == 0 {
		return dst
	}
	dst = append(dst, "\x1b_Ga=p"...)
	dst = appendKey(dst, 'i', int64(p.Image))
	if p.ID != 0 {
		dst = appendKey(dst, 'p', int64(p.ID))
	}
	if !p.Source.Empty() {
		dst = appendKey(dst, 'x', int64(p.Source.Min.X))
		dst = appendKey(dst, 'y', int64(p.Source.Min.Y))
		dst = appendKey(dst, 'w', int64(p.Source.Dx()))
		dst = appendKey(dst, 'h', int64(p.Source.Dy()))
	}
	if p.Cols > 0 {
		dst = appendKey(dst, 'c', int64(p.Cols))
	}
	if p.Rows > 0 {
		dst = appendKey(dst, 'r', int64(p.Rows))
	}
	if p.Z != 0 {
		dst = appendKey(dst, 'z', int64(p.Z))
	}
	return append(dst, ",C=1,q=1"+stringEnd...)
}

// AppendKittyDelete appends the command that has the terminal forget an image, along with all of its placements.
func AppendKittyDelete(dst []byte, id uint32) []byte {
	if id == 0 {
		return dst
	}
	dst = append(dst, "\x1b_Ga=d,d=I"...)
	dst = appendKey(dst, 'i', int64(id))
	return append(dst, ",q=2"+stringEnd...)
}

// AppendKittyDeletePlacement appends the command that takes one placement of an image off the screen. The terminal
// keeps the image.
func AppendKittyDeletePlacement(dst []byte, id, placement uint32) []byte {
	if id == 0 || placement == 0 {
		return dst
	}
	dst = append(dst, "\x1b_Ga=d,d=i"...)
	dst = appendKey(dst, 'i', int64(id))
	dst = appendKey(dst, 'p', int64(placement))
	return append(dst, ",q=2"+stringEnd...)
}

// AppendKittyDeleteAll appends the command that takes all images off the screen, also those of other programs. The
// terminal forgets the ones that show nowhere else.
func AppendKittyDeleteAll(dst []byte) []byte {
	return append(dst, "\x1b_Ga=d,d=A,q=2"+stringEnd...)
}

// AppendKittyQuery appends the command that asks whether the terminal knows the protocol. One that does replies with
// id, and stores nothing.
func AppendKittyQuery(dst []byte, id uint32) []byte {
	dst = append(dst, "\x1b_Ga=q,t=d,f=24,s=1,v=1"...)
	dst = appendKey(dst, 'i', int64(id))
	return append(dst, ";AAAA"+stringEnd...)
}

func appendKey(dst []byte, name byte, value int64) []byte {
	return strconv.AppendInt(append(dst, ',', name, '='), value, 10)
}
