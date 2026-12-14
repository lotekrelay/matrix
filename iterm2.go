package matrix

import (
	"bytes"
	"strconv"
	"sync"
)

var pngBufPool = sync.Pool{
	New: func() any { return bytes.NewBuffer(make([]byte, 0, 64*1024)) },
}

// iterm2AppendImage encodes pb using the iTerm2 Inline Image Protocol (OSC 1337),
// supported by iTerm2, VS Code (xterm-addon-image), WezTerm, Tabby, Warp, Rio, and Mintty.
func iterm2AppendImage(dst []byte, pb *Framebuffer, cols, rows int) []byte {
	if !pb.valid() || cols <= 0 || rows <= 0 {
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
	dst = appendBase64(dst, raw)
	return append(dst, '\x07')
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
	return append(dst, "\x1b\\"...)
}

// encodeFullPixelFrame encodes a unified composited RGBA framebuffer for in-terminal
// full-frame presentation across Kitty Graphics, iTerm2 OSC 1337, or DEC Sixel.
func encodeFullPixelFrame(dst []byte, fb *Framebuffer, cols, rows int, caps Capabilities, frameID uint32) ([]byte, bool) {
	if !fb.valid() || cols <= 0 || rows <= 0 {
		return dst, false
	}
	origLen := len(dst)
	syncOut := caps.SyncOutput
	if syncOut {
		dst = append(dst, seqBeginSyncOutput...)
	}
	dst = append(dst, seqHideCursor...)
	dst = appendCursorPos(dst, 1, 1)

	var innerBuf []byte
	target := &dst
	if caps.InTmux {
		target = &innerBuf
	}

	ok := false
	switch {
	case caps.KittyGraphics:
		// Ping-pong between two dedicated image IDs outside kittyStore's ID range:
		// zero flicker on swap and bounded GPU memory.
		const fullFrameIDBase uint32 = 0x4E590000
		curID := fullFrameIDBase + 1 + (frameID & 1)
		prevID := fullFrameIDBase + 1 + ((frameID ^ 1) & 1)
		*target = kittyAppendTransmit(*target, fb, curID, true)
		*target = kittyAppendPlace(*target, kittyPlaceOptions{
			ImageID:     curID,
			PlacementID: 1,
			Cols:        cols,
			Rows:        rows,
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
		return dst[:origLen], false
	}
	if caps.InTmux {
		dst = tmuxWrapPassthrough(dst, innerBuf)
	}
	if syncOut {
		dst = append(dst, seqEndSyncOutput...)
	}
	return dst, true
}
