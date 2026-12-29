package ansi

import (
	"iter"
	"strconv"
	"strings"

	"github.com/lotekrelay/matrix/internal/pack"
	"github.com/lotekrelay/matrix/style"
)

// Runs yields runs of text from s paired with their active [style.Ink],
// stripping escape sequences and control characters other than '\n' and '\t'.
// Initial styling starts from ink. Consecutive runs may share the same ink if
// stripped sequences appeared between them.
func Runs(s string, ink style.Ink) iter.Seq2[string, style.Ink] {
	return func(yield func(string, style.Ink) bool) {
		start, end := 0, 0
		open := ink
		for at := 0; at < len(s); {
			tok, _ := Next(s[at:])
			from := at
			at += len(tok.Raw)
			switch {
			case tok.Kind == SGR:
				ApplySGR(&ink, tok.Arg)
			case tok.Kind == Link:
				ink.Link = tok.Arg
			case tok.isShown():
				if from != end || ink != open {
					if start < end && !yield(s[start:end], open) {
						return
					}
					start, open = from, ink
				}
				end = at
			}
		}
		if start < end {
			yield(s[start:end], open)
		}
	}
}

// ApplySGR updates ink by applying SGR parameters from params.
// Attributes and colors turned off by the sequence are cleared to their zero
// values; SGR 0 resets all fields except ink.Link.
func ApplySGR(ink *style.Ink, params string) {
	for more := true; more; {
		var param string
		param, params, more = strings.Cut(params, ";")
		if strings.IndexByte(param, ':') >= 0 {
			applyColonSGR(ink, param)
			continue
		}
		n, ok := parseNumber(param)
		if !ok {
			continue
		}
		switch {
		case n == 0:
			*ink = style.Ink{Link: ink.Link}
		case n == 1:
			ink.Attrs |= style.Bold
		case n == 2:
			ink.Attrs |= style.Dim
		case n == 3:
			ink.Attrs |= style.Italic
		case n == 4:
			ink.Underline = style.UnderlineSingle
		case n == 5 || n == 6:
			ink.Attrs |= style.Blink
		case n == 7:
			ink.Attrs |= style.Reverse
		case n == 9:
			ink.Attrs |= style.Strikethrough
		case n == 21:
			ink.Underline = style.UnderlineDouble
		case n == 22:
			ink.Attrs &^= style.Bold | style.Dim
		case n == 23:
			ink.Attrs &^= style.Italic
		case n == 24:
			ink.Underline = style.UnderlineAuto
		case n == 25:
			ink.Attrs &^= style.Blink
		case n == 27:
			ink.Attrs &^= style.Reverse
		case n == 29:
			ink.Attrs &^= style.Strikethrough
		case n >= 30 && n <= 37:
			ink.FG = palette(n - 30)
		case n >= 40 && n <= 47:
			ink.BG = palette(n - 40)
		case n >= 90 && n <= 97:
			ink.FG = palette(n - 90 + 8)
		case n >= 100 && n <= 107:
			ink.BG = palette(n - 100 + 8)
		case n == 39 || n == 49 || n == 59:
			*colorOf(ink, n-1) = style.NoColor
		case n == 38 || n == 48 || n == 58:
			var c style.Color
			if c, params, more, ok = parseColor(params, more); ok {
				*colorOf(ink, n) = c
			}
		}
	}
}

// applyColonSGR applies a single SGR parameter with colon-separated subparameters.
func applyColonSGR(ink *style.Ink, param string) {
	var few [8]string
	args := few[:0]
	for more := true; more && len(args) < cap(args); {
		var arg string
		arg, param, more = strings.Cut(param, ":")
		args = append(args, arg)
	}
	code, ok := parseNumber(args[0])
	if !ok {
		return
	}
	switch code {
	case 4:
		if kind, ok := parseNumber(args[1]); ok && kind < len(underlines) {
			ink.Underline = underlines[kind]
		}
	case 38, 48, 58:
		if c, ok := parseColonColor(args[1:]); ok {
			*colorOf(ink, code) = c
		}
	}
}

