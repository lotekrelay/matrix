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
	// kittyChunk is the raw payload size per Kitty graphics command (4096 bytes base64-encoded, the protocol maximum).
	kittyChunk = 4096 / 4 * 3
	// keepZlib is the maximum compressed buffer capacity retained in zlibPool.
	keepZlib = 2 << 20
)

const stringEnd = "\x1b\\"

// KittyPlacement describes how to display an uploaded Kitty graphics image at
// the current cursor position without moving the cursor.
type KittyPlacement struct {
	Image  uint32          // Uploaded image ID.
	ID     uint32          // Placement ID scoped to Image; reusing an ID replaces the existing placement.
	Cols   int             // Display width in cells, or 0 to use the image's natural width.
	Rows   int             // Display height in cells, or 0 to use the image's natural height.
	Source image.Rectangle // Source crop rectangle in pixels; empty displays the full image.
	Z      int32           // Z-index; negative values draw behind text, values below -1<<30 behind cell backgrounds.
}

type zlibEncoder struct {
	buf bytes.Buffer
	w   *zlib.Writer
}

var zlibPool = sync.Pool{New: func() any {
	enc := new(zlibEncoder)
	enc.w, _ = zlib.NewWriterLevel(&enc.buf, zlib.BestSpeed)
	return enc
}}

// compress zlib-compresses data, reporting whether the compressed output is smaller than data.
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

// AppendKittyImage appends Kitty graphics commands to transmit fb under id
// (which must be non-zero) without displaying it. Any existing image with the
// same ID is replaced. The terminal replies only on error.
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

// AppendKittyPlacement appends a Kitty graphics command to display a
// previously transmitted image. The terminal replies only on error.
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

// AppendKittyDelete appends a Kitty graphics command to delete the image with
// the given ID and all of its placements.
func AppendKittyDelete(dst []byte, id uint32) []byte {
	if id == 0 {
		return dst
	}
	dst = append(dst, "\x1b_Ga=d,d=I"...)
	dst = appendKey(dst, 'i', int64(id))
	return append(dst, ",q=2"+stringEnd...)
}

// AppendKittyDeletePlacement appends a Kitty graphics command to remove one
// placement of an image without deleting the image data.
func AppendKittyDeletePlacement(dst []byte, id, placement uint32) []byte {
	if id == 0 || placement == 0 {
		return dst
	}
	dst = append(dst, "\x1b_Ga=d,d=i"...)
	dst = appendKey(dst, 'i', int64(id))
	dst = appendKey(dst, 'p', int64(placement))
	return append(dst, ",q=2"+stringEnd...)
}

// AppendKittyDeleteAll appends a Kitty graphics command to remove all visible
// placements on screen, including those from other programs, and free any
// unreferenced image data.
func AppendKittyDeleteAll(dst []byte) []byte {
	return append(dst, "\x1b_Ga=d,d=A,q=2"+stringEnd...)
}

// AppendKittyQuery appends a Kitty graphics capability query with the given
// image ID. Supporting terminals reply with id without storing any image data.
func AppendKittyQuery(dst []byte, id uint32) []byte {
	dst = append(dst, "\x1b_Ga=q,t=d,f=24,s=1,v=1"...)
	dst = appendKey(dst, 'i', int64(id))
	return append(dst, ";AAAA"+stringEnd...)
}

func appendKey(dst []byte, name byte, value int64) []byte {
	return strconv.AppendInt(append(dst, ',', name, '='), value, 10)
}
