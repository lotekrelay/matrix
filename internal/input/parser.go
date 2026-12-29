// Package input parses terminal byte streams into input events and protocol replies.
package input

import (
	"bytes"
	"time"
	"unicode/utf8"

	"github.com/lotekrelay/matrix/event"
)

// EscapeTimeout is the duration to wait for trailing bytes of an ambiguous escape sequence before calling [Parser.Flush].
const EscapeTimeout = 25 * time.Millisecond

const (
	maxString    = 4096    // Maximum byte length for non-clipboard OSC/DCS/APC replies.
	maxClipboard = 1 << 20 // Maximum byte length for OSC 52 clipboard replies.
	maxPaste     = 1 << 20 // Maximum text size per bracketed-paste ClipboardEvent.
	maxCSI       = 128     // Maximum byte length for a CSI sequence.
	keepBuffer   = 4096    // Maximum buffer capacity retained after draining.
	keepPaste    = 64 << 10
)

// If a bracketed paste receives no data for pasteStall and is followed by at most pasteStallChunk bytes
// without an end marker, assume the terminal dropped the end marker and treat the new bytes as typed input.
const (
	pasteStall      = time.Second
	pasteStallChunk = 64
)

// lineEndWindow is the maximum delay after a trailing \r for a standalone \n to be treated as part of a CRLF line ending.
const lineEndWindow = 15 * time.Millisecond

const (
	pasteStartSeq = "\x1b[200~"
	pasteEndSeq   = "\x1b[201~"
)

// Parser decodes a terminal input byte stream into events and protocol replies.
// The zero value is ready to use and is not safe for concurrent access.
//
// Returned messages appear in input order and have one of the following types:
//   - [*event.KeyEvent], [*event.MouseEvent], [*event.WheelEvent], and [*event.ClipboardEvent] (for bracketed pastes),
//     each with TimeStamp set. Large pastes are split across multiple clipboard events. Wheel events report a delta of
//     one cell per notch; mouse click counting is left to the caller.
//   - [LineFeed] for a raw \n byte (unless Piped is true, in which case it emits an Enter key event).
//   - [WindowFocus] for terminal focus changes.
//   - Query replies: [DeviceAttributes], [ModeReport], [TerminalName], [KeyboardFlags], [GraphicsReply],
//     [ForegroundColor], [BackgroundColor], [CursorColor], [ColorScheme], [CellSize], [CursorPosition], and [Clipboard].
//
// Unrecognized sequences are discarded.
type Parser struct {
	// Piped indicates that input comes from a file or pipe, so \n is decoded directly as Enter.
	Piped bool

	// CursorQueries returns the number of outstanding cursor-position queries.
	// Because top-row CSI R replies collide with modified F3 keys, they are decoded as
	// [CursorPosition] only while queries are pending. It may be nil.
	// It is called during [Parser.Feed] before the caller processes replies returned by that same call;
	// Parser tracks replies already parsed within the call and the caller decrements its count on receipt.
	CursorQueries func() int

	buf     []byte
	skip    skipKind // Active discard mode for an oversized sequence.
	replies int      // CursorPosition replies emitted during the current parse call.

	inPaste    bool
	paste      bytes.Buffer
	pasteSplit bool      // Whether at least one chunk of the current paste was already emitted.
	pasteAt    time.Time // Timestamp of the last chunk received during a paste.

	// returnAt records when a trailing \r was seen so a following \n can be collapsed as CRLF.
	returnAt time.Time

	// flushed holds a reply-starting prefix that Flush already emitted as a key.
	// If subsequent bytes arrive, the prefix is prepended back into buf (with length restored)
	// so a split terminal reply can still be decoded.
	flushed  []byte
	restored int
}

// Feed appends data read at time at to the parser buffer and returns all complete messages.
func (p *Parser) Feed(data []byte, at time.Time) []any {
	return p.parse(data, at, false)
}

// Flush resolves any pending ambiguous escape prefix (such as a lone ESC) as key events.
// Call Flush after [Parser.Pending] remains true for [EscapeTimeout], and at EOF.
func (p *Parser) Flush(at time.Time) []any {
	return p.parse(nil, at, true)
}