// underlines maps SGR 4:<n> subparameter indices to underline styles.
var underlines = [...]style.Underline{
	style.UnderlineAuto,
	style.UnderlineSingle,
	style.UnderlineDouble,
	style.UnderlineCurly,
	style.UnderlineDotted,
	style.UnderlineDashed,
}

// colorOf returns a pointer to the ink color field targeted by SGR code (38, 48, or 58).
func colorOf(ink *style.Ink, code int) *style.Color {
	switch code {
	case 38:
		return &ink.FG
	case 48:
		return &ink.BG
	}
	return &ink.UnderlineColor
}

func palette(index int) style.Color { return style.Color(pack.ANSI(uint8(index))) }

// parseNumber parses a non-negative decimal SGR parameter, returning 0 for an empty string.
func parseNumber(s string) (n int, ok bool) {
	for i := range len(s) {
		c := s[i]
		if c < '0' || c > '9' {
			return 0, false
		}
		if n < 1_000_000 {
			n = n*10 + int(c-'0')
		}
	}
	return n, true
}

func parseByte(s string) (uint8, bool) {
	n, ok := parseNumber(s)
	return uint8(min(n, 255)), ok
}

func parseIndex(s string) (style.Color, bool) {
	n, ok := parseByte(s)
	return palette(int(n)), ok
}

func parseRGB(red, green, blue string) (style.Color, bool) {
	r, okR := parseByte(red)
	g, okG := parseByte(green)
	b, okB := parseByte(blue)
	return style.Color(pack.RGB(r, g, b)), okR && okG && okB
}

// parseColonColor parses colon-separated color subparameters: 5:index, 2:r:g:b,
// or 2:colorspace:r:g:b (ignoring any trailing subparameters).
func parseColonColor(args []string) (style.Color, bool) {
	mode, ok := parseNumber(args[0])
	switch {
	case !ok:
	case mode == 5 && len(args) >= 2:
		return parseIndex(args[1])
	case mode == 2 && len(args) >= 5:
		return parseRGB(args[2], args[3], args[4])
	case mode == 2 && len(args) == 4:
		return parseRGB(args[1], args[2], args[3])
	}
	return style.NoColor, false
}

// parseColor parses a semicolon-separated 5;index or 2;r;g;b color from params,
// returning the remaining string and whether more parameters follow.
func parseColor(params string, more bool) (c style.Color, rest string, left, ok bool) {
	next := func() (param string) {
		if ok = ok && more; ok {
			param, params, more = strings.Cut(params, ";")
		}
		return param
	}
	ok = true
	switch next() {
	case "5":
		index := next()
		if ok {
			c, ok = parseIndex(index)
		}
	case "2":
		r, g, b := next(), next(), next()
		if ok {
			c, ok = parseRGB(r, g, b)
		}
	default:
		ok = false
	}
	return c, params, more, ok
}

// AppendInk appends the OSC 8 and SGR escape sequences needed to transition
// terminal state from from to to. Pass a zero [style.Ink] for to to reset
// styling and close any open hyperlink.
func AppendInk(buf []byte, from, to style.Ink) []byte {
	if from.Link != to.Link {
		buf = AppendLink(buf, "", to.Link)
	}
	return appendSGR(buf, plain(from), plain(to))
}

// AppendLink appends an OSC 8 hyperlink sequence for url to buf, or closes the
// active hyperlink when url is empty. Bytes outside printable ASCII (0x21-0x7E)
// in url are percent-encoded. Callers must pass plain-text key=value pairs in params.
func AppendLink(buf []byte, params, url string) []byte {
	const hex = "0123456789ABCDEF"
	buf = append(buf, "\x1b]8;"...)
	buf = append(buf, params...)
	buf = append(buf, ';')
	for i := range len(url) {
		if c := url[i]; c > 0x20 && c < 0x7f {
			buf = append(buf, c)
		} else {
			buf = append(buf, '%', hex[c>>4], hex[c&0x0f])
		}
	}
	return append(buf, "\x1b\\"...)
}

