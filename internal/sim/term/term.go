// Package term provides an in-memory [app.Terminal] implementation for tests.
package term

import (
	"encoding/base64"
	"io"
	"strings"
	"sync"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/sim"
	"github.com/lotekrelay/matrix/style"
)

// Terminal is an in-memory [app.Terminal] that records output, state, and simulated input.
// Its methods are safe for concurrent use.
type Terminal struct {
	mu        sync.Mutex
	arrived   sync.Cond // signaled when input is pushed or Terminal is closed
	size      style.Size
	resized   chan event.ResizeEvent // 1-buffered channel holding the latest unread resize event
	caps      app.Capabilities
	raw       bool
	modes     app.Modes
	input     [][]byte // queued input chunks; each Read consumes from at most one chunk
	closed    bool
	respond   func(written []byte) []byte
	output    strings.Builder
	partial   string // incomplete escape sequence carried into the next Write
	title     string
	clipboard string
}

// New returns a [Terminal] with the given size, defaulting to 80x24 if size is empty.
func New(size style.Size) *Terminal {
	if size.Empty() {
		size = style.Size{W: 80, H: 24}
	}
	t := &Terminal{
		size:    size,
		resized: make(chan event.ResizeEvent, 1),
		caps: app.Capabilities{
			ColorProfile:      app.ProfileTrueColor,
			SyncOutput:        true,
			UnicodeCore:       true,
			KittyKeyboard:     true,
			RoundedCaps:       true,
			MouseSGR:          true,
			MouseShapes:       true,
			OSC52:             true,
			OSC8:              true,
			ColorSchemeNotify: true,
		},
	}
	t.arrived.L = &t.mu
	return t
}

// EnterRaw enables raw mode on t.
func (t *Terminal) EnterRaw() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.raw = true
	return nil
}

// Restore disables raw mode on t.
func (t *Terminal) Restore() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.raw = false
	return nil
}

// Raw reports whether t is currently in raw mode.
func (t *Terminal) Raw() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.raw
}

// SetModes records active terminal modes on t.
func (t *Terminal) SetModes(modes app.Modes) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.modes = modes
}

// Modes returns the currently active terminal modes on t.
func (t *Terminal) Modes() app.Modes {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.modes
}

// Size returns the current terminal dimensions in cells.
func (t *Terminal) Size() (style.Size, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.size, nil
}

// SetSize updates the terminal dimensions and queues a resize event, replacing any unread one.
func (t *Terminal) SetSize(size style.Size) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.size = size
	select {
	case <-t.resized:
	default:
	}
	t.resized <- event.ResizeEvent{Size: size} // non-blocking because t.mu serializes all sends
}

// ResizeCh returns the channel delivering resize events from [Terminal.SetSize].
func (t *Terminal) ResizeCh() <-chan event.ResizeEvent {
	return t.resized
}

// Capabilities returns t's configured terminal capabilities.
func (t *Terminal) Capabilities() app.Capabilities {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.caps
}

// ApplyCapabilities replaces t's configured terminal capabilities with caps.
func (t *Terminal) ApplyCapabilities(caps app.Capabilities) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.caps = caps
}

// PushInput enqueues a copy of data to be returned by subsequent [Terminal.Read] calls.
func (t *Terminal) PushInput(data []byte) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(data) == 0 || t.closed {
		return
	}
	t.input = append(t.input, append([]byte(nil), data...))
	t.arrived.Signal()
}

// TakeInput removes and returns all queued unread input chunks in push order.
func (t *Terminal) TakeInput() [][]byte {
	t.mu.Lock()
	defer t.mu.Unlock()
	input := t.input
	t.input = nil
	return input
}

// Read blocks until input is available or t is closed, reading from at most one queued chunk.
// It returns [io.EOF] once t is closed and all queued input has been consumed.
func (t *Terminal) Read(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(p) == 0 {
		return 0, nil
	}
	for len(t.input) == 0 {
		if t.closed {
			return 0, io.EOF
		}
		t.arrived.Wait()
	}
	n := copy(p, t.input[0])
	if n < len(t.input[0]) {
		t.input[0] = t.input[0][n:]
		t.arrived.Signal() // wake another blocked reader for the remaining bytes
	} else {
		t.input = t.input[1:]
	}
	return n, nil
}

// Write appends p to the output buffer, updates OSC state, and pushes any response returned by [Terminal.Respond].
func (t *Terminal) Write(p []byte) (int, error) {
	t.mu.Lock()
	t.output.Write(p)
	t.follow(string(p))
	respond := t.respond
	t.mu.Unlock()
	if respond != nil {
		t.PushInput(respond(p))
	}
	return len(p), nil
}

// Respond registers fn to generate simulated input replies whenever bytes are written to t.
func (t *Terminal) Respond(fn func(written []byte) []byte) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.respond = fn
}

// Output returns all output written since the last [Terminal.TakeOutput].
func (t *Terminal) Output() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.output.String()
}

// TakeOutput returns and clears the buffered terminal output.
func (t *Terminal) TakeOutput() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	output := t.output.String()
	t.output.Reset()
	return output
}

// Title returns the window title last set via OSC 0 or OSC 2.
func (t *Terminal) Title() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.title
}

// ReadClipboard returns the current simulated clipboard contents.
func (t *Terminal) ReadClipboard() (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.clipboard, nil
}

// WriteClipboard sets the simulated clipboard contents to text.
func (t *Terminal) WriteClipboard(text string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.clipboard = text
	return nil
}

// Close marks t's input stream closed and unblocks any waiting [Terminal.Read] calls.
func (t *Terminal) Close() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.closed = true
	t.arrived.Broadcast()
	return nil
}

// follow parses written output for OSC title and clipboard updates, preserving trailing incomplete sequences.
func (t *Terminal) follow(written string) {
	rest := t.partial + written
	for rest != "" {
		seq, n := sim.Next(rest)
		if n == 0 {
			break
		}
		rest = rest[n:]
		if seq.Kind != sim.String || seq.Final != ']' {
			continue
		}
		if title, ok := sim.TitleOf(seq.Body); ok {
			t.title = title
		} else if text, ok := clipboardOf(seq.Body); ok {
			t.clipboard = text
		}
	}
	t.partial = rest
}

// clipboardOf decodes base64 text from an OSC 52 write payload.
// It ignores queries ("?") and targets that omit both 'c' and 's' (such as primary-only "p").
func clipboardOf(body string) (text string, ok bool) {
	args, ok := strings.CutPrefix(body, "52;")
	if !ok {
		return "", false
	}
	targets, data, ok := strings.Cut(args, ";")
	if !ok || data == "?" || targets != "" && !strings.ContainsAny(targets, "cs") {
		return "", false
	}
	decoded, err := base64.StdEncoding.DecodeString(data)
	return string(decoded), err == nil
}
