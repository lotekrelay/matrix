package matrix

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/png"
	"io"
	"slices"
	"strconv"
	"sync"
)

// ToRGBAImage returns a zero-copy *image.RGBA view backed by the framebuffer's pixels.
func (fb *Framebuffer) ToRGBAImage() *image.RGBA {
	if fb == nil || fb.Width <= 0 || fb.Height <= 0 || len(fb.Pix) < fb.Width*fb.Height*4 {
		return nil
	}
	return &image.RGBA{
		Pix:    fb.Pix[:fb.Width*fb.Height*4],
		Stride: fb.Width * 4,
		Rect:   image.Rect(0, 0, fb.Width, fb.Height),
	}
}

var fastPNGEncoder = png.Encoder{CompressionLevel: png.BestSpeed}

var pngBufPool = sync.Pool{
	New: func() any { return bytes.NewBuffer(make([]byte, 0, 64*1024)) },
}

// EncodePNG writes the framebuffer as a fast-compressed PNG to w.
func (fb *Framebuffer) EncodePNG(w io.Writer) error {
	img := fb.ToRGBAImage()
	if img == nil {
		return nil
	}
	return fastPNGEncoder.Encode(w, img)
}

// iterm2AppendImage encodes pb using the iTerm2 Inline Image Protocol (OSC 1337),
// supported by iTerm2, VS Code (xterm-addon-image), WezTerm, Tabby, Warp, Rio, and Mintty.
func iterm2AppendImage(dst []byte, pb *Framebuffer, cols, rows int) []byte {
	if pb == nil || pb.Width <= 0 || pb.Height <= 0 || cols <= 0 || rows <= 0 {
		return dst
	}
	buf := pngBufPool.Get().(*bytes.Buffer)
	buf.Reset()
	defer func() {
		if buf.Cap() <= 4<<20 {
			pngBufPool.Put(buf)
		}
	}()
	if err := pb.EncodePNG(buf); err != nil || buf.Len() == 0 {
		return dst
	}
	raw := buf.Bytes()

	dst = append(dst, "\x1b]1337;File=inline=1;size="...)
	dst = strconv.AppendInt(dst, int64(len(raw)), 10)
	dst = append(dst, ";width="...)
	dst = strconv.AppendInt(dst, int64(cols), 10)
	dst = append(dst, ";height="...)
	dst = strconv.AppendInt(dst, int64(rows), 10)
	dst = append(dst, ";preserveAspectRatio=0:"...)

	n := base64.StdEncoding.EncodedLen(len(raw))
	dst = slices.Grow(dst, n+1)
	base64.StdEncoding.Encode(dst[len(dst):len(dst)+n], raw)
	dst = dst[:len(dst)+n]
	dst = append(dst, '\x07')
	return dst
}

// tmuxWrapPassthrough wraps an escape sequence payload inside a tmux DCS
// passthrough envelope (requires tmux `allow-passthrough on`), doubling internal ESC bytes.
func tmuxWrapPassthrough(dst, seq []byte) []byte {
	dst = append(dst, "\x1bPtmux;"...)
	for _, b := range seq {
		if b == 0x1b {
			dst = append(dst, 0x1b, 0x1b)
		} else {
			dst = append(dst, b)
		}
	}
	dst = append(dst, "\x1b\\"...)
	return dst
}

// encodeFullPixelFrame encodes a unified composited RGBA framebuffer for in-terminal
// full-frame presentation across Kitty Graphics, iTerm2 OSC 1337, or DEC Sixel.
func encodeFullPixelFrame(dst []byte, fb *Framebuffer, cols, rows int, caps Capabilities, frameID uint32) ([]byte, bool) {
	if fb == nil || fb.Width <= 0 || fb.Height <= 0 || cols <= 0 || rows <= 0 {
		return dst, false
	}
	syncOut := caps.SyncOutput
	if syncOut {
		dst = append(dst, seqBeginSyncOutput...)
	}
	// Home cursor & hide cursor for atomic full-frame paint.
	dst = append(dst, "\x1b[?25l\x1b[1;1H"...)

	var payload []byte
	var innerBuf []byte
	target := &dst
	if caps.InTmux {
		target = &innerBuf
	}

	ok := false
	switch {
	case caps.KittyGraphics:
		// Ping-pong between two dedicated image IDs inside the same DEC 2026 frame:
		// zero flicker on swap and bounded GPU memory (never leaks per-frame image IDs).
		const fullFrameIDBase uint32 = 0x4D58FF00
		curID := fullFrameIDBase + 1 + (frameID & 1)
		prevID := fullFrameIDBase + 1 + ((frameID ^ 1) & 1)
		*target = kittyAppendTransmit(*target, fb, curID, true)
		*target = kittyAppendPlace(*target, kittyPlaceOptions{
			ImageID:     curID,
			PlacementID: 1,
			Cols:        cols,
			Rows:        rows,
			ZIndex:      0,
		})
		if frameID > 1 {
			*target = kittyAppendDelete(*target, prevID)
		}
		ok = true
	case caps.ITerm2Graphics:
		*target = iterm2AppendImage(*target, fb, cols, rows)
		ok = true
	case caps.Sixel:
		*target = sixelAppendImage(*target, fb)
		ok = true
	}

	if !ok {
		return dst[:0], false
	}
	if caps.InTmux {
		payload = innerBuf
		dst = tmuxWrapPassthrough(dst, payload)
	}
	if syncOut {
		dst = append(dst, seqEndSyncOutput...)
	}
	return dst, true
}
