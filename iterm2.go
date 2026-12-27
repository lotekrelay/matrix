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

// frameGraphics makes the graphics commands dst[from:], each ended by ST or BEL and with the cursor
// position it draws at, reach the terminal of caps. Every graphics command but Sixel goes through here:
//   - tmux draws Sixel itself, in the right pane, and says so in its DA1 reply, so Sixel is sent bare.
//   - tmux knows neither the Kitty nor the iTerm2 protocol. Their commands go to the terminal outside it in
//     passthrough envelopes (tmux needs `allow-passthrough on`), and so do the cursor positions, because
//     tmux leaves the real cursor where it last drew. Those count from the corner of the outer terminal,
//     which tmux gives an application no way to know, so these protocols are used inside tmux only if
//     MATRIX_GRAPHICS or [WithCapabilities] asks for them.
//
// Each command gets an envelope of its own, as tmux drops one that outgrows its input buffer.
func frameGraphics(dst []byte, from int, caps Capabilities) []byte {
	if !caps.InTmux {
		return dst
	}
	seq := bytes.Clone(dst[from:])
	dst = dst[:from]
	for len(seq) > 0 {
		n := len(seq)
		if i := bytes.Index(seq, []byte("\x1b\\")); i >= 0 {
			n = i + 2
		}
		dst = append(dst, "\x1bPtmux;"...)
		dst = append(dst, bytes.ReplaceAll(seq[:n], []byte{0x1b}, []byte{0x1b, 0x1b})...)
		dst = append(dst, "\x1b\\"...)
		seq = seq[n:]
	}
	return dst
}

// iterm2AppendFrame draws fb over the whole screen, as one synchronized update when syncOut is set.
func iterm2AppendFrame(dst []byte, fb *Framebuffer, cols, rows int, caps Capabilities, syncOut bool) []byte {
	if syncOut {
		dst = append(dst, seqBeginSyncOutput...)
	}
	dst = append(dst, seqHideCursor...)
	from := len(dst)
	dst = iterm2AppendImage(appendCursorPos(dst, 1, 1), fb, cols, rows)
	dst = frameGraphics(dst, from, caps)
	if syncOut {
		dst = append(dst, seqEndSyncOutput...)
	}
	return dst
}
