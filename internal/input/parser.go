// Package input turns the bytes that a terminal sends into events and replies.
package input

import (
	"bytes"
	"time"
	"unicode/utf8"

	"github.com/lotekrelay/matrix/event"
)

// EscapeTimeout is how long to wait for the rest of an escape sequence before [Parser.Flush].
const EscapeTimeout = 25 * time.Millisecond

const (
	maxString    = 4096    // Longest reply, but for the clipboard.
	maxClipboard = 1 << 20 // Longest reply with the clipboard.
	maxPaste     = 1 << 20 // Longest text in one event of a paste.
	maxCSI       = 128     // Longest control sequence.
	keepBuffer   = 4096    // Largest buffer to keep once it is empty.
	keepPaste    = 64 << 10
)

// A paste that receives nothing for pasteStall and then no more than pasteStallChunk bytes, without its end among them,
// was never ended by the terminal: it is over, and the new bytes are typed.
const (
	pasteStall      = time.Second
	pasteStallChunk = 64
)

// lineEndWindow is how soon a \n that is read by itself follows the \r of the same line end. A person takes longer from
// Enter to Ctrl+J.
const lineEndWindow = 15 * time.Millisecond

const (
	pasteStartSeq = "\x1b[200~"
	pasteEndSeq   = "\x1b[201~"
)

// Parser reads the input of a terminal. The zero value is ready to use, by one goroutine at a time.
//
// The messages it returns are, in the order of the input:
//   - [*event.KeyEvent], [*event.MouseEvent], [*event.WheelEvent] and, for pasted text, [*event.ClipboardEvent], with
//     their TimeStamp set. A very long paste is several events. A wheel event moves by one cell per notch. The Clicks
//     of a mouse event are left to the caller.
//   - [LineFeed] for a \n byte.
//   - [WindowFocus].
//   - Replies to queries: [DeviceAttributes], [ModeReport], [TerminalName], [KeyboardFlags], [GraphicsReply],
//     [ForegroundColor], [BackgroundColor], [CursorColor], [ColorScheme], [CellSize], [CursorPosition] and [Clipboard].
//
// Sequences that mean none of these are dropped.
type Parser struct {
	// Piped says that the input is a file or a pipe, where \n ends a line and is Enter at once.
	Piped bool

	// CursorQueries returns how many queries for the cursor position have yet to be answered. The reply from the top
	// row is the same as F3 with modifiers, and is only taken for a reply if there are any. It may be nil. It is called
	// while parsing, and is not to know of replies that the same call to Feed finds. The caller counts down when it
	// gets them.
	CursorQueries func() int

	buf     []byte
	skip    skipKind // What is left of a string that was too long.
	replies int      // Cursor positions returned by the running call.

	inPaste    bool
	paste      bytes.Buffer
	pasteSplit bool      // Part of the paste was returned already.
	pasteAt    time.Time // When the paste last received bytes.

	// returnAt is when a \r at the end of all input so far came. A \n that comes next belongs to it.
	returnAt time.Time

	// flushed is the start of a sequence that Flush has returned as a key. If the next bytes complete it to a reply, it
	// was one, split by a slow connection. For that it is put back ahead of them, as the first restored bytes of buf.
	flushed  []byte
	restored int
}

// Feed returns the messages in data, which was read at the given time, together with what is left from before.
func (p *Parser) Feed(data []byte, at time.Time) []any {
	return p.parse(data, at, false)
}

// Flush returns the start of an escape sequence, such as a lone escape byte, as the keys it is if nothing follows. It
// is to be called when [Parser.Pending] has been true for [EscapeTimeout], and at the end of the input.
func (p *Parser) Flush(at time.Time) []any {
	return p.parse(nil, at, true)
}

// Pending reports whether the input so far ends with what is either a key or the start of an escape sequence.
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

// trimLineEnd takes a \n off data if it is the second half of a line end.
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

// take adds data to the buffer.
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

// parseRestored parses the bytes behind those that Flush has returned already, which count again only for a reply.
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

// parseNext parses one key or sequence at the start of the buffer.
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
		// A \n right behind it is part of the same Enter.
		if len(p.buf) == 0 {
			p.returnAt = at
		} else if p.buf[0] == '\n' {
			p.buf = p.buf[1:]
		}
	}
	return p.emit(out, msg, at), true
}

// emit adds msg to out, or does what it says if it is for the parser.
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

// pasteStart is the mark ahead of pasted text.
type pasteStart struct{}

func (p *Parser) parsePaste(out []any) (_ []any, more bool) {
	end := bytes.Index(p.buf, []byte(pasteEndSeq))
	if start := bytes.Index(p.buf, []byte(pasteStartSeq)); start >= 0 && (end < 0 || start < end) {
		// A new paste began, so the terminal has never ended this one.
		p.paste.Write(p.buf[:start])
		p.buf = p.buf[start:]
		return p.endPaste(out), true
	}
	if end >= 0 {
		p.paste.Write(p.buf[:end])
		p.buf = p.buf[end+len(pasteEndSeq):]
		return p.endPaste(out), true
	}
	// The last bytes may be the first ones of a mark.
	if cut := len(p.buf) - (len(pasteEndSeq) - 1); cut > 0 {
		p.paste.Write(p.buf[:cut])
		p.buf = p.buf[cut:]
	}
	return p.splitPaste(out), false
}

// splitPaste returns text of a long paste ahead of its end.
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

// endPaste returns the rest of the paste. One without any text is an event as well.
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

// skipKind is a kind of string that was too long, by how it ends.
type skipKind uint8

const (
	skipNone skipKind = iota
	skipOSC
	skipString
	skipCSI
)

// overflow has the parser drop the rest of a string.
type overflow struct{ rest skipKind }

// skipRest drops bytes up to the end of the string that was too long, and reports whether that was there.
func (p *Parser) skipRest() (more bool) {
	n, done := p.skip.end(p.buf)
	p.buf = p.buf[n:]
	if done {
		p.skip = skipNone
	}
	return done
}

// end returns how many bytes of b belong to a string of kind k, and whether it ends there.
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
			// No reply has such a byte, so all of it was typed. This is the first key that cannot belong to it.
			return i, true
		}
	}
	return len(b), false
}

// stamp sets the time of all events in out.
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