// plain normalizes ink for SGR diffing by clearing Link and collapsing
// visually equivalent unset/default values to their zero values.
func plain(ink style.Ink) style.Ink {
	ink.Link = ""
	ink.Attrs &^= style.Regular
	if ink.Underline == style.UnderlineNone {
		ink.Underline = style.UnderlineAuto
	}
	for _, c := range [...]*style.Color{&ink.FG, &ink.BG, &ink.UnderlineColor} {
		if kind := pack.KindOf(uint64(*c)); kind == pack.ColorDefault || kind == pack.ColorTransparent {
			*c = style.NoColor
		}
	}
	return ink
}

// attrParams maps style attributes to their SGR enable/disable codes.
// SGR 22 clears both Bold and Dim.
var attrParams = [...]struct {
	attr    style.Attr
	on, off int64
	cleared style.Attr
}{
	{style.Bold, 1, 22, style.Bold | style.Dim},
	{style.Dim, 2, 22, style.Bold | style.Dim},
	{style.Italic, 3, 23, style.Italic},
	{style.Blink, 5, 25, style.Blink},
	{style.Reverse, 7, 27, style.Reverse},
	{style.Strikethrough, 9, 29, style.Strikethrough},
}

func appendSGR(buf []byte, from, to style.Ink) []byte {
	switch {
	case from == to:
		return buf
	case to == style.Ink{}:
		return append(buf, "\x1b[0m"...)
	}
	buf = append(buf, "\x1b["...)
	if to.FG == 0 && to.BG == 0 && to.UnderlineColor == 0 && from.Attrs&^to.Attrs != 0 {
		buf = append(buf, "0;"...)
		from = style.Ink{}
	}
	for _, p := range attrParams {
		if from.Attrs&^to.Attrs&p.attr != 0 {
			buf = appendParam(buf, p.off)
			from.Attrs &^= p.cleared
		}
	}
	for _, p := range attrParams {
		if to.Attrs&^from.Attrs&p.attr != 0 {
			buf = appendParam(buf, p.on)
		}
	}
	if from.Underline != to.Underline {
		switch to.Underline {
		case style.UnderlineAuto:
			buf = appendParam(buf, 24)
		case style.UnderlineSingle:
			buf = appendParam(buf, 4)
		default:
			for i, u := range underlines {
				if u == to.Underline {
					buf = append(buf, "4:"...)
					buf = appendParam(buf, int64(i))
				}
			}
		}
	}
	if from.FG != to.FG {
		buf = appendColor(buf, 38, to.FG)
	}
	if from.BG != to.BG {
		buf = appendColor(buf, 48, to.BG)
	}
	if from.UnderlineColor != to.UnderlineColor {
		buf = appendColor(buf, 58, to.UnderlineColor)
	}
	buf[len(buf)-1] = 'm' // Replace the trailing semicolon.
	return buf
}

func appendParam(buf []byte, n int64) []byte {
	return append(strconv.AppendInt(buf, n, 10), ';')
}

// appendColor appends SGR parameters for color c using base code 38 (FG),
// 48 (BG), or 58 (underline). Underline colors use colon subparameters so
// terminals that do not support SGR 58 ignore the whole sequence instead of
// misinterpreting trailing numbers as separate SGR codes.
func appendColor(buf []byte, code int64, c style.Color) []byte {
	if c == style.NoColor {
		return appendParam(buf, code+1)
	}
	if pack.KindOf(uint64(c)) == pack.ColorANSI {
		n := int64(pack.ANSIOf(uint64(c)))
		switch {
		case code == 58:
			buf = append(buf, "58:5:"...)
		case n < 8:
			return appendParam(buf, code-8+n)
		case n < 16:
			return appendParam(buf, code+52+n-8)
		default:
			buf = appendParam(appendParam(buf, code), 5)
		}
		return appendParam(buf, n)
	}
	rgb := c.NRGBA()
	if code == 58 {
		buf = append(buf, "58:2::"...)
		buf = append(strconv.AppendUint(buf, uint64(rgb.R), 10), ':')
		buf = append(strconv.AppendUint(buf, uint64(rgb.G), 10), ':')
		return appendParam(buf, int64(rgb.B))
	}
	buf = appendParam(appendParam(buf, code), 2)
	return appendParam(appendParam(appendParam(buf, int64(rgb.R)), int64(rgb.G)), int64(rgb.B))
}
