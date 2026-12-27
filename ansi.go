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
	if isCleanText(s, "\t\n") {
		return []Span{{Text: s}}
	}

	var spans []Span
	var buf strings.Builder
	var cur, spanSt ansiState
	var cleared sgrResets

	flush := func() {
		if buf.Len() == 0 {
			return
		}
		spans = append(spans, Span{Text: buf.String(), Style: spanSt.toStyle()})
		buf.Reset()
	}

	for rest := s; rest != ""; {
		var tok ansiToken
		tok, rest = nextANSI(rest)
		switch tok.kind {
		case ansiSGR:
			applySGR(&cur, tok.arg, &cleared)
			continue
		case ansiOSC8:
			cur.link = tok.arg
			continue
		case ansiOther:
			continue
		case ansiControl:
			if tok.raw != "\n" && tok.raw != "\t" {
				continue
			}
		}
		if cur != spanSt {
			flush()
			spanSt = cur
		}
		buf.WriteString(tok.raw)
	}
	flush()
	return spans
}

// StripANSI removes all ANSI escape sequences (CSI, OSC, DCS, APC, SOS, PM, and 2-byte/nF ESC) and
// C1 control characters from s, returning s directly with zero allocations when no ESC or C1 introducer is present.
func StripANSI(s string) string {
	if !hasESCOrC1(s) {
		return s
	}
	var sb strings.Builder
	sb.Grow(len(s))
	for rest := s; rest != ""; {
		var tok ansiToken
		tok, rest = nextANSI(rest)
		if !tok.isEscape() {
			sb.WriteString(tok.raw)
		}
	}
	return sb.String()
}

// stripLines is [StripANSI] for every line of s on its own, so an unclosed sequence hides no other line.
func stripLines(s string) string {
	if !hasESCOrC1(s) {
		return s
	}
	lines := strings.Split(s, "\n")
	for i := range lines {
		lines[i] = StripANSI(lines[i])
	}
	return strings.Join(lines, "\n")
}

type ansiKind uint8

const (
	ansiText    ansiKind = iota // A run of valid UTF-8 without control characters.
	ansiInvalid                 // One byte that is not UTF-8.
	ansiControl                 // One C0 or C1 control character, or DEL.
	ansiSGR
	ansiOSC8
	ansiOther // Any other escape sequence, or one cut short.
)

// ansiToken is one piece of a string with escape sequences.
type ansiToken struct {
	kind   ansiKind
	raw    string
	arg    string // The parameters of an SGR sequence, or the URI of a hyperlink.
	params string // The key=value parameters of a hyperlink.
}

// isEscape reports whether t is an escape sequence or a C1 control character.
func (t ansiToken) isEscape() bool {
	return t.kind >= ansiSGR || (t.kind == ansiControl && t.raw[0] >= utf8.RuneSelf)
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
	if b == 0xc2 && i+1 < len(s) && s[i+1] >= 0x80 && s[i+1] <= 0x9f {
		return s[i+1], 2, true
	}
	return b, 1, b >= 0x80 && b <= 0x9f
}