// Pending reports whether the buffer holds an ambiguous prefix that could be either a key or the start of a longer sequence.
func (p *Parser) Pending() bool {
	if p.inPaste || p.skip != skipNone {
		return false
	}
	return p.restored > 0 || ambiguous(p.buf)
}

func (p *Parser) parse(data []byte, at time.Time, flush bool) []any {
	var out []any
	p.replies = 0
	if len(data) > 0 {
		data = p.trimLineEnd(data, at)
	}
	if len(data) > 0 {
		out = p.take(data, at)
	}
	var flushed []byte
	if flush && p.restored == 0 && !p.inPaste && p.skip == skipNone && startsReply(p.buf) {
		flushed = bytes.Clone(p.buf)
	}
	for more := true; more && len(p.buf) > 0; {
		switch {
		case p.restored > 0:
			out, more = p.parseRestored(out, at, flush)
		case p.skip != skipNone:
			more = p.skipRest()
		case p.inPaste:
			out, more = p.parsePaste(out)
		default:
			out, more = p.parseNext(out, at, flush)
		}
	}
	if len(p.buf) == 0 {
		if flushed != nil {
			p.flushed = flushed
		}
		if cap(p.buf) > keepBuffer {
			p.buf = nil
		}
	}
	stamp(out, at)
	return out
}

// trimLineEnd strips a leading \n that completes a CRLF split across two Feed calls.
func (p *Parser) trimLineEnd(data []byte, at time.Time) []byte {
	if p.returnAt.IsZero() {
		return data
	}
	if data[0] == '\n' && (p.Piped || at.Sub(p.returnAt) <= lineEndWindow) {
		data = data[1:]
	}
	p.returnAt = time.Time{}
	return data
}

// take appends data to buf, restoring any flushed reply prefix and ending a stalled paste.
func (p *Parser) take(data []byte, at time.Time) (out []any) {
	if len(p.flushed) > 0 && len(p.buf) == 0 {
		p.buf = append(p.buf, p.flushed...)
		p.restored = len(p.flushed)
	}
	p.flushed = nil
	stalled := p.inPaste && len(data) <= pasteStallChunk && at.Sub(p.pasteAt) >= pasteStall
	kept := len(p.buf)
	p.buf = append(p.buf, data...)
	if stalled && !bytes.Contains(p.buf, []byte(pasteEndSeq)) {
		p.paste.Write(p.buf[:kept])
		p.buf = p.buf[kept:]
		out = p.endPaste(out)
	}
	p.pasteAt = at
	return out
}

// parseRestored retries parsing a previously flushed prefix combined with new bytes, accepting only a terminal reply.
func (p *Parser) parseRestored(out []any, at time.Time, flush bool) (_ []any, more bool) {
	msg, n := parseEscape(p.buf, flush, p.wantsCursor())
	if n == 0 && !flush {
		return out, false
	}
	if n <= p.restored || !isReply(msg) {
		n, msg = p.restored, nil
	}
	p.restored = 0
	p.buf = p.buf[n:]
	return p.emit(out, msg, at), true
}

func (p *Parser) parseNext(out []any, at time.Time, flush bool) (_ []any, more bool) {
	var msg any
	var n int
	if p.buf[0] == esc {
		msg, n = parseEscape(p.buf, flush, p.wantsCursor())
	} else {
		msg, n = parseTyped(p.buf, 0)
	}
	if n == 0 {
		return out, false
	}
	last := p.buf[n-1]
	p.buf = p.buf[n:]
	if last == '\r' {
		// Collapse a following \n into the same CRLF Enter event.
		if len(p.buf) == 0 {
			p.returnAt = at
		} else if p.buf[0] == '\n' {
			p.buf = p.buf[1:]
		}
	}
	return p.emit(out, msg, at), true
}

// emit handles internal parser directives (pasteStart, overflow) or appends msg to out.
func (p *Parser) emit(out []any, msg any, at time.Time) []any {
	switch msg := msg.(type) {
	case nil:
		return out
	case pasteStart:
		p.inPaste = true
		p.pasteAt = at
		return out
	case overflow:
		p.skip = msg.rest
		return out
	case CursorPosition:
		p.replies++
	case LineFeed:
		if p.Piped {
			return append(out, msg.Enter())
		}
	}
	return append(out, msg)
}

