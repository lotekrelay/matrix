package matrix

import (
	"strings"
	"unicode/utf8"

	"github.com/rivo/uniseg"
)

// NotifyUrgency hints the importance level of a terminal desktop [Notification].
type NotifyUrgency uint8

// NotifyUrgency constants specify importance hints for [Notification].
const (
	NotifyNormal NotifyUrgency = iota
	NotifyLow
	NotifyCritical
)

// Notification describes a terminal desktop notification emitted via [Root.Notify] or [AppHandle.Notify].
type Notification struct {
	Title             string        // Short notification heading.
	Body              string        // Primary notification message.
	Urgency           NotifyUrgency // Importance hint for supporting terminals.
	OnlyWhenUnfocused bool          // Suppress the notification while the terminal window has OS focus.
}

// ParseANSI parses an ANSI-styled string containing SGR escape sequences and OSC 8 hyperlinks
// into [Span] runs in a single pass. It drops non-styling CSI, OSC, DCS, APC, SOS, PM, and ESC
// sequences and C0/C1 control characters other than '\n' and '\t'.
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
				if uri, ok := sanitizeOSC8URI(s[seq.uriStart:seq.uriEnd]); ok {
					cur.link = uri
				}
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

		if _, size, ok := decodeC1(s, i); ok {
			i += size
			continue
		}
		_, size := utf8.DecodeRuneInString(s[i:])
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

// decodeC1 decodes a UTF-8 encoded C1 control (U+0080..U+009F) or raw 8-bit C1 byte (0x80..0x9F)
// at s[i].
func decodeC1(s string, i int) (c1 byte, size int, ok bool) {
	b := s[i]
	if b < utf8.RuneSelf {
		return 0, 0, false
	}
	if b == 0xc2 && i+1 < len(s) && s[i+1] >= 0x80 && s[i+1] <= 0x9f {
		return s[i+1], 2, true
	}
	if b >= 0x80 && b <= 0x9f {
		return b, 1, true
	}
	return 0, 0, false
}

// sanitizeOSC8URI rejects any URI or OSC 8 parameter fragment containing C0 (0x00..0x1f),
// DEL (0x7f), C1 (0x80..0x9f) control bytes/runes, or invalid UTF-8 bytes.
func sanitizeOSC8URI(uri string) (string, bool) {
	for i := 0; i < len(uri); {
		b := uri[i]
		if b < utf8.RuneSelf {
			if b <= 0x1f || b == 0x7f {
				return "", false
			}
			i++
			continue
		}
		if _, _, ok := decodeC1(uri, i); ok {
			return "", false
		}
		r, size := utf8.DecodeRuneInString(uri[i:])
		if r == utf8.RuneError && size == 1 {
			return "", false
		}
		i += size
	}
	return uri, true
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
		if _, _, ok := decodeC1(s, i); ok {
			return true
		}
		_, size := utf8.DecodeRuneInString(s[i:])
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

	c1, introLen, ok := decodeC1(s, i)
	if !ok {
		return ansiSeq{}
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
		if c1, size, ok := decodeC1(s, j); ok {
			if c1 == 0x9c {
				return finishOSC(s, pStart, j, j+size, false)
			}
			sevenBit = false
			j += size
			continue
		}
		_, size := utf8.DecodeRuneInString(s[j:])
		j += size
	}
	return ansiSeq{kind: ansiSeqOther, end: len(s), sevenBit: sevenBit}
}

