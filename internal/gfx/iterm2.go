package gfx

import (
	"bytes"
	"encoding/base64"
	"image/png"
	"strconv"
	"sync"

	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/style"
)

// keepPNG is the maximum PNG buffer capacity retained in pngPool.
const keepPNG = 4 << 20

var pngPool = sync.Pool{New: func() any { return new(bytes.Buffer) }}

// pngBuffers implements [png.EncoderBufferPool] using a sync.Pool.
type pngBuffers struct{ pool sync.Pool }

func (b *pngBuffers) Get() *png.EncoderBuffer {
	buf, _ := b.pool.Get().(*png.EncoderBuffer)
	return buf
}

func (b *pngBuffers) Put(buf *png.EncoderBuffer) { b.pool.Put(buf) }

var pngEncoder = png.Encoder{CompressionLevel: png.BestSpeed, BufferPool: new(pngBuffers)}

// AppendITerm2 appends fb encoded as an iTerm2 inline image (OSC 1337)
// stretched to size cells. It is supported by iTerm2, WezTerm, Tabby, Warp,
// Rio, mintty, and the VS Code integrated terminal. The cursor advances past
// the image.
func AppendITerm2(dst []byte, fb *graphics.Framebuffer, size style.Size) []byte {
	if !valid(fb) || size.W <= 0 || size.H <= 0 {
		return dst
	}
	buf := pngPool.Get().(*bytes.Buffer)
	buf.Reset()
	defer func() {
		if buf.Cap() <= keepPNG {
			pngPool.Put(buf)
		}
	}()
	if err := pngEncoder.Encode(buf, &fb.NRGBA); err != nil {
		return dst // Image exceeds PNG size limits.
	}
	dst = append(dst, "\x1b]1337;File=inline=1;size="...)
	dst = strconv.AppendInt(dst, int64(buf.Len()), 10)
	dst = append(dst, ";width="...)
	dst = strconv.AppendInt(dst, int64(size.W), 10)
	dst = append(dst, ";height="...)
	dst = strconv.AppendInt(dst, int64(size.H), 10)
	dst = append(dst, ";preserveAspectRatio=0:"...)
	dst = base64.StdEncoding.AppendEncode(dst, buf.Bytes())
	return append(dst, '\a')
}