func (p *Parser) wantsCursor() bool {
	return p.CursorQueries != nil && p.CursorQueries() > p.replies
}

// pasteStart is an internal sentinel indicating the start of a bracketed paste.
type pasteStart struct{}

func (p *Parser) parsePaste(out []any) (_ []any, more bool) {
	end := bytes.Index(p.buf, []byte(pasteEndSeq))
	if start := bytes.Index(p.buf, []byte(pasteStartSeq)); start >= 0 && (end < 0 || start < end) {
		// A nested paste start implies the previous paste end marker was lost.
		p.paste.Write(p.buf[:start])
		p.buf = p.buf[start:]
		return p.endPaste(out), true
	}
	if end >= 0 {
		p.paste.Write(p.buf[:end])
		p.buf = p.buf[end+len(pasteEndSeq):]
		return p.endPaste(out), true
	}
	// Keep up to len(pasteEndSeq)-1 trailing bytes in case they begin a paste marker.
	if cut := len(p.buf) - (len(pasteEndSeq) - 1); cut > 0 {
		p.paste.Write(p.buf[:cut])
		p.buf = p.buf[cut:]
	}
	return p.splitPaste(out), false
}

// splitPaste flushes full maxPaste-sized chunks while keeping UTF-8 runes and CRLF pairs intact.
func (p *Parser) splitPaste(out []any) []any {
	for p.paste.Len() > maxPaste {
		data := p.paste.Bytes()
		cut := maxPaste
		for cut > maxPaste-utf8.UTFMax && !utf8.RuneStart(data[cut]) {
			cut--
		}
		if !utf8.RuneStart(data[cut]) {
			cut = maxPaste
		}
		if data[cut-1] == '\r' {
			cut--
		}
		out = append(out, &event.ClipboardEvent{Text: string(data[:cut])})
		p.paste.Next(cut)
		p.pasteSplit = true
	}
	return out
}

// endPaste flushes the remaining paste text and resets paste state, emitting an empty event for empty pastes.
func (p *Parser) endPaste(out []any) []any {
	out = p.splitPaste(out)
	if p.paste.Len() > 0 || !p.pasteSplit {
		out = append(out, &event.ClipboardEvent{Text: p.paste.String()})
	}
	p.inPaste, p.pasteSplit = false, false
	if p.paste.Cap() > keepPaste {
		p.paste = bytes.Buffer{}
	} else {
		p.paste.Reset()
	}
	return out
}

// skipKind identifies the terminator rule used when discarding an oversized sequence.
type skipKind uint8

const (
	skipNone skipKind = iota
	skipOSC
	skipString
	skipCSI
)

// overflow is an internal sentinel that switches the parser into discard mode for an oversized sequence.
type overflow struct{ rest skipKind }

// skipRest discards bytes through the end of an oversized sequence and reports whether the terminator was found.
func (p *Parser) skipRest() (more bool) {
	n, done := p.skip.end(p.buf)
	p.buf = p.buf[n:]
	if done {
		p.skip = skipNone
	}
	return done
}

// end returns the number of bytes in b belonging to an oversized sequence of kind k and whether it terminated.
func (k skipKind) end(b []byte) (n int, done bool) {
	for i, c := range b {
		switch {
		case k == skipCSI && c >= 0x40 && c <= 0x7e:
			return i + 1, true
		case c == '\a' && k == skipOSC:
			return i + 1, true
		case c == esc && k != skipCSI:
			if i+1 == len(b) {
				return i, false
			}
			if b[i+1] == '\\' {
				return i + 2, true
			}
			return i, true
		case c < 0x20 || c == 0x7f || c > 0x7f && k == skipCSI:
			// Control bytes do not occur inside replies; stop discarding before this byte.
			return i, true
		}
	}
	return len(b), false
}

func stamp(out []any, at time.Time) {
	for _, msg := range out {
		switch msg := msg.(type) {
		case *event.KeyEvent:
			msg.TimeStamp = at
		case *event.MouseEvent:
			msg.TimeStamp = at
		case *event.WheelEvent:
			msg.TimeStamp = at
		case *event.ClipboardEvent:
			msg.TimeStamp = at
		case LineFeed:
			msg.Key.TimeStamp = at
		}
	}
}
