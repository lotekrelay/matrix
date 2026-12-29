package gfx

import "bytes"

// WrapTmux wraps each escape sequence in dst[from:] in a tmux DCS passthrough
// envelope, which tmux forwards to the outer terminal when allow-passthrough
// is enabled. Sequences are split at ST ("\x1b\\"), so BEL-terminated sequences
// share an envelope with the following sequence.
//
// Use this for Kitty graphics and iTerm2 inline images, which tmux does not
// interpret (tmux handles Sixel natively). Include cursor positioning inside
// the wrapped range using outer-terminal coordinates, because tmux does not
// synchronize the outer cursor position.
func WrapTmux(dst []byte, from int) []byte {
	seqs := bytes.Clone(dst[from:])
	dst = dst[:from]
	for len(seqs) > 0 {
		// Split on ST so individual passthrough payloads stay within tmux's buffer limit.
		n := len(seqs)
		if i := bytes.Index(seqs, []byte(stringEnd)); i >= 0 {
			n = i + len(stringEnd)
		}
		dst = append(dst, "\x1bPtmux;"...)
		for _, c := range seqs[:n] {
			if c == 0x1b {
				dst = append(dst, c)
			}
			dst = append(dst, c)
		}
		dst = append(dst, stringEnd...)
		seqs = seqs[n:]
	}
	return dst
}
