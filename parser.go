package matrix

import (
	"bytes"
	"encoding/base64"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type inputParser struct {
	buf        []byte
	inPaste    bool
	pasteBuf   bytes.Buffer
	pasteSplit bool
	discard    stringDiscard

	// pasteAt is when the open bracketed paste last received bytes.
	pasteAt time.Time
	// crAt is when a \r at the end of what was read so far came, which a \n belongs to if it comes next.
	crAt  time.Time
	piped bool // The input is a file or a pipe.
	// resume holds an escape prefix the escape timeout just delivered as a key, and resumeLen
	// how many bytes at the start of buf are that prefix put back in front of the next chunk,
	// so a terminal reply split right after it is still read as the reply.
	resume    []byte
	resumeLen int

	// cursorPosInFlight reports how many on-demand DSR cursor position queries (CSI 6 n) await a
	// reply, disambiguating top-row CPR replies (CSI 1 ; 2..16 R) from modified xterm F3
	// keystrokes. It bounds the number of top-row CPR replies consumed within a single read chunk
	// so a subsequent modified F3 keystroke in the same chunk still decodes.
	cursorPosInFlight func() int
}

type stringDiscard uint8

const (
	discardNone stringDiscard = iota
	discardOSC
	discardDCS
	discardCSI
)

const (
	maxStringSequence = 4096
	maxOSC52Sequence  = 1 << 20
)

type stringOverflow struct{ kind stringDiscard }

func (stringOverflow) isInputEvent() {}

func skipString(b []byte, kind stringDiscard) (consumed int, done bool) {
	if kind == discardCSI {
		// A control sequence ends at its final byte; any other byte that cannot be part of it
		// abandons it and is read on its own.
		for i, c := range b {
			switch {
			case c >= 0x40 && c <= 0x7e:
				return i + 1, true
			case c < 0x20 || c >= 0x7f:
				return i, true
			}
		}
		return len(b), false
	}
	for i, c := range b {
		switch {
		case c == 0x07 && kind == discardOSC:
			return i + 1, true
		case c == 0x1b:
			if i+1 >= len(b) {
				return i, false
			}
			if b[i+1] == '\\' {
				return i + 2, true
			}
			return i, true
		case c < 0x20 || c == 0x7f:
			// No terminal reply carries control characters, so whatever overflowed was typing:
			// stop discarding at the first key that cannot belong to it.
			return i, true
		}
	}
	return len(b), false
}

const maxPasteChunk = 1 << 20

var (
	seqPasteStart = []byte("\x1b[200~")
	seqPasteEnd   = []byte("\x1b[201~")
)

// A bracketed paste that receives nothing for pasteStallTimeout and then only a key-sized chunk
// without its end marker was never closed by the terminal: the paste ends there and the new
// bytes are read as typing.
const (
	pasteStallTimeout = time.Second
	pasteStallChunk   = 64
)

// crlfWindow is how soon a \n that is read on its own follows the \r of the same line end. A person
// takes longer from Enter to Ctrl+J.
const crlfWindow = 15 * time.Millisecond

// endLine is called with the last byte of a key, read at the given time. If that is a \r, a \n right
// behind it is part of the same Enter.
func (p *inputParser) endLine(last byte, at time.Time) {
	switch {
	case last != '\r':
	case len(p.buf) == 0:
		p.crAt = at
	case p.buf[0] == '\n':
		p.buf = p.buf[1:]
	}
}

func (p *inputParser) applyEscapeEvent(events []Event, ev Event) []Event {
	switch ev := ev.(type) {
	case nil:
	case pasteStart:
		p.inPaste = true
		p.pasteSplit = false
		p.pasteBuf.Reset()
		p.pasteAt = time.Now()
	case stringOverflow:
		p.discard = ev.kind
	default:
		events = append(events, ev)
	}
	return events
}

func decodeSingleKey(b []byte, mod ModMask) (Event, int, bool) {
	c := b[0]
	if c < 0x20 || c == 0x7f {
		ke := parseControlByte(c)
		ke.Mod |= mod
		return ke, 1, false
	}
	if !utf8.FullRune(b) {
		return nil, 0, true
	}
	r, sz := utf8.DecodeRune(b)
	if r == ' ' {
		return KeyEvent{Key: KeySpace, Rune: ' ', Mod: mod}, sz, false
	}
	return KeyEvent{Key: KeyRune, Rune: r, Mod: mod}, sz, false
}

// feed returns the events in data, which was read at the given time, and in what was left over before
// it. flushEsc has an escape prefix that nothing follows count as a key.
func (p *inputParser) feed(data []byte, at time.Time, flushEsc bool) []Event {
	var events []Event
	if len(data) > 0 && !p.crAt.IsZero() {
		if data[0] == '\n' && (p.piped || at.Sub(p.crAt) <= crlfWindow) {
			data = data[1:]
		}
		p.crAt = time.Time{}
	}
	if len(data) > 0 {
		if len(p.resume) > 0 && len(p.buf) == 0 {
			p.buf = append(p.buf, p.resume...)
			p.resumeLen = len(p.resume)
		}
		p.resume = nil
		stalled := p.inPaste && len(data) <= pasteStallChunk && at.Sub(p.pasteAt) >= pasteStallTimeout
		keep := len(p.buf)
		p.buf = append(p.buf, data...)
		if stalled && !bytes.Contains(p.buf, seqPasteEnd) {
			p.pasteBuf.Write(p.buf[:keep])
			p.buf = p.buf[keep:]
			events = p.emitPaste(events, true)
			p.inPaste = false
		}
		p.pasteAt = at
	}
	var flushed []byte
	if flushEsc && p.resumeLen == 0 && !p.inPaste && p.discard == discardNone && splitReplyPrefix(p.buf) {
		flushed = append(flushed, p.buf...)
	}

	emittedCursorPos := 0
	wantCursorPos := func() bool {
		return p.cursorPosInFlight != nil && p.cursorPosInFlight() > emittedCursorPos
	}

	for len(p.buf) > 0 {
		if p.resumeLen > 0 {
			// The prefix already went out as a key; take the bytes back only for a reply.
			ev, consumed, needMore := parseEscape(p.buf, flushEsc, wantCursorPos())
			if needMore && !flushEsc {
				break
			}
			if !needMore && consumed > p.resumeLen && isTerminalReply(ev) {
				p.resumeLen = 0
				p.buf = p.buf[consumed:]
				if _, ok := ev.(cursorPositionEvent); ok {
					emittedCursorPos++
				}
				events = p.applyEscapeEvent(events, ev)
				continue
			}
			p.buf = p.buf[p.resumeLen:]
			p.resumeLen = 0
			continue
		}

		if p.discard != discardNone {
			n, done := skipString(p.buf, p.discard)
			p.buf = p.buf[n:]
			if done {
				p.discard = discardNone
				continue
			}
			break
		}

		if p.inPaste {
			endIdx := bytes.Index(p.buf, seqPasteEnd)
			if start := bytes.Index(p.buf, seqPasteStart); start >= 0 && (endIdx < 0 || start < endIdx) {
				// A new paste began before this one ended, so the terminal never ended it.
				p.pasteBuf.Write(p.buf[:start])
				events = p.emitPaste(events, true)
				p.inPaste = false
				p.buf = p.buf[start:]
				continue
			}
			if endIdx >= 0 {
				p.pasteBuf.Write(p.buf[:endIdx])
				events = p.emitPaste(events, true)
				p.inPaste = false
				p.buf = p.buf[endIdx+6:]
				continue
			}
			if len(p.buf) > 5 {
				cut := len(p.buf) - 5
				p.pasteBuf.Write(p.buf[:cut])
				p.buf = p.buf[cut:]
			}
			events = p.emitPaste(events, false)
			break
		}

		b := p.buf[0]
		if b == 0x1b {
			if len(p.buf) == 1 {
				if flushEsc {
					events = append(events, KeyEvent{Key: KeyEscape})
					p.buf = p.buf[:0]
				}
				break
			}
			ev, consumed, needMore := parseEscape(p.buf, flushEsc, wantCursorPos())
			if needMore {
				break
			}
			if consumed > 0 {
				last := p.buf[consumed-1]
				p.buf = p.buf[consumed:]
				p.endLine(last, at)
				if _, ok := ev.(cursorPositionEvent); ok {
					emittedCursorPos++
				}
				events = p.applyEscapeEvent(events, ev)
				continue
			}
		}

		ev, sz, needMore := decodeSingleKey(p.buf, ModNone)
		if needMore {
			break
		}
		last := p.buf[sz-1]
		p.buf = p.buf[sz:]
		p.endLine(last, at)
		events = append(events, ev)
	}

	if len(flushed) > 0 && len(p.buf) == 0 {
		p.resume = flushed
	}
	if len(p.buf) == 0 && cap(p.buf) > 4096 {
		p.buf = nil
	}
	return events
}

// splitReplyPrefix reports whether b is an escape prefix the escape timeout delivers as a key but
// that also starts every terminal reply: ESC, ESC [, ESC ], ESC P or ESC _.
func splitReplyPrefix(b []byte) bool {
	switch {
	case len(b) == 1:
		return b[0] == 0x1b
	case len(b) == 2:
		return b[0] == 0x1b && (b[1] == '[' || b[1] == ']' || b[1] == 'P' || b[1] == '_')
	}
	return false
}

// isTerminalReply reports whether ev is something only the terminal sends: a reply to a query,
// a clipboard read, or the start of a bracketed paste.
func isTerminalReply(ev Event) bool {
	switch ev.(type) {
	case da1Event, decrpmEvent, kittyKeyboardEvent, kittyGraphicsEvent, xtVersionEvent,
		foregroundColorEvent, backgroundColorEvent, cellSizeEvent, colorSchemeEvent,
		cursorPositionEvent, cursorColorEvent,
		clipboardEvent, pasteStart, stringOverflow:
		return true
	}
	return false
}

type pasteStart struct{}

func (pasteStart) isInputEvent() {}

func (p *inputParser) emitPaste(events []Event, final bool) []Event {
	for p.pasteBuf.Len() > maxPasteChunk {
		data := p.pasteBuf.Bytes()
		cut := maxPasteChunk
		for cut > maxPasteChunk-utf8.UTFMax && !utf8.RuneStart(data[cut]) {
			cut--
		}
		if !utf8.RuneStart(data[cut]) {
			cut = maxPasteChunk
		}
		if data[cut-1] == '\r' {
			cut--
		}
		events = append(events, PasteEvent{Text: string(data[:cut])})
		p.pasteBuf.Next(cut)
		p.pasteSplit = true
	}
	if !final {
		return events
	}
	if p.pasteBuf.Len() > 0 || !p.pasteSplit {
		events = append(events, PasteEvent{Text: p.pasteBuf.String()})
	}
	p.pasteSplit = false
	if p.pasteBuf.Cap() > 64<<10 {
		p.pasteBuf = bytes.Buffer{}
	} else {
		p.pasteBuf.Reset()
	}
	return events
}

func (p *inputParser) hasPendingEscape() bool {
	if p.inPaste || p.discard != discardNone {
		return false
	}
	if p.resumeLen > 0 {
		return true
	}
	return ambiguousEscapePrefix(p.buf)
}

const maxSS3ModifierDigits = 3

func ambiguousEscapePrefix(b []byte) bool {
	if len(b) == 0 || b[0] != 0x1b {
		return false
	}
	switch len(b) {
	case 1:
		return true
	case 2:
		switch b[1] {
		case '[', 'O', ']', 'P', '_', 0x1b:
			return true
		}
		return false
	}
	switch b[1] {
	case '[':
		switch b[2] {
		case '[':
			return len(b) == 3
		case 'M':
			return len(b) < 6
		}
	case 'O':
		return len(b)-2 <= maxSS3ModifierDigits && allDigits(b[2:])
	case 0x1b:
		return (b[2] == '[' || b[2] == 'O') && ambiguousEscapePrefix(b[1:])
	}
	return false
}

func allDigits(b []byte) bool {
	for _, c := range b {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func parseEscape(b []byte, flush, expectCursorPos bool) (Event, int, bool) {
	if len(b) < 2 {
		return nil, 0, true
	}
	next := b[1]

	switch next {
	case '[':
		if len(b) == 2 {
			if flush {
				return KeyEvent{Key: KeyRune, Rune: '[', Mod: ModAlt}, 2, false
			}
			return nil, 0, true
		}
		return parseCSI(b, flush, expectCursorPos)
	case 'O':
		return parseSS3(b, flush)
	case ']', 'P', '_':
		if len(b) == 2 {
			if flush {
				return KeyEvent{Key: KeyRune, Rune: rune(next), Mod: ModAlt}, 2, false
			}
			return nil, 0, true
		}
		if next == ']' {
			return parseOSC(b)
		}
		return parseStringSequence(b, next == '_')
	case 0x1b:
		return parseEscEsc(b, flush)
	}

	ev, sz, needMore := decodeSingleKey(b[1:], ModAlt)
	if needMore {
		return nil, 0, true
	}
	return ev, 1 + sz, false
}

func parseEscEsc(b []byte, flush bool) (Event, int, bool) {
	if len(b) == 2 {
		if flush {
			return KeyEvent{Key: KeyEscape}, 1, false
		}
		return nil, 0, true
	}
	if b[2] != '[' && b[2] != 'O' {
		return KeyEvent{Key: KeyEscape}, 1, false
	}
	ev, n, more := parseEscape(b[1:], false, false)
	if more {
		if flush {
			return KeyEvent{Key: KeyEscape}, 1, false
		}
		return nil, 0, true
	}
	if ke, ok := ev.(KeyEvent); ok {
		ke.Mod |= ModAlt
		return ke, 1 + n, false
	}
	return KeyEvent{Key: KeyEscape}, 1, false
}

func parseOSC(b []byte) (Event, int, bool) {
	limit := maxStringSequence
	if len(b) >= 5 && b[2] == '5' && b[3] == '2' && b[4] == ';' {
		limit = maxOSC52Sequence
	}
	number := true // still reading the Ps number every OSC reply starts with
	for i := 2; i < len(b); i++ {
		c := b[i]
		if c == 0x07 {
			payload := string(b[2:i])
			return parseOSCPayload(payload), i + 1, false
		}
		if c == 0x1b {
			if i+1 >= len(b) {
				return nil, 0, true
			}
			if b[i+1] == '\\' {
				payload := string(b[2:i])
				return parseOSCPayload(payload), i + 2, false
			}
			if number {
				return KeyEvent{Key: KeyRune, Rune: ']', Mod: ModAlt}, 2, false
			}
			return nil, i, false
		}
		switch {
		case number && c >= '0' && c <= '9':
		case number && c == ';' && i > 2:
			number = false
		case number || c < 0x20 || c == 0x7f:
			// Not a terminal reply, which is OSC Ps ; Pt without control characters: the
			// introducer was Alt+] and the bytes after it are ordinary typing.
			return KeyEvent{Key: KeyRune, Rune: ']', Mod: ModAlt}, 2, false
		}
		if i >= limit {
			return stringOverflow{kind: discardOSC}, i, false
		}
	}
	return nil, 0, true
}

func parseStringSequence(b []byte, isAPC bool) (Event, int, bool) {
	keys := isAPC // APC: still reading the kitty graphics control keys before ';'
	for i := 2; i < len(b); i++ {
		c := b[i]
		if c == 0x1b {
			if i+1 >= len(b) {
				return nil, 0, true
			}
			if b[i+1] == '\\' {
				payload := string(b[2:i])
				if isAPC {
					return parseAPCPayload(payload), i + 2, false
				}
				return parseDCSPayload(payload), i + 2, false
			}
			if i == 2 {
				return KeyEvent{Key: KeyRune, Rune: rune(b[1]), Mod: ModAlt}, 2, false
			}
			return nil, i, false
		}
		// Terminal replies are a DCS starting with a parameter or intermediate byte, or a kitty
		// graphics APC (G followed by key=value pairs), and never carry control characters.
		// Anything else means the introducer was Alt+P or Alt+_ and the rest is typing.
		bad := c < 0x20 || c == 0x7f
		switch {
		case bad:
		case i == 2 && isAPC:
			bad = c != 'G'
		case i == 2:
			bad = c > 0x3f
		case keys && c == ';':
			keys = false
		case keys:
			bad = !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '=' || c == ',' || c == '-')
		}
		if bad {
			return KeyEvent{Key: KeyRune, Rune: rune(b[1]), Mod: ModAlt}, 2, false
		}
		if i >= maxStringSequence {
			return stringOverflow{kind: discardDCS}, i, false
		}
	}
	return nil, 0, true
}

func parseOSCPayload(payload string) Event {
	switch {
	case strings.HasPrefix(payload, "10;"):
		if c, ok := parseOSC11Color(payload[3:]); ok {
			return foregroundColorEvent{Color: c}
		}
	case strings.HasPrefix(payload, "11;"):
		if c, ok := parseOSC11Color(payload[3:]); ok {
			return backgroundColorEvent{Color: c}
		}
	case strings.HasPrefix(payload, "12;"):
		if c, ok := parseOSC11Color(payload[3:]); ok {
			return cursorColorEvent{Color: c}
		}
	case strings.HasPrefix(payload, "52;"):
		rest := payload[3:]
		idx := strings.IndexByte(rest, ';')
		if idx < 0 {
			return nil
		}
		sel := rest[:idx]
		b64 := strings.TrimSpace(rest[idx+1:])
		if b64 == "?" {
			return nil
		}
		decoded, err := base64.StdEncoding.DecodeString(b64)
		if err != nil {
			decoded, err = base64.RawStdEncoding.DecodeString(strings.TrimRight(b64, "="))
			if err != nil {
				return nil
			}
		}
		isPrimary := strings.Contains(sel, "p") && !strings.Contains(sel, "c")
		return clipboardEvent{Text: string(decoded), Primary: isPrimary}
	}
	return nil
}

func parseDCSPayload(payload string) Event {
	if strings.HasPrefix(payload, ">|") {
		name := strings.TrimSpace(payload[2:])
		if name != "" {
			return xtVersionEvent{Name: name}
		}
	}
	return nil
}

func parseAPCPayload(payload string) Event {
	if !strings.HasPrefix(payload, "G") {
		return nil
	}
	body := payload[1:]
	meta, msg, _ := strings.Cut(body, ";")
	ev := kittyGraphicsEvent{OK: msg == "OK"}
	for _, kv := range strings.Split(meta, ",") {
		if strings.HasPrefix(kv, "i=") {
			ev.ID, _ = strconv.Atoi(kv[2:])
		}
	}
	return ev
}

func parseCSI(b []byte, flush, expectCursorPos bool) (Event, int, bool) {
	switch b[2] {
	case '[':
		if len(b) < 4 {
			if flush {
				return KeyEvent{Key: KeyRune, Rune: '[', Mod: ModAlt}, 2, false
			}
			return nil, 0, true
		}
		if b[3] >= 'A' && b[3] <= 'E' {
			return KeyEvent{Key: KeyF1 + Key(b[3]-'A')}, 4, false
		}
	case 'M':
		if len(b) < 6 {
			if flush {
				return KeyEvent{Key: KeyRune, Rune: '[', Mod: ModAlt}, 2, false
			}
			return nil, 0, true
		}
		if b[3] >= 32 && b[4] > 32 && b[5] > 32 {
			return decodeMouse(int(b[3])-32, int(b[4])-33, int(b[5])-33, false, true), 6, false
		}
	}

	i := 2
	for i < len(b) {
		c := b[i]
		if c >= 0x40 && c <= 0x7E {
			params := string(b[2:i])
			final := c
			consumed := i + 1

			if final == '~' && params == "200" {
				return pasteStart{}, consumed, false
			}
			if params == "" && final == 'I' {
				return windowFocusEvent{Focused: true}, consumed, false
			}
			if params == "" && final == 'O' {
				return windowFocusEvent{Focused: false}, consumed, false
			}
			if strings.HasPrefix(params, "<") && (final == 'M' || final == 'm') {
				return parseSGRMouse(params[1:], final == 'm'), consumed, false
			}
			if final == 'c' && strings.HasPrefix(params, "?") {
				return parseDA1(params[1:]), consumed, false
			}
			if final == 'y' && strings.HasPrefix(params, "?") && strings.HasSuffix(params, "$") {
				return parseDECRPM(params[1 : len(params)-1]), consumed, false
			}
			if final == 'n' && params == "0" {
				return nil, consumed, false
			}
			if final == 'n' && strings.HasPrefix(params, "?997;") {
				return parseColorSchemeDSR(params[len("?997;"):]), consumed, false
			}
			if final == 't' && strings.HasPrefix(params, "6;") {
				return parseCellSize(params[2:]), consumed, false
			}
			if final == 'u' && strings.HasPrefix(params, "?") {
				if _, err := strconv.Atoi(params[1:]); err != nil {
					return nil, consumed, false
				}
				return kittyKeyboardEvent{}, consumed, false
			}
			if final == 'u' {
				return parseKittyKey(params), consumed, false
			}
			if final == 'R' {
				if ev, decPrivate, ok := parseCursorPosition(params); ok {
					if decPrivate || ev.Y > 0 || ev.X == 0 || ev.X >= 16 || expectCursorPos {
						return ev, consumed, false
					}
				}
			}
			if params != "" && strings.IndexByte("<=>?", params[0]) >= 0 {
				// A private-parameter reply nothing above claimed (a late DA2 or graphics
				// report meant for the program that ran before) is not a keystroke.
				return nil, consumed, false
			}
			return parseCSIKey(params, final), consumed, false
		}
		if c < 0x20 || c >= 0x7f {
			if i == 2 {
				return KeyEvent{Key: KeyRune, Rune: '[', Mod: ModAlt}, 2, false
			}
			return nil, i, false
		}
		if c == '$' && i > 2 && allDigits(b[2:i]) {
			return parseCSIKey(string(b[2:i]), '$'), i + 1, false
		}
		if i > 128 {
			return stringOverflow{kind: discardCSI}, i, false
		}
		i++
	}
	return nil, 0, true
}

func parseControlByte(b byte) KeyEvent {
	switch b {
	case 0x00:
		return KeyEvent{Key: KeySpace, Rune: ' ', Mod: ModCtrl}
	case '\r':
		return KeyEvent{Key: KeyEnter}
	case '\n':
		return KeyEvent{Key: KeyRune, Rune: 'j', Mod: ModCtrl, lineFeed: true}
	case '\t':
		return KeyEvent{Key: KeyTab}
	case 0x7f, 0x08:
		return KeyEvent{Key: KeyBackspace}
	case 0x1b:
		return KeyEvent{Key: KeyEscape}
	case 0x1c, 0x1d, 0x1e, 0x1f:
		return KeyEvent{Key: KeyRune, Rune: rune(b) + 0x40, Mod: ModCtrl}
	default:
		if b >= 1 && b <= 26 {
			r := rune('a' + b - 1)
			return KeyEvent{Key: KeyRune, Rune: r, Mod: ModCtrl}
		}
		return KeyEvent{Key: KeyUnknown}
	}
}

func parseSS3(b []byte, flush bool) (Event, int, bool) {
	i := 2
	for i < len(b) && b[i] >= '0' && b[i] <= '9' && i-2 < maxSS3ModifierDigits {
		i++
	}
	if i >= len(b) || (b[i] >= '0' && b[i] <= '9') {
		if i < len(b) || flush {
			return KeyEvent{Key: KeyRune, Rune: 'O', Mod: ModAlt}, 2, false
		}
		return nil, 0, true
	}
	if b[i] < 0x20 || b[i] >= 0x7f {
		return KeyEvent{Key: KeyRune, Rune: 'O', Mod: ModAlt}, 2, false
	}
	mod := 0
	for _, c := range b[2:i] {
		mod = mod*10 + int(c-'0')
	}
	return ss3Key(b[i], decodeXtermMods(mod)), i + 1, false
}

// finalKeys are the keys named by the final byte of an SS3 or a CSI sequence. E is the middle key of the
// keypad, which has no [Key] of its own.
var finalKeys = map[byte]Key{
	'A': KeyUp, 'B': KeyDown, 'C': KeyRight, 'D': KeyLeft, 'H': KeyHome, 'F': KeyEnd,
	'P': KeyF1, 'Q': KeyF2, 'R': KeyF3, 'S': KeyF4, 'E': KeyUnknown,
}

// finalKey decodes a final byte. rxvt sends a modified arrow in lowercase, where lower is the
// modifier it stands for. ok is false for a byte that names no key.
func finalKey(ch byte, mod, lower ModMask) (ev KeyEvent, ok bool) {
	if ch >= 'a' && ch <= 'd' {
		ch -= 'a' - 'A'
		mod |= lower
	}
	key, ok := finalKeys[ch]
	return KeyEvent{Key: key, Mod: mod}, ok
}

// ss3Key decodes the final byte of an SS3 sequence, to nil if it names no key.
func ss3Key(ch byte, mod ModMask) Event {
	switch {
	case ch == 'M':
		return KeyEvent{Key: KeyEnter, Mod: mod}
	case ch == 'I':
		return KeyEvent{Key: KeyTab, Mod: mod}
	case ch == 'X':
		return KeyEvent{Key: KeyRune, Rune: '=', Mod: mod}
	case ch >= 'j' && ch <= 'y':
		return KeyEvent{Key: KeyRune, Rune: rune("*+,-./0123456789"[ch-'j']), Mod: mod}
	}
	if ev, ok := finalKey(ch, mod, ModCtrl); ok {
		return ev
	}
	return nil
}

func decodeXtermMods(modParam int) ModMask {
	if modParam <= 1 {
		return ModNone
	}
	bits := modParam - 1
	var m ModMask
	if bits&1 != 0 {
		m |= ModShift
	}
	if bits&2 != 0 {
		m |= ModAlt
	}
	if bits&4 != 0 {
		m |= ModCtrl
	}
	if bits&8 != 0 {
		m |= ModSuper
	}
	return m
}

// csiInt reads a numeric parameter, which may be left out to mean 0.
func csiInt(s string) (int, bool) {
	if s == "" {
		return 0, true
	}
	v, err := strconv.Atoi(s)
	return v, err == nil
}

// parseKeyMods reads the "modifiers:event type" parameter of a key.
func parseKeyMods(s string) (mod ModMask, repeat, release, ok bool) {
	mods, event, _ := strings.Cut(s, ":")
	event, _, _ = strings.Cut(event, ":")
	m, ok1 := csiInt(mods)
	ev, ok2 := csiInt(event)
	return decodeXtermMods(m), ev == 2, ev == 3, ok1 && ok2
}

// parseCSIKey decodes the key a CSI sequence reports, or nil when it is not one of a key.
func parseCSIKey(params string, final byte) Event {
	parts := strings.Split(params, ";")
	var nums [3]int
	for i, part := range parts[:min(len(parts), len(nums))] {
		first, _, _ := strings.Cut(part, ":")
		v, ok := csiInt(first)
		if !ok {
			return nil
		}
		nums[i] = v
	}
	var mod ModMask
	repeat, release := false, false
	if len(parts) > 1 {
		var ok bool
		if mod, repeat, release, ok = parseKeyMods(parts[1]); !ok {
			return nil
		}
	}

	var ev KeyEvent
	known := true
	switch final {
	case 'Z':
		ev = KeyEvent{Key: KeyBackTab, Mod: mod | ModShift}
	case '~', '^', '$', '@':
		switch final {
		case '^':
			mod |= ModCtrl
		case '$':
			mod |= ModShift
		case '@':
			mod |= ModCtrl | ModShift
		}
		if nums[0] == 27 && len(parts) == 3 && final == '~' {
			ev = kittyKeyEvent(nums[2], mod)
		} else {
			ev.Mod = mod
			ev.Key, known = tildeKeys[nums[0]]
		}
	default:
		if final == 'R' && nums[0] > 1 {
			return nil
		}
		ev, known = finalKey(final, mod, ModShift)
	}
	if !known {
		return nil
	}
	ev.Repeat, ev.Release = repeat, release
	return ev
}

var tildeKeys = map[int]Key{
	1: KeyHome, 7: KeyHome, 2: KeyInsert, 3: KeyDelete, 4: KeyEnd, 8: KeyEnd,
	5: KeyPageUp, 6: KeyPageDown,
	11: KeyF1, 12: KeyF2, 13: KeyF3, 14: KeyF4, 15: KeyF5, 17: KeyF6, 18: KeyF7,
	19: KeyF8, 20: KeyF9, 21: KeyF10, 23: KeyF11, 24: KeyF12,
	25: KeyF13, 26: KeyF14, 28: KeyF15, 29: KeyF16,
	31: KeyF17, 32: KeyF18, 33: KeyF19, 34: KeyF20,
	kittyKPBegin: KeyUnknown,
}

func parseKittyRuneSub(s string) rune {
	if s == "" {
		return 0
	}
	v, err := strconv.Atoi(s)
	if err != nil || v <= 0 || v > utf8.MaxRune || !utf8.ValidRune(rune(v)) {
		return 0
	}
	return rune(v)
}

func parseKittyKey(params string) Event {
	parts := strings.Split(params, ";")
	cpSub := strings.Split(parts[0], ":")
	// A code too large for an int stays the largest int, which is no character either.
	cp, err := strconv.Atoi(cpSub[0])
	if err != nil && !errors.Is(err, strconv.ErrRange) {
		return nil
	}
	var mod ModMask
	repeat, release := false, false
	if len(parts) >= 2 {
		var ok bool
		if mod, repeat, release, ok = parseKeyMods(parts[1]); !ok {
			return nil
		}
	}
	ke := kittyKeyEvent(cp, mod)
	ke.Repeat, ke.Release = repeat, release
	if len(cpSub) >= 2 {
		ke.ShiftedRune = parseKittyRuneSub(cpSub[1])
	}
	if len(cpSub) >= 3 {
		ke.BaseRune = parseKittyRuneSub(cpSub[2])
	}
	if len(parts) >= 3 {
		var sb strings.Builder
		for _, tok := range strings.Split(parts[2], ":") {
			if r := parseKittyRuneSub(tok); !unicode.IsControl(r) {
				sb.WriteRune(r)
			}
		}
		ke.Text = sb.String()
	}
	return ke
}

const (
	kittyFuncEsc = 57344
	kittyFuncEnd = 57357
	kittyFuncF1  = 57364
	kittyFuncF24 = 57387
	kittyKP0     = 57399
	kittyKPBegin = 57427
)

var kittyFunctionalKeys = [...]Key{
	KeyEscape,    // 57344
	KeyEnter,     // 57345
	KeyTab,       // 57346
	KeyBackspace, // 57347
	KeyInsert,    // 57348
	KeyDelete,    // 57349
	KeyLeft,      // 57350
	KeyRight,     // 57351
	KeyUp,        // 57352
	KeyDown,      // 57353
	KeyPageUp,    // 57354
	KeyPageDown,  // 57355
	KeyHome,      // 57356
	KeyEnd,       // 57357
}

var kittyKeypadKeys = [...]KeyEvent{
	{Key: KeyRune, Rune: '.'}, {Key: KeyRune, Rune: '/'}, {Key: KeyRune, Rune: '*'},
	{Key: KeyRune, Rune: '-'}, {Key: KeyRune, Rune: '+'}, {Key: KeyEnter},
	{Key: KeyRune, Rune: '='}, {Key: KeyRune, Rune: ','},
	{Key: KeyLeft}, {Key: KeyRight}, {Key: KeyUp}, {Key: KeyDown},
	{Key: KeyPageUp}, {Key: KeyPageDown}, {Key: KeyHome}, {Key: KeyEnd},
	{Key: KeyInsert}, {Key: KeyDelete}, {Key: KeyUnknown},
}

func kittyKeyEvent(cp int, mod ModMask) KeyEvent {
	ke := KeyEvent{Mod: mod}
	switch {
	case cp < 0 || cp > utf8.MaxRune:
		ke.Key = KeyUnknown
	case cp == 9:
		ke.Key = KeyTab
		if mod.Has(ModShift) {
			ke.Key = KeyBackTab
		}
	case cp == 13:
		ke.Key = KeyEnter
	case cp == 27:
		ke.Key = KeyEscape
	case cp == 32:
		ke.Key, ke.Rune = KeySpace, ' '
	case cp == 127 || cp == 8:
		ke.Key = KeyBackspace
	case cp >= kittyFuncEsc && cp <= kittyFuncEnd:
		ke.Key = kittyFunctionalKeys[cp-kittyFuncEsc]
		if ke.Key == KeyTab && mod.Has(ModShift) {
			ke.Key = KeyBackTab
		}
	case cp >= kittyFuncF1 && cp <= kittyFuncF24:
		ke.Key = KeyF1 + Key(cp-kittyFuncF1)
	case cp >= kittyKP0 && cp < kittyKP0+10:
		ke.Key, ke.Rune = KeyRune, rune('0'+cp-kittyKP0)
	case cp >= kittyKP0+10 && cp <= kittyKPBegin:
		k := kittyKeypadKeys[cp-kittyKP0-10]
		ke.Key, ke.Rune = k.Key, k.Rune
	case cp < 0x20 || (cp >= 0x7f && cp < 0xa0) || (cp >= 0xe000 && cp <= 0xf8ff) || !utf8.ValidRune(rune(cp)):
		ke.Key = KeyUnknown
	default:
		ke.Key, ke.Rune = KeyRune, rune(cp)
	}
	return ke
}

func parseSGRMouse(params string, release bool) Event {
	parts := strings.Split(params, ";")
	if len(parts) < 3 {
		return nil
	}
	cb, err1 := strconv.Atoi(parts[0])
	x, err2 := strconv.Atoi(parts[1])
	y, err3 := strconv.Atoi(parts[2])
	if err1 != nil || err2 != nil || err3 != nil {
		return nil
	}
	return decodeMouse(cb, x-1, y-1, release, false)
}

func decodeMouse(cb, x, y int, release, x10 bool) Event {
	var mod ModMask
	if cb&4 != 0 {
		mod |= ModShift
	}
	if cb&8 != 0 {
		mod |= ModAlt
	}
	if cb&16 != 0 {
		mod |= ModCtrl
	}

	ev := MouseEvent{X: x, Y: y, Mod: mod}

	switch {
	case cb&192 == 192 || cb < 0:
		return nil
	case cb&128 != 0:
		switch cb & 3 {
		case 0:
			ev.Button = MouseButton4
		case 1:
			ev.Button = MouseButton5
		default:
			return nil
		}
	case cb&64 != 0:
		switch cb & 3 {
		case 0:
			ev.Action = MouseWheelUp
		case 1:
			ev.Action = MouseWheelDown
		case 2:
			ev.Action = MouseWheelLeft
		case 3:
			ev.Action = MouseWheelRight
		}
		return ev
	default:
		switch cb & 3 {
		case 0:
			ev.Button = MouseLeft
		case 1:
			ev.Button = MouseMiddle
		case 2:
			ev.Button = MouseRight
		case 3:
			ev.Button = MouseNone
		}
	}

	switch {
	case cb&32 != 0:
		if ev.Button == MouseNone {
			ev.Action = MouseMove
		} else {
			ev.Action = MouseDrag
		}
	case release || (x10 && ev.Button == MouseNone):
		ev.Action = MouseRelease
	default:
		ev.Action = MousePress
	}
	return ev
}

func parseDA1(body string) Event {
	if body == "" {
		return nil
	}
	parts := strings.Split(body, ";")
	if _, err := strconv.Atoi(parts[0]); err != nil {
		return nil
	}
	var ev da1Event
	if len(parts) > 1 {
		ev.Params = make([]int, 0, len(parts)-1)
		for _, part := range parts[1:] {
			if part == "" {
				continue
			}
			if v, err := strconv.Atoi(part); err == nil {
				ev.Params = append(ev.Params, v)
			}
		}
	}
	return ev
}

func parseDECRPM(body string) Event {
	parts := strings.Split(body, ";")
	if len(parts) != 2 {
		return nil
	}
	mode, err1 := strconv.Atoi(parts[0])
	status, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil {
		return nil
	}
	return decrpmEvent{Mode: mode, Status: status}
}

func parseColorSchemeDSR(val string) Event {
	switch val {
	case "1":
		return colorSchemeEvent{Dark: true}
	case "2":
		return colorSchemeEvent{Dark: false}
	default:
		return nil
	}
}

func parseCellSize(body string) Event {
	parts := strings.Split(body, ";")
	if len(parts) != 2 {
		return nil
	}
	h, err1 := strconv.Atoi(parts[0])
	w, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil || w <= 0 || h <= 0 {
		return nil
	}
	return cellSizeEvent{WidthPx: w, HeightPx: h}
}

func parseCursorPosition(params string) (ev cursorPositionEvent, decPrivate bool, ok bool) {
	if strings.HasPrefix(params, "?") {
		decPrivate = true
		params = params[1:]
	}
	idx := strings.IndexByte(params, ';')
	if idx <= 0 || idx >= len(params)-1 || strings.IndexByte(params[idx+1:], ';') >= 0 {
		return cursorPositionEvent{}, false, false
	}
	row, err1 := strconv.Atoi(params[:idx])
	col, err2 := strconv.Atoi(params[idx+1:])
	if err1 != nil || err2 != nil || row <= 0 || col <= 0 {
		return cursorPositionEvent{}, false, false
	}
	return cursorPositionEvent{X: col - 1, Y: row - 1}, decPrivate, true
}