// textRun returns the length of the valid UTF-8 without control characters that s starts with.
func textRun(s string) int {
	i := 0
	for i < len(s) && s[i] >= 0x20 && s[i] < 0x7f {
		i++
	}
	for i < len(s) {
		b := s[i]
		if b < utf8.RuneSelf {
			if b < 0x20 || b == 0x7f {
				return i
			}
			i++
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if r <= 0x9f || (r == utf8.RuneError && size == 1) {
			return i
		}
		i += size
	}
	return len(s)
}

func isPlainText(s string) bool { return textRun(s) == len(s) }

// isCleanText reports whether s is plain text but for control characters listed in keep.
func isCleanText(s, keep string) bool {
	for {
		s = s[textRun(s):]
		if s == "" {
			return true
		}
		if strings.IndexByte(keep, s[0]) < 0 {
			return false
		}
		s = s[1:]
	}
}

// hasESCOrC1 reports whether s contains an escape sequence or a C1 control character.
func hasESCOrC1(s string) bool {
	for s = s[textRun(s):]; s != ""; s = s[textRun(s):] {
		var tok ansiToken
		tok, s = nextANSI(s)
		if tok.isEscape() {
			return true
		}
	}
	return false
}

// nextANSI splits the first token off s, which must not be empty.
func nextANSI(s string) (tok ansiToken, rest string) {
	n := textRun(s)
	if n == 0 {
		tok, n = scanControl(s)
	}
	tok.raw = s[:n]
	return tok, s[n:]
}

// scanControl scans the control character, escape sequence or invalid byte at the start of s and
// returns where it ends.
func scanControl(s string) (ansiToken, int) {
	c, i, kind := s[0], 1, ansiControl
	switch {
	case c == 0x1b:
		kind = ansiOther
		i = skipRange(s, 1, 0x20, 0x2f)
		if i < len(s) && s[i] >= 0x30 && s[i] <= 0x7e {
			if i == 1 {
				c = s[i] + 0x40 // ESC with a byte from @ to _ stands for a C1 control.
			}
			i++
		}
	case c >= utf8.RuneSelf:
		var ok bool
		if c, i, ok = decodeC1(s, 0); !ok {
			kind = ansiInvalid
		}
	}
	switch c {
	case 0x9b:
		return scanCSI(s, i)
	case 0x9d:
		return scanString(s, i, true)
	case 0x90, 0x98, 0x9e, 0x9f:
		return scanString(s, i, false)
	}
	return ansiToken{kind: kind}, i
}

// skipRange returns the index of the first byte of s from i on that is not in lo to hi.
func skipRange(s string, i int, lo, hi byte) int {
	for i < len(s) && s[i] >= lo && s[i] <= hi {
		i++
	}
	return i
}

func scanCSI(s string, start int) (ansiToken, int) {
	params := skipRange(s, start, 0x30, 0x3f)
	end := skipRange(s, params, 0x20, 0x2f)
	if end == len(s) || s[end] < 0x40 || s[end] > 0x7e {
		return ansiToken{kind: ansiOther}, end
	}
	if s[end] == 'm' && end == params && !strings.ContainsAny(s[start:end], "<=>?") {
		return ansiToken{kind: ansiSGR, arg: s[start:end]}, end + 1
	}
	return ansiToken{kind: ansiOther}, end + 1
}

// scanString scans the rest of an OSC, or of a DCS, SOS, PM or APC, whose payload begins at start.
func scanString(s string, start int, osc bool) (ansiToken, int) {
	for i := start; i < len(s); {
		b := s[i]
		size := 1
		done := false
		switch {
		case b == 0x07:
			done = osc
		case b == 0x1b:
			if !strings.HasPrefix(s[i:], "\x1b\\") {
				return ansiToken{kind: ansiOther}, i
			}
			size, done = 2, true
		case b >= utf8.RuneSelf:
			c1, n, ok := decodeC1(s, i)
			if !ok {
				_, n = utf8.DecodeRuneInString(s[i:])
			}
			size, done = n, ok && c1 == 0x9c
		}
		if done {
			if link, ok := strings.CutPrefix(s[start:i], "8;"); ok && osc {
				params, uri, ok := strings.Cut(link, ";")
				if ok && isPlainText(link) {
					return ansiToken{kind: ansiOSC8, arg: uri, params: params}, i + size
				}
			}
			return ansiToken{kind: ansiOther}, i + size
		}
		i += size
	}
	return ansiToken{kind: ansiOther}, len(s)
}

// appendOSC8 opens a hyperlink to uri, or closes the open one if uri is empty. What a URI may not hold
// is percent-encoded. params are the key=value parameters of the link, which must be plain text.
func appendOSC8(buf []byte, params, uri string) []byte {
	const hex = "0123456789ABCDEF"
	buf = append(buf, "\x1b]8;"...)
	buf = append(buf, params...)
	buf = append(buf, ';')
	for i := range len(uri) {
		if c := uri[i]; c > 0x20 && c < 0x7f {
			buf = append(buf, c)
		} else {
			buf = append(buf, '%', hex[c>>4], hex[c&0x0f])
		}
	}
	return append(buf, "\x1b\\"...)
}

// appendANSIClose ends the hyperlink and the styles of st.
func appendANSIClose(buf []byte, st ansiState) []byte {
	if st.link != "" {
		buf = appendOSC8(buf, "", "")
	}
	if st.hasSGR() {
		buf = append(buf, seqResetSGR...)
	}
	return buf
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

func parseSGRRGB(red, green, blue string) (Color, bool) {
	r, okR := parseSGRByte(red)
	g, okG := parseSGRByte(green)
	b, okB := parseSGRByte(blue)
	if !okR || !okG || !okB {
		return NoColor, false
	}
	return RGB(r, g, b), true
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
		if len(args) >= 5 { // 2:<colorspace>:r:g:b[:...]
			return parseSGRRGB(args[2], args[3], args[4])
		}
		if len(args) == 4 { // 2:r:g:b
			return parseSGRRGB(args[1], args[2], args[3])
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
		if ok1 && ok2 && ok3 {
			return parseSGRRGB(rt, gt, bt)
		}
	}
	return NoColor, false
}

// sgrResets records what SGR sequences have turned off.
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
			cleared.attrs |= underlineAttrs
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

// applySGR applies the parameters of an SGR sequence to st and adds what they turn off to cleared.
func applySGR(st *ansiState, params string, cleared *sgrResets) {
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
		off := AttrNone
		switch {
		case n == 0:
			st.fg, st.bg, st.ul = NoColor, NoColor, NoColor
			cleared.fg, cleared.bg, cleared.ul = true, true, true
			off = ^AttrNone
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
			off = weightAttrs
		case n == 23:
			off = AttrItalic
		case n == 24:
			off = underlineAttrs
		case n == 25:
			off = AttrBlink
		case n == 27:
			off = AttrReverse
		case n == 29:
			off = AttrStrikethrough
		case n == 39:
			st.fg, cleared.fg = NoColor, true
		case n == 49:
			st.bg, cleared.bg = NoColor, true
		case n == 59:
			st.ul, cleared.ul = NoColor, true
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
		st.attrs &^= off
		cleared.attrs |= off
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
	if ellW > maxW {
		ellipsis = ""
		ellW = 0
	}
	budget := maxW - ellW

	out := make([]byte, 0, len(s)+len(ellipsis)+16)
	var pending []byte // The sequences since the last visible text.
	var pendingSt, emittedSt ansiState
	var pendingCleared sgrResets
	pendingClearedLink := false
	col := 0
	truncated := false

	for rest := s; rest != "" && !truncated; {
		var tok ansiToken
		tok, rest = nextANSI(rest)
		switch tok.kind {
		case ansiSGR:
			applySGR(&pendingSt, tok.arg, &pendingCleared)
			pending = append(append(append(pending, "\x1b["...), tok.arg...), 'm')
			continue
		case ansiOSC8:
			if tok.arg == "" || tok.arg != emittedSt.link {
				pendingClearedLink = true
			}
			pendingSt.link = tok.arg
			pending = appendOSC8(pending, tok.params, tok.arg)
			continue
		case ansiOther:
			continue
		}

		gr := uniseg.NewGraphemes(tok.raw)
		for gr.Next() {
			w := gr.Width()
			if w == 0 {
				if col >= budget {
					continue
				}
				if len(pending) > 0 {
					pending = append(pending, gr.Str()...)
				} else {
					out = append(out, gr.Str()...)
				}
				continue
			}
			if col+w > budget {
				truncated = true
				break
			}
			if len(pending) > 0 {
				out = append(out, pending...)
				pending = pending[:0]
				emittedSt = pendingSt
				pendingCleared = sgrResets{}
				pendingClearedLink = false
			}
			out = append(out, gr.Str()...)
			col += w
		}
	}

	if ellipsis != "" {
		// Reconcile emitted state against any pending resets/link-closes before writing ellipsis
		// so styles or hyperlinks already closed before the cut point never bleed onto ellipsis,
		// while still dropping unused new styles introduced only for discarded text.
		if emittedSt.link != "" && (pendingClearedLink || pendingSt.link != emittedSt.link) {
			out = appendOSC8(out, "", "")
			emittedSt.link = ""
		}
		kept := ansiState{
			attrs: emittedSt.attrs & pendingSt.attrs &^ pendingCleared.attrs,
			link:  emittedSt.link,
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
		dr := diffRenderer{Profile: ProfileTrueColor}
		out = append(dr.appendSGRTransition(out, emittedSt, kept), ellipsis...)
		emittedSt = kept
		for rest := ellipsis; rest != ""; {
			var tok ansiToken
			tok, rest = nextANSI(rest)
			switch tok.kind {
			case ansiSGR:
				applySGR(&emittedSt, tok.arg, &pendingCleared)
			case ansiOSC8:
				emittedSt.link = tok.arg
			}
		}
	}
	return string(appendANSIClose(out, emittedSt))
}

func ansiWrap(s string, maxW int, mode TextWrap) []string {
	if maxW <= 0 {
		return nil
	}
	spans := ParseANSI(s)
	if len(spans) == 0 {
		return []string{""}
	}
	lines := wrapSpans(spans, DirLTR, maxW, mode, false)
	out := make([]string, len(lines))
	for i, ln := range lines {
		out[i] = renderSpansANSI(tokSpans(ln.toks))
	}
	return out
}

func renderSpansANSI(spans []Span) string {
	dr := diffRenderer{Profile: ProfileTrueColor}
	var buf []byte
	var cur ansiState
	for _, sp := range spans {
		if sp.Text == "" {
			continue
		}
		next := ansiState{
			fg:    sp.Style.FG,
			bg:    sp.Style.BG,
			ul:    sp.Style.UnderlineColor,
			attrs: sp.Style.Attrs,
			link:  sp.Style.LinkURL,
		}
		if next.link != cur.link {
			buf = appendOSC8(buf, "", next.link)
		}
		buf = append(dr.appendSGRTransition(buf, cur, next), sp.Text...)
		cur = next
	}
	return string(appendANSIClose(buf, cur))
}

// scrubText removes escape sequences, control characters, invalid UTF-8 and every occurrence of drop
// from s. The control characters listed in keep stay, and any other newline or tab becomes a space.
func scrubText(s, keep, drop string) string {
	if isCleanText(s, keep) && (drop == "" || !strings.Contains(s, drop)) {
		return s
	}
	var sb strings.Builder
	sb.Grow(len(s))
	for rest := s; rest != ""; {
		var tok ansiToken
		tok, rest = nextANSI(rest)
		switch {
		case tok.kind == ansiText:
			sb.WriteString(strings.ReplaceAll(tok.raw, drop, ""))
		case tok.kind != ansiControl:
		case strings.Contains(keep, tok.raw):
			sb.WriteString(tok.raw)
		case tok.raw == "\n" || tok.raw == "\t":
			sb.WriteByte(' ')
		}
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
	drop := ";"
	if proto == notifyOSC99 {
		drop = ""
	}
	title, body := scrubText(n.Title, "", drop), scrubText(n.Body, "", drop)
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