func finishOSC(s string, pStart, pEnd, termEnd int, sevenBit bool) ansiSeq {
	payload := s[pStart:pEnd]
	if strings.HasPrefix(payload, "8;") {
		rest := payload[2:]
		if semi := strings.IndexByte(rest, ';'); semi >= 0 {
			uriStart := pStart + 2 + semi + 1
			if _, ok := sanitizeOSC8URI(rest[:semi]); ok {
				if _, ok := sanitizeOSC8URI(s[uriStart:pEnd]); ok {
					return ansiSeq{
						kind:     ansiSeqOSC8,
						end:      termEnd,
						pStart:   pStart,
						pEnd:     pEnd,
						uriStart: uriStart,
						uriEnd:   pEnd,
						sevenBit: sevenBit,
					}
				}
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
		if c1, size, ok := decodeC1(s, j); ok {
			if c1 == 0x9c {
				return ansiSeq{kind: ansiSeqOther, end: j + size, sevenBit: false}
			}
			sevenBit = false
			j += size
			continue
		}
		_, size := utf8.DecodeRuneInString(s[j:])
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

type sgrScanner struct {
	params string
	pos    int
	done   bool
}

func (sc *sgrScanner) next() (string, bool) {
	if sc.done {
		return "", false
	}
	if semi := strings.IndexByte(sc.params[sc.pos:], ';'); semi >= 0 {
		tok := sc.params[sc.pos : sc.pos+semi]
		sc.pos += semi + 1
		return tok, true
	}
	tok := sc.params[sc.pos:]
	sc.done = true
	return tok, true
}

func splitColonSGR(tok string, dst *[8]string) int {
	n := 0
	rem := tok
	for n < len(dst) {
		idx := strings.IndexByte(rem, ':')
		if idx < 0 {
			dst[n] = rem
			n++
			break
		}
		dst[n] = rem[:idx]
		n++
		rem = rem[idx+1:]
	}
	return n
}

func parseSGRColonColor(args []string) (Color, bool) {
	if len(args) == 0 {
		return NoColor, false
	}
	mode, ok := parseSGRUint(args[0])
	if !ok {
		return NoColor, false
	}
	switch mode {
	case 5:
		if len(args) >= 2 {
			if idx, ok := parseSGRByte(args[1]); ok {
				return ANSI256(idx), true
			}
		}
	case 2:
		switch {
		case len(args) >= 5:
			// 2:<colorspace>:r:g:b[:...]
			r, okR := parseSGRByte(args[2])
			g, okG := parseSGRByte(args[3])
			b, okB := parseSGRByte(args[4])
			if okR && okG && okB {
				return RGB(r, g, b), true
			}
		case len(args) == 4:
			// 2:r:g:b
			r, okR := parseSGRByte(args[1])
			g, okG := parseSGRByte(args[2])
			b, okB := parseSGRByte(args[3])
			if okR && okG && okB {
				return RGB(r, g, b), true
			}
		}
	}
	return NoColor, false
}

func parseSGRSemiColor(sc *sgrScanner) (Color, bool) {
	modeTok, ok := sc.next()
	if !ok {
		return NoColor, false
	}
	mode, ok := parseSGRUint(modeTok)
	if !ok {
		return NoColor, false
	}
	switch mode {
	case 5:
		idxTok, ok := sc.next()
		if !ok {
			return NoColor, false
		}
		if idx, ok := parseSGRByte(idxTok); ok {
			return ANSI256(idx), true
		}
	case 2:
		rt, ok1 := sc.next()
		gt, ok2 := sc.next()
		bt, ok3 := sc.next()
		if !ok1 || !ok2 || !ok3 {
			return NoColor, false
		}
		r, okR := parseSGRByte(rt)
		g, okG := parseSGRByte(gt)
		b, okB := parseSGRByte(bt)
		if okR && okG && okB {
			return RGB(r, g, b), true
		}
	}
	return NoColor, false
}

type sgrResets struct {
	fg, bg, ul bool
	attrs      TextAttr
}

func applyColonSGR(st *ansiState, tok string, cleared *sgrResets) {
	var parts [8]string
	n := splitColonSGR(tok, &parts)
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
			if cleared != nil {
				cleared.attrs |= underlineAttrs
			}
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
		if c, ok := parseSGRColonColor(parts[1:n]); ok {
			setExtendedColor(st, code, c)
		}
	}
}

func applySGR(st *ansiState, params string) {
	applySGRTracked(st, params, nil)
}

func applySGRTracked(st *ansiState, params string, cleared *sgrResets) {
	if params == "" {
		st.fg, st.bg, st.ul, st.attrs = NoColor, NoColor, NoColor, AttrNone
		if cleared != nil {
			cleared.fg, cleared.bg, cleared.ul = true, true, true
			cleared.attrs = ^TextAttr(0)
		}
		return
	}
	sc := sgrScanner{params: params}
	for {
		tok, ok := sc.next()
		if !ok {
			break
		}
		if strings.IndexByte(tok, ':') >= 0 {
			applyColonSGR(st, tok, cleared)
			continue
		}
		n, ok := parseSGRUint(tok)
		if !ok {
			continue
		}
		switch {
		case n == 0:
			st.fg, st.bg, st.ul, st.attrs = NoColor, NoColor, NoColor, AttrNone
			if cleared != nil {
				cleared.fg, cleared.bg, cleared.ul = true, true, true
				cleared.attrs = ^TextAttr(0)
			}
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
			if cleared != nil {
				cleared.attrs |= AttrBold | AttrDim
			}
		case n == 23:
			st.attrs &^= AttrItalic
			if cleared != nil {
				cleared.attrs |= AttrItalic
			}
		case n == 24:
			st.attrs &^= underlineAttrs
			if cleared != nil {
				cleared.attrs |= underlineAttrs
			}
		case n == 25:
			st.attrs &^= AttrBlink
			if cleared != nil {
				cleared.attrs |= AttrBlink
			}
		case n == 27:
			st.attrs &^= AttrReverse
			if cleared != nil {
				cleared.attrs |= AttrReverse
			}
		case n == 29:
			st.attrs &^= AttrStrikethrough
			if cleared != nil {
				cleared.attrs |= AttrStrikethrough
			}
		case n == 39:
			st.fg = NoColor
			if cleared != nil {
				cleared.fg = true
			}
		case n == 49:
			st.bg = NoColor
			if cleared != nil {
				cleared.bg = true
			}
		case n == 59:
			st.ul = NoColor
			if cleared != nil {
				cleared.ul = true
			}
		case n >= 30 && n <= 37:
			st.fg = ANSI16(uint8(n - 30))
		case n >= 90 && n <= 97:
			st.fg = ANSI16(uint8(n - 90 + 8))
		case n >= 40 && n <= 47:
			st.bg = ANSI16(uint8(n - 40))
		case n >= 100 && n <= 107:
			st.bg = ANSI16(uint8(n - 100 + 8))
		case n == 38 || n == 48 || n == 58:
			if c, ok := parseSGRSemiColor(&sc); ok {
				setExtendedColor(st, n, c)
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
		if _, _, ok := decodeC1(s, i); ok {
			return false
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 1 {
			return false
		}
		i += size
	}
	return true
}

func scanANSIState(s string, st *ansiState) {
	for i := 0; i < len(s); {
		if seq := scanANSISeq(s, i); seq.kind != ansiSeqNone {
			switch seq.kind {
			case ansiSeqSGR:
				applySGR(st, s[seq.pStart:seq.pEnd])
			case ansiSeqOSC8:
				if uri, ok := sanitizeOSC8URI(s[seq.uriStart:seq.uriEnd]); ok {
					st.link = uri
				}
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

func ansiTruncate(s string, maxW int, ellipsis string) string {
	if maxW <= 0 {
		return ""
	}
	if StringWidth(s) <= maxW {
		return s
	}

	ellW := StringWidth(ellipsis)
	if ellW >= maxW {
		ellipsis = ""
		ellW = 0
	}
	budget := maxW - ellW

	var out strings.Builder
	out.Grow(len(s) + len(ellipsis) + 16)
	var pendingEsc strings.Builder
	var pendingSt, emittedSt ansiState
	var pendingCleared sgrResets
	pendingClearedLink := false
	col := 0
	truncated := false

	for i := 0; i < len(s) && !truncated; {
		if seq := scanANSISeq(s, i); seq.kind != ansiSeqNone {
			switch seq.kind {
			case ansiSeqSGR:
				applySGRTracked(&pendingSt, s[seq.pStart:seq.pEnd], &pendingCleared)
				if seq.sevenBit {
					pendingEsc.WriteString(s[i:seq.end])
				} else {
					pendingEsc.WriteString("\x1b[")
					pendingEsc.WriteString(s[seq.pStart:seq.pEnd])
					pendingEsc.WriteByte('m')
				}
			case ansiSeqOSC8:
				if uri, ok := sanitizeOSC8URI(s[seq.uriStart:seq.uriEnd]); ok {
					if uri == "" || uri != emittedSt.link {
						pendingClearedLink = true
					}
					pendingSt.link = uri
					if seq.sevenBit {
						pendingEsc.WriteString(s[i:seq.end])
					} else {
						pendingEsc.WriteString("\x1b]8;;")
						pendingEsc.WriteString(uri)
						pendingEsc.WriteString("\x1b\\")
					}
				}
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
			if w == 0 {
				if col >= budget {
					continue
				}
				if pendingEsc.Len() > 0 {
					pendingEsc.WriteString(gr.Str())
				} else {
					out.WriteString(gr.Str())
				}
				continue
			}
			if col+w > budget {
				truncated = true
				break
			}
			if pendingEsc.Len() > 0 {
				out.WriteString(pendingEsc.String())
				pendingEsc.Reset()
				emittedSt = pendingSt
				pendingCleared = sgrResets{}
				pendingClearedLink = false
			}
			out.WriteString(gr.Str())
			col += w
		}
	}

	if ellipsis != "" {
		// Reconcile emitted state against any pending resets/link-closes before writing ellipsis
		// so styles or hyperlinks already closed before the cut point never bleed onto ellipsis,
		// while still dropping unused new styles introduced only for discarded text.
		if emittedSt.link != "" && (pendingClearedLink || pendingSt.link != emittedSt.link) {
			out.WriteString("\x1b]8;;\x1b\\")
			emittedSt.link = ""
		}
		if emittedSt.hasSGR() {
			kept := ansiState{
				attrs: emittedSt.attrs & pendingSt.attrs &^ pendingCleared.attrs,
			}
			if pendingSt.fg.IsSet() && !pendingCleared.fg {
				kept.fg = emittedSt.fg
			}
			if pendingSt.bg.IsSet() && !pendingCleared.bg {
				kept.bg = emittedSt.bg
			}
			if pendingSt.ul.IsSet() && !pendingCleared.ul {
				kept.ul = emittedSt.ul
			}
			if kept.fg != emittedSt.fg || kept.bg != emittedSt.bg || kept.ul != emittedSt.ul || kept.attrs != emittedSt.attrs {
				if !kept.hasSGR() {
					out.WriteString(seqResetSGR)
				} else {
					dr := diffRenderer{Profile: ProfileTrueColor}
					out.Write(dr.appendSGRDiff(nil, true, emittedSt.attrs, emittedSt.fg, emittedSt.bg, emittedSt.ul, kept.attrs, kept.fg, kept.bg, kept.ul))
				}
				emittedSt.fg, emittedSt.bg, emittedSt.ul, emittedSt.attrs = kept.fg, kept.bg, kept.ul, kept.attrs
			}
		}
		out.WriteString(ellipsis)
		scanANSIState(ellipsis, &emittedSt)
	}
	if emittedSt.link != "" {
		out.WriteString("\x1b]8;;\x1b\\")
	}
	if emittedSt.hasSGR() {
		out.WriteString(seqResetSGR)
	}
	return out.String()
}

func ansiWrap(s string, maxW int, mode TextWrap) []string {
	if maxW <= 0 {
		return nil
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
	dr := diffRenderer{Profile: ProfileTrueColor}
	var buf []byte
	var cur ansiState
	for _, sp := range spans {
		if sp.Text == "" {
			continue
		}
		link := ""
		if sp.Style.LinkURL != "" {
			if safe, ok := sanitizeOSC8URI(sp.Style.LinkURL); ok {
				link = safe
			}
		}
		target := ansiState{
			fg:    sp.Style.FG,
			bg:    sp.Style.BG,
			ul:    sp.Style.UnderlineColor,
			attrs: sp.Style.Attrs,
			link:  link,
		}
		if cur.link != target.link {
			if target.link == "" {
				buf = append(buf, "\x1b]8;;\x1b\\"...)
			} else {
				buf = append(buf, "\x1b]8;;"...)
				buf = append(buf, target.link...)
				buf = append(buf, "\x1b\\"...)
			}
		}
		if cur.fg != target.fg || cur.bg != target.bg || cur.ul != target.ul || cur.attrs != target.attrs {
			if !target.hasSGR() {
				buf = append(buf, seqResetSGR...)
			} else {
				buf = dr.appendSGRDiff(buf, true, cur.attrs, cur.fg, cur.bg, cur.ul, target.attrs, target.fg, target.bg, target.ul)
			}
		}
		cur = target
		buf = append(buf, sp.Text...)
	}
	if cur.link != "" {
		buf = append(buf, "\x1b]8;;\x1b\\"...)
	}
	if cur.hasSGR() {
		buf = append(buf, seqResetSGR...)
	}
	return string(buf)
}

func sanitizePlain(s string) string {
	if isCleanPlainText(s, false) {
		return s
	}

	var sb strings.Builder
	sb.Grow(len(s))
	for i := 0; i < len(s); {
		if seq := scanANSISeq(s, i); seq.kind != ansiSeqNone {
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

		if _, size, ok := decodeC1(s, i); ok {
			i += size
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 1 {
			i++
			continue
		}
		sb.WriteString(s[i : i+size])
		i += size
	}
	return sb.String()
}

func sanitizeNotificationText(s string, stripSemicolon bool) string {
	var sb strings.Builder
	sb.Grow(len(s))
	for i := 0; i < len(s); {
		if seq := scanANSISeq(s, i); seq.kind != ansiSeqNone {
			i = seq.end
			continue
		}
		b := s[i]
		if b < utf8.RuneSelf {
			switch {
			case b == '\n' || b == '\t':
				sb.WriteByte(' ')
			case b < 0x20 || b == 0x7f:
			case stripSemicolon && b == ';':
			default:
				sb.WriteByte(b)
			}
			i++
			continue
		}
		if _, size, ok := decodeC1(s, i); ok {
			i += size
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 1 {
			i++
			continue
		}
		sb.WriteString(s[i : i+size])
		i += size
	}
	return sb.String()
}

type notifyProtocol uint8

const (
	notifyOSC9 notifyProtocol = iota
	notifyOSC99
	notifyOSC777
)

func selectNotificationProtocol(caps Capabilities) notifyProtocol {
	name := strings.ToLower(caps.TerminalName)
	switch {
	case strings.Contains(name, "kitty"):
		return notifyOSC99
	case containsAny(name, "rxvt", "wezterm", "ghostty", "foot", "vte"):
		return notifyOSC777
	case name != "":
		return notifyOSC9
	case caps.KittyGraphics && !caps.ITerm2Graphics:
		return notifyOSC99
	default:
		return notifyOSC9
	}
}

func encodeNotification(n Notification, caps Capabilities) string {
	if caps.ColorProfile == ProfilePlain {
		return ""
	}
	proto := selectNotificationProtocol(caps)
	stripSemi := proto != notifyOSC99
	title := sanitizeNotificationText(n.Title, stripSemi)
	body := sanitizeNotificationText(n.Body, stripSemi)
	if title == "" && body == "" {
		return ""
	}
	switch proto {
	case notifyOSC99:
		u := "1"
		switch n.Urgency {
		case NotifyLow:
			u = "0"
		case NotifyCritical:
			u = "2"
		}
		if body == "" {
			return "\x1b]99;i=1:d=1:u=" + u + ";" + title + "\x1b\\"
		}
		if title == "" {
			return "\x1b]99;i=1:d=1:u=" + u + ":p=body;" + body + "\x1b\\"
		}
		return "\x1b]99;i=1:d=0:u=" + u + ";" + title + "\x1b\\\x1b]99;i=1:d=1:p=body;" + body + "\x1b\\"
	case notifyOSC777:
		return "\x1b]777;notify;" + title + ";" + body + "\x1b\\"
	default:
		if title != "" && body != "" {
			return "\x1b]9;" + title + ": " + body + "\x1b\\"
		}
		if title != "" {
			return "\x1b]9;" + title + "\x1b\\"
		}
		return "\x1b]9;" + body + "\x1b\\"
	}
}
