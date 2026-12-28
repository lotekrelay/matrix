package gfx

import "bytes"

// WrapTmux puts every sequence in dst[from:] into an envelope that tmux passes on to the terminal outside of it, if
// its option allow-passthrough is on. Each is up to a string terminator, so one ended by a bell shares its envelope
// with the next.
//
// It is for the Kitty graphics protocol and inline images of iTerm2, which tmux does not know. Sixel it draws itself.
// The position of the cursor has to be in the envelope as well, since tmux leaves the real cursor elsewhere, and counts
// from the corner of the outer terminal.
func WrapTmux(dst []byte, from int) []byte {
	seqs := bytes.Clone(dst[from:])
	dst = dst[:from]
	for len(seqs) > 0 {
		// One envelope for all could be longer than what tmux takes.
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
