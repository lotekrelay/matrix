package matrix

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/rivo/uniseg"
)

type ansiSeqKind uint8

const (
	ansiSeqNone ansiSeqKind = iota
	ansiSeqSGR
	ansiSeqOSC8
	ansiSeqOther
)

type ansiSeq struct {
	kind     ansiSeqKind
	end      int
	pStart   int
	pEnd     int
	uriStart int
	uriEnd   int
	sevenBit bool
}

type ansiState struct {
	fg, bg, ul Color
	attrs      TextAttr
	link       string
}

func (s ansiState) hasSGR() bool {
	return s.fg.IsSet() || s.bg.IsSet() || s.ul.IsSet() || s.attrs != AttrNone
}

func (s ansiState) toStyle() Style {
	return Style{
		FG:             s.fg,
		BG:             s.bg,
		UnderlineColor: s.ul,
		Attrs:          s.attrs,
		LinkURL:        s.link,
	}
}

func hasESCOrC1(s string) bool {
	for i := 0; i < len(s); {
		b := s[i]
		if b < utf8.RuneSelf {
			if b == 0x1b {
				return true
			}
			i++
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if (r >= 0x80 && r <= 0x9f) || (r == utf8.RuneError && size == 1 && b >= 0x80 && b <= 0x9f) {
			return true
		}
		i += size
	}
	return false
}

func scanANSISeq(s string, i int) ansiSeq {
	b := s[i]
	if b == 0x1b {
		if i+1 >= len(s) {
			return ansiSeq{kind: ansiSeqOther, end: len(s), sevenBit: true}
		}
		next := s[i+1]
		switch next {
		case '[':
			return scanCSI(s, i+2, true)
		case ']':
			return scanOSC(s, i+2, true)
		case 'P', 'X', '^', '_':
			return scanStringSeq(s, i+2, true)
		}
		if next >= 0x20 && next <= 0x2f {
			j := i + 1
			for j < len(s) && s[j] >= 0x20 && s[j] <= 0x2f {
				j++
			}
			if j < len(s) && s[j] >= 0x30 && s[j] <= 0x7e {
				j++
			}
			return ansiSeq{kind: ansiSeqOther, end: j, sevenBit: true}
		}
		if next >= 0x30 && next <= 0x7e {
			return ansiSeq{kind: ansiSeqOther, end: i + 2, sevenBit: true}
		}
		return ansiSeq{kind: ansiSeqOther, end: i + 1, sevenBit: true}
	}

	if b < utf8.RuneSelf {
		return ansiSeq{}
	}

	var c1 byte
	var introLen int
	if b == 0xc2 && i+1 < len(s) && s[i+1] >= 0x80 && s[i+1] <= 0x9f {
		c1 = s[i+1]
		introLen = 2
	} else {
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 1 && b >= 0x80 && b <= 0x9f {
			c1 = b
			introLen = 1
		} else {
			return ansiSeq{}
		}
	}

	switch c1 {
	case 0x9b:
		return scanCSI(s, i+introLen, false)
	case 0x9d:
		return scanOSC(s, i+introLen, false)
	case 0x90, 0x98, 0x9e, 0x9f:
		return scanStringSeq(s, i+introLen, false)
	default:
		return ansiSeq{}
	}
}

func scanCSI(s string, pStart int, sevenBit bool) ansiSeq {
	j := pStart
	sgrParamsOnly := true
	for j < len(s) && s[j] >= 0x30 && s[j] <= 0x3f {
		if s[j] > ';' {
			sgrParamsOnly = false
		}
		j++
	}
	hasInterm := false
	for j < len(s) && s[j] >= 0x20 && s[j] <= 0x2f {
		hasInterm = true
		j++
	}
	if j < len(s) && s[j] >= 0x40 && s[j] <= 0x7e {
		if s[j] == 'm' && sgrParamsOnly && !hasInterm {
			return ansiSeq{
				kind:     ansiSeqSGR,
				end:      j + 1,
				pStart:   pStart,
				pEnd:     j,
				sevenBit: sevenBit,
			}
		}
		return ansiSeq{kind: ansiSeqOther, end: j + 1, sevenBit: sevenBit}
	}
	return ansiSeq{kind: ansiSeqOther, end: j, sevenBit: sevenBit}
}

func scanOSC(s string, pStart int, sevenBit bool) ansiSeq {
	j := pStart
	for j < len(s) {
		b := s[j]
		if b == 0x07 {
			return finishOSC(s, pStart, j, j+1, sevenBit)
		}
		if b == 0x1b {
			if j+1 < len(s) && s[j+1] == '\\' {
				return finishOSC(s, pStart, j, j+2, sevenBit)
			}
			return ansiSeq{kind: ansiSeqOther, end: j, sevenBit: sevenBit}
		}
		if b < utf8.RuneSelf {
			j++
			continue
		}
		r, size := utf8.DecodeRuneInString(s[j:])
		if r == 0x9c || (r == utf8.RuneError && size == 1 && b == 0x9c) {
			return finishOSC(s, pStart, j, j+size, sevenBit)
		}
		j += size
	}
	return ansiSeq{kind: ansiSeqOther, end: len(s), sevenBit: sevenBit}
}

func finishOSC(s string, pStart, pEnd, termEnd int, sevenBit bool) ansiSeq {
	payload := s[pStart:pEnd]
	if strings.HasPrefix(payload, "8;") {
		rest := payload[2:]
		if semi := strings.IndexByte(rest, ';'); semi >= 0 {
			return ansiSeq{
				kind:     ansiSeqOSC8,
				end:      termEnd,
				pStart:   pStart,
				pEnd:     pEnd,
				uriStart: pStart + 2 + semi + 1,
				uriEnd:   pEnd,
				sevenBit: sevenBit,
			}
		}
	}
	return ansiSeq{kind: ansiSeqOther, end: termEnd, sevenBit: sevenBit}
}

func scanStringSeq(s string, pStart int, sevenBit bool) ansiSeq {
	j := pStart
	for j < len(s) {
		b := s[j]
		if b == 0x1b {
			if j+1 < len(s) && s[j+1] == '\\' {
				return ansiSeq{kind: ansiSeqOther, end: j + 2, sevenBit: sevenBit}
			}
			return ansiSeq{kind: ansiSeqOther, end: j, sevenBit: sevenBit}
		}
		if b < utf8.RuneSelf {
			j++
			continue
		}
		r, size := utf8.DecodeRuneInString(s[j:])
		if r == 0x9c || (r == utf8.RuneError && size == 1 && b == 0x9c) {
			return ansiSeq{kind: ansiSeqOther, end: j + size, sevenBit: sevenBit}
		}
		j += size
	}
	return ansiSeq{kind: ansiSeqOther, end: len(s), sevenBit: sevenBit}
}

func parseSGRUint(s string) (int, bool) {
	if s == "" {
		return 0, true
	}
	v := 0
	for i := range len(s) {
		c := s[i]
		if c < '0' || c > '9' {
			return 0, false
		}
		if v < 1_000_000 {
			v = v*10 + int(c-'0')
		}
	}
	return v, true
}

func parseSGRByte(s string) (uint8, bool) {
	v, ok := parseSGRUint(s)
	if !ok {
		return 0, false
	}
	if v > 255 {
		v = 255
	}
	return uint8(v), true
}

func setExtendedColor(st *ansiState, target int, c Color) {
	switch target {
	case 38:
		st.fg = c
	case 48:
		st.bg = c
	case 58:
		st.ul = c
	}
}

func applyColonSGR(st *ansiState, tok string) {
	var parts [8]string
	n := 0
	rem := tok
	for n < len(parts) {
		idx := strings.IndexByte(rem, ':')
		if idx < 0 {
			parts[n] = rem
			n++
			break
		}
		parts[n] = rem[:idx]
		n++
		rem = rem[idx+1:]
	}
	code, ok := parseSGRUint(parts[0])
	if !ok {
		return
	}
	switch code {
	case 4:
		st.attrs &^= underlineAttrs
		sub := 1
		if n >= 2 {
			if v, ok := parseSGRUint(parts[1]); ok {
				sub = v
			} else {
				return
			}
		}
		switch sub {
		case 0:
		case 1, 2:
			st.attrs |= AttrUnderline
		case 3:
			st.attrs |= AttrCurlyUnderline
		case 4:
			st.attrs |= AttrDottedUnderline
		case 5:
			st.attrs |= AttrDashedUnderline
		}
	case 38, 48, 58:
		if n < 2 {
			return
		}
		mode, ok := parseSGRUint(parts[1])
		if !ok {
			return
		}
		switch mode {
		case 5:
			if n >= 3 {
				if idx, ok := parseSGRByte(parts[2]); ok {
					setExtendedColor(st, code, ANSI256(idx))
				}
			}
		case 2:
			switch {
			case n >= 6:
				r, okR := parseSGRByte(parts[3])
				g, okG := parseSGRByte(parts[4])
				b, okB := parseSGRByte(parts[5])
				if okR && okG && okB {
					setExtendedColor(st, code, RGB(r, g, b))
				}
			case n == 5:
				r, okR := parseSGRByte(parts[2])
				g, okG := parseSGRByte(parts[3])
				b, okB := parseSGRByte(parts[4])
				if okR && okG && okB {
					setExtendedColor(st, code, RGB(r, g, b))
				}
			}
		}
	}
}

func applySGR(st *ansiState, params string) {
	if params == "" {
		st.fg, st.bg, st.ul, st.attrs = NoColor, NoColor, NoColor, AttrNone
		return
	}
	pos := 0
	done := false
	nextTok := func() (string, bool) {
		if done {
			return "", false
		}
		semi := strings.IndexByte(params[pos:], ';')
		if semi < 0 {
			tok := params[pos:]
			done = true
			return tok, true
		}
		tok := params[pos : pos+semi]
		pos += semi + 1
		return tok, true
	}

	for {
		tok, ok := nextTok()
		if !ok {
			break
		}
		if strings.IndexByte(tok, ':') >= 0 {
			applyColonSGR(st, tok)
			continue
		}
		n, ok := parseSGRUint(tok)
		if !ok {
			continue
		}
		switch {
		case n == 0:
			st.fg, st.bg, st.ul, st.attrs = NoColor, NoColor, NoColor, AttrNone
		case n == 1:
			st.attrs |= AttrBold
		case n == 2:
			st.attrs |= AttrDim
		case n == 3:
			st.attrs |= AttrItalic
		case n == 4:
			st.attrs = (st.attrs &^ underlineAttrs) | AttrUnderline
		case n == 5 || n == 6:
			st.attrs |= AttrBlink
		case n == 7:
			st.attrs |= AttrReverse
		case n == 9:
			st.attrs |= AttrStrikethrough
		case n == 22:
			st.attrs &^= AttrBold | AttrDim
		case n == 23:
			st.attrs &^= AttrItalic
		case n == 24:
			st.attrs &^= underlineAttrs
		case n == 25:
			st.attrs &^= AttrBlink
		case n == 27:
			st.attrs &^= AttrReverse
		case n == 29:
			st.attrs &^= AttrStrikethrough
		case n == 39:
			st.fg = NoColor
		case n == 49:
			st.bg = NoColor
		case n == 59:
			st.ul = NoColor
		case n >= 30 && n <= 37:
			st.fg = ANSI16(uint8(n - 30))
		case n >= 90 && n <= 97:
			st.fg = ANSI16(uint8(n - 90 + 8))
		case n >= 40 && n <= 47:
			st.bg = ANSI16(uint8(n - 40))
		case n >= 100 && n <= 107:
			st.bg = ANSI16(uint8(n - 100 + 8))
		case n == 38 || n == 48 || n == 58:
			modeTok, ok := nextTok()
			if !ok {
				break
			}
			mode, ok := parseSGRUint(modeTok)
			if !ok {
				continue
			}
			switch mode {
			case 5:
				idxTok, ok := nextTok()
				if !ok {
					break
				}
				if idx, ok := parseSGRByte(idxTok); ok {
					setExtendedColor(st, n, ANSI256(idx))
				}
			case 2:
				rt, ok1 := nextTok()
				gt, ok2 := nextTok()
				bt, ok3 := nextTok()
				if !ok1 || !ok2 || !ok3 {
					break
				}
				r, okR := parseSGRByte(rt)
				g, okG := parseSGRByte(gt)
				b, okB := parseSGRByte(bt)
				if okR && okG && okB {
					setExtendedColor(st, n, RGB(r, g, b))
				}
			}
		}
	}
}

func isCleanPlainText(s string, keepNewline bool) bool {
	for i := 0; i < len(s); {
		b := s[i]
		if b < utf8.RuneSelf {
			if b == '\t' || (keepNewline && b == '\n') || (b >= 0x20 && b < 0x7f) {
				i++
				continue
			}
			return false
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if (r == utf8.RuneError && size == 1) || (r >= 0x80 && r <= 0x9f) {
			return false
		}
		i += size
	}
	return true
}

// ParseANSI parses an ANSI-styled string containing SGR escape sequences and OSC 8 hyperlinks
// into Matrix [Span] runs in a single pass. Non-styling CSI/OSC/DCS/APC/SOS/PM/ESC sequences
// and C0/C1 control characters (other than '\n' and '\t') are safely dropped.
func ParseANSI(s string) []Span {
	if s == "" {
		return nil
	}
	if isCleanPlainText(s, true) {
		return []Span{{Text: s}}
	}

	var spans []Span
	var buf strings.Builder
	var cur, spanSt ansiState

	flush := func() {
		if buf.Len() == 0 {
			return
		}
		spans = append(spans, Span{Text: buf.String(), Style: spanSt.toStyle()})
		buf.Reset()
	}

	for i := 0; i < len(s); {
		if seq := scanANSISeq(s, i); seq.kind != ansiSeqNone {
			switch seq.kind {
			case ansiSeqSGR:
				applySGR(&cur, s[seq.pStart:seq.pEnd])
			case ansiSeqOSC8:
				cur.link = s[seq.uriStart:seq.uriEnd]
			}
			i = seq.end
			continue
		}

		b := s[i]
		if b < utf8.RuneSelf {
			if b != '\n' && b != '\t' && (b < 0x20 || b == 0x7f) {
				i++
				continue
			}
			if buf.Len() == 0 {
				spanSt = cur
			} else if cur != spanSt {
				flush()
				spanSt = cur
			}
			buf.WriteByte(b)
			i++
			continue
		}

		r, size := utf8.DecodeRuneInString(s[i:])
		if (r >= 0x80 && r <= 0x9f) || (r == utf8.RuneError && size == 1 && b >= 0x80 && b <= 0x9f) {
			i += size
			continue
		}
		if buf.Len() == 0 {
			spanSt = cur
		} else if cur != spanSt {
			flush()
			spanSt = cur
		}
		buf.WriteString(s[i : i+size])
		i += size
	}
	flush()
	return spans
}

// StripANSI removes all ANSI escape sequences (CSI, OSC, DCS, APC, SOS, PM, and 2-byte/nF ESC)
// from s, returning s directly with zero allocations when no ESC or C1 introducer is present.
func StripANSI(s string) string {
	if !hasESCOrC1(s) {
		return s
	}
	var sb strings.Builder
	sb.Grow(len(s))
	textStart := 0
	for i := 0; i < len(s); {
		if seq := scanANSISeq(s, i); seq.kind != ansiSeqNone {
			if i > textStart {
				sb.WriteString(s[textStart:i])
			}
			i = seq.end
			textStart = i
			continue
		}
		if s[i] < utf8.RuneSelf {
			i++
		} else {
			_, size := utf8.DecodeRuneInString(s[i:])
			i += size
		}
	}
	if textStart < len(s) {
		sb.WriteString(s[textStart:])
	}
	return sb.String()
}

// ANSIStringWidth computes the visible terminal display width of s, ignoring ANSI escape sequences.
func ANSIStringWidth(s string) int {
	if !hasESCOrC1(s) {
		return StringWidth(s)
	}
	return StringWidth(StripANSI(s))
}

func scanANSIState(s string, st *ansiState) {
	for i := 0; i < len(s); {
		if seq := scanANSISeq(s, i); seq.kind != ansiSeqNone {
			switch seq.kind {
			case ansiSeqSGR:
				applySGR(st, s[seq.pStart:seq.pEnd])
			case ansiSeqOSC8:
				st.link = s[seq.uriStart:seq.uriEnd]
			}
			i = seq.end
			continue
		}
		if s[i] < utf8.RuneSelf {
			i++
		} else {
			_, size := utf8.DecodeRuneInString(s[i:])
			i += size
		}
	}
}

// ANSITruncate truncates an ANSI-styled string to at most maxW visible columns, appending
// ellipsis if truncated while preserving active SGR and OSC 8 sequences and closing any open
// styling or hyperlink cleanly.
func ANSITruncate(s string, maxW int, ellipsis string) string {
	if maxW <= 0 {
		return ""
	}
	if !hasESCOrC1(s) {
		return Truncate(s, maxW, ellipsis)
	}
	if ANSIStringWidth(s) <= maxW {
		return s
	}

	ellW := ANSIStringWidth(ellipsis)
	if ellW >= maxW {
		ellipsis = ""
		ellW = 0
	}
	budget := maxW - ellW

	var out strings.Builder
	out.Grow(len(s) + len(ellipsis) + 16)
	var pendingEsc strings.Builder
	var pendingSt, emittedSt ansiState
	col := 0
	truncated := false

	for i := 0; i < len(s) && !truncated; {
		if seq := scanANSISeq(s, i); seq.kind != ansiSeqNone {
			switch seq.kind {
			case ansiSeqSGR:
				applySGR(&pendingSt, s[seq.pStart:seq.pEnd])
				pendingEsc.WriteString(s[i:seq.end])
			case ansiSeqOSC8:
				pendingSt.link = s[seq.uriStart:seq.uriEnd]
				pendingEsc.WriteString(s[i:seq.end])
			}
			i = seq.end
			continue
		}

		// Collect contiguous plain text chunk until next escape sequence.
		textStart := i
		for i < len(s) {
			if scanANSISeq(s, i).kind != ansiSeqNone {
				break
			}
			if s[i] < utf8.RuneSelf {
				i++
			} else {
				_, size := utf8.DecodeRuneInString(s[i:])
				i += size
			}
		}

		gr := uniseg.NewGraphemes(s[textStart:i])
		for gr.Next() {
			w := gr.Width()
			if col+w > budget {
				truncated = true
				break
			}
			if pendingEsc.Len() > 0 {
				out.WriteString(pendingEsc.String())
				pendingEsc.Reset()
				emittedSt = pendingSt
			}
			out.WriteString(gr.Str())
			col += w
		}
	}

	if ellipsis != "" {
		out.WriteString(ellipsis)
		scanANSIState(ellipsis, &emittedSt)
	}
	if emittedSt.link != "" {
		out.WriteString("\x1b]8;;\x1b\\")
	}
	if emittedSt.hasSGR() {
		out.WriteString("\x1b[0m")
	}
	return out.String()
}

// ANSIWrap wraps or truncates an ANSI-styled string into display lines fitting maxW columns
// using Matrix's wrap rules while preserving active SGR styling and OSC 8 hyperlinks across
// line breaks and closing open sequences cleanly at the end of every line.
func ANSIWrap(s string, maxW int, mode TextWrap) []string {
	if maxW <= 0 {
		return nil
	}
	if !hasESCOrC1(s) {
		return WrapText(s, maxW, mode)
	}
	spans := ParseANSI(s)
	if len(spans) == 0 {
		return []string{""}
	}
	lines := wrapStyledSpansOpts(spans, Style{}, maxW, mode, false)
	out := make([]string, len(lines))
	for i, ln := range lines {
		out[i] = renderSpansANSI(ln.spans)
	}
	return out
}

func renderSpansANSI(spans []Span) string {
	if len(spans) == 0 {
		return ""
	}
	var buf []byte
	var cur ansiState
	for _, sp := range spans {
		if sp.Text == "" {
			continue
		}
		target := ansiState{
			fg:    sp.Style.FG,
			bg:    sp.Style.BG,
			ul:    sp.Style.UnderlineColor,
			attrs: sp.Style.Attrs,
			link:  sp.Style.LinkURL,
		}
		buf = appendANSITransition(buf, cur, target)
		cur = target
		buf = append(buf, sp.Text...)
	}
	if cur.link != "" {
		buf = append(buf, "\x1b]8;;\x1b\\"...)
	}
	if cur.hasSGR() {
		buf = append(buf, "\x1b[0m"...)
	}
	return string(buf)
}

func appendANSITransition(buf []byte, cur, target ansiState) []byte {
	if cur.link != target.link {
		if target.link == "" {
			buf = append(buf, "\x1b]8;;\x1b\\"...)
		} else {
			buf = append(buf, "\x1b]8;;"...)
			buf = append(buf, target.link...)
			buf = append(buf, "\x1b\\"...)
		}
	}
	if cur.fg == target.fg && cur.bg == target.bg && cur.ul == target.ul && cur.attrs == target.attrs {
		return buf
	}
	if !target.hasSGR() {
		return append(buf, "\x1b[0m"...)
	}

	start := len(buf)
	buf = append(buf, '\x1b', '[')

	needReset := (cur.attrs&^target.attrs) != 0 ||
		(cur.fg.IsSet() && !target.fg.IsSet()) ||
		(cur.bg.IsSet() && !target.bg.IsSet()) ||
		(cur.ul.IsSet() && !target.ul.IsSet())

	if needReset {
		buf = append(buf, '0')
		cur = ansiState{}
	}

	if added := target.attrs &^ cur.attrs; added != 0 {
		if added.Has(AttrBold) {
			buf = appendSGRToken(buf, start, "1")
		}
		if added.Has(AttrDim) {
			buf = appendSGRToken(buf, start, "2")
		}
		if added.Has(AttrItalic) {
			buf = appendSGRToken(buf, start, "3")
		}
		if added.Has(AttrUnderline) {
			buf = appendSGRToken(buf, start, "4")
		}
		if added.Has(AttrCurlyUnderline) {
			buf = appendSGRToken(buf, start, "4:3")
		}
		if added.Has(AttrDottedUnderline) {
			buf = appendSGRToken(buf, start, "4:4")
		}
		if added.Has(AttrDashedUnderline) {
			buf = appendSGRToken(buf, start, "4:5")
		}
		if added.Has(AttrBlink) {
			buf = appendSGRToken(buf, start, "5")
		}
		if added.Has(AttrReverse) {
			buf = appendSGRToken(buf, start, "7")
		}
		if added.Has(AttrStrikethrough) {
			buf = appendSGRToken(buf, start, "9")
		}
	}

	if target.fg != cur.fg && target.fg.IsSet() {
		buf = appendSGRColorToken(buf, start, target.fg, 0)
	}
	if target.bg != cur.bg && target.bg.IsSet() {
		buf = appendSGRColorToken(buf, start, target.bg, 1)
	}
	if target.ul != cur.ul && target.ul.IsSet() {
		buf = appendSGRColorToken(buf, start, target.ul, 2)
	}

	if len(buf) == start+2 {
		return buf[:start]
	}
	return append(buf, 'm')
}

func appendSGRToken(buf []byte, start int, tok string) []byte {
	if len(buf) > start+2 {
		buf = append(buf, ';')
	}
	return append(buf, tok...)
}

// targetKind: 0 = FG, 1 = BG, 2 = UnderlineColor.
func appendSGRColorToken(buf []byte, start int, c Color, targetKind int) []byte {
	if len(buf) > start+2 {
		buf = append(buf, ';')
	}
	switch c.kind {
	case colorANSI16:
		idx := uint64(c.Index & 0x0F)
		switch targetKind {
		case 0:
			if idx < 8 {
				return strconv.AppendUint(buf, 30+idx, 10)
			}
			return strconv.AppendUint(buf, 90+idx-8, 10)
		case 1:
			if idx < 8 {
				return strconv.AppendUint(buf, 40+idx, 10)
			}
			return strconv.AppendUint(buf, 100+idx-8, 10)
		default:
			buf = append(buf, "58;5;"...)
			return strconv.AppendUint(buf, idx, 10)
		}
	case colorANSI256:
		switch targetKind {
		case 0:
			buf = append(buf, "38;5;"...)
		case 1:
			buf = append(buf, "48;5;"...)
		default:
			buf = append(buf, "58;5;"...)
		}
		return strconv.AppendUint(buf, uint64(c.Index), 10)
	default:
		r, g, b := c.ResolveRGB()
		switch targetKind {
		case 0:
			buf = append(buf, "38;2;"...)
			buf = strconv.AppendUint(buf, uint64(r), 10)
			buf = append(buf, ';')
			buf = strconv.AppendUint(buf, uint64(g), 10)
			buf = append(buf, ';')
			return strconv.AppendUint(buf, uint64(b), 10)
		case 1:
			buf = append(buf, "48;2;"...)
			buf = strconv.AppendUint(buf, uint64(r), 10)
			buf = append(buf, ';')
			buf = strconv.AppendUint(buf, uint64(g), 10)
			buf = append(buf, ';')
			return strconv.AppendUint(buf, uint64(b), 10)
		default:
			buf = append(buf, "58:2::"...)
			buf = strconv.AppendUint(buf, uint64(r), 10)
			buf = append(buf, ':')
			buf = strconv.AppendUint(buf, uint64(g), 10)
			buf = append(buf, ':')
			return strconv.AppendUint(buf, uint64(b), 10)
		}
	}
}

func isSafeSGRParams(params []byte) bool {
	for _, c := range params {
		if !((c >= '0' && c <= '9') || c == ';' || c == ':') {
			return false
		}
	}
	return true
}

func isSafeOSC8Payload(s string) bool {
	for i := 0; i < len(s); {
		b := s[i]
		if b < utf8.RuneSelf {
			if b < 0x20 || b == 0x7f {
				return false
			}
			i++
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if (r == utf8.RuneError && size == 1) || (r >= 0x80 && r <= 0x9f) {
			return false
		}
		i += size
	}
	return true
}

// SanitizeANSI keeps only safe 7-bit SGR (\x1b[...m) and OSC 8 (\x1b]8;...) sequences along
// with valid UTF-8 printable text and '\t', stripping cursor moves, screen erases, mode toggles,
// non-styling escape sequences, and raw C0/C1 controls. Any unclosed OSC 8 hyperlink is closed
// and no dangling ESC remains.
func SanitizeANSI(s string) string {
	return sanitizeANSI(s, true)
}

func sanitizeANSI(s string, keepSafe bool) string {
	if isCleanPlainText(s, false) {
		return s
	}

	var sb strings.Builder
	sb.Grow(len(s))
	osc8Open := false

	for i := 0; i < len(s); {
		if seq := scanANSISeq(s, i); seq.kind != ansiSeqNone {
			if keepSafe {
				switch seq.kind {
				case ansiSeqSGR:
					if seq.sevenBit {
						sb.WriteString(s[i:seq.end])
					}
				case ansiSeqOSC8:
					if seq.sevenBit && isSafeOSC8Payload(s[seq.pStart:seq.pEnd]) {
						sb.WriteString(s[i:seq.end])
						osc8Open = seq.uriEnd > seq.uriStart
					}
				}
			}
			i = seq.end
			continue
		}

		b := s[i]
		if b < utf8.RuneSelf {
			if b == '\t' || (b >= 0x20 && b < 0x7f) {
				sb.WriteByte(b)
			}
			i++
			continue
		}

		r, size := utf8.DecodeRuneInString(s[i:])
		if (r == utf8.RuneError && size == 1) || (r >= 0x80 && r <= 0x9f) {
			i += size
			continue
		}
		sb.WriteString(s[i : i+size])
		i += size
	}

	if osc8Open {
		sb.WriteString("\x1b]8;;\x1b\\")
	}
	return sb.String()
}
