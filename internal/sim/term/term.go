// Package term is a terminal in memory.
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

// Terminal is a terminal in memory. It records what it is told, and has everything that an [app.Terminal] can have.
type Terminal struct {
	mu        sync.Mutex
	arrived   sync.Cond // Signals input, or the end of it.
	size      style.Size
	resized   chan event.ResizeEvent // Holds the last size that was not received yet.
	caps      app.Capabilities
	raw       bool
	modes     app.Modes
	input     [][]byte // What was pushed and not read yet. Each read returns bytes of one push only.
	closed    bool
	respond   func(written []byte) []byte
	output    strings.Builder
	partial   string // Start of an escape sequence that the next write goes on with.
	title     string
	clipboard string
}

// New returns a terminal of the given size, or of 80 by 24 cells if it is empty.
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

// EnterRaw puts t in raw mode.
func (t *Terminal) EnterRaw() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.raw = true
	return nil
}

// Restore takes t out of raw mode.
func (t *Terminal) Restore() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.raw = false
	return nil
}

// Raw reports whether t is in raw mode.
func (t *Terminal) Raw() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.raw
}

// SetModes puts t in modes.
func (t *Terminal) SetModes(modes app.Modes) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.modes = modes
}

// Modes returns the modes that t is in.
func (t *Terminal) Modes() app.Modes {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.modes
}

// Size returns the number of cells.
func (t *Terminal) Size() (style.Size, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.size, nil
}

// SetSize gives t another size and reports it.
func (t *Terminal) SetSize(size style.Size) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.size = size
	select {
	case <-t.resized:
	default:
	}
	t.resized <- event.ResizeEvent{Size: size} // There is room, as only this method sends.
}

// ResizeCh delivers every new size.
func (t *Terminal) ResizeCh() <-chan event.ResizeEvent {
	return t.resized
}

// Capabilities returns what t can do.
func (t *Terminal) Capabilities() app.Capabilities {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.caps
}

// ApplyCapabilities has t be able to do what caps says.
func (t *Terminal) ApplyCapabilities(caps app.Capabilities) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.caps = caps
}

// PushInput has data be read next.
func (t *Terminal) PushInput(data []byte) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(data) == 0 || t.closed {
		return
	}
	t.input = append(t.input, append([]byte(nil), data...))
	t.arrived.Signal()
}

// TakeInput returns what was pushed and not read yet, one element for each push, and forgets it.
func (t *Terminal) TakeInput() [][]byte {
	t.mu.Lock()
	defer t.mu.Unlock()
	input := t.input
	t.input = nil
	return input
}

// Read reads what was pushed. It returns [io.EOF] when t is closed and nothing is left.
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
		t.arrived.Signal() // For another reader, as there is input left.
	} else {
		t.input = t.input[1:]
	}
	return n, nil
}

// Write records p, and pushes what the function given to [Terminal.Respond] answers.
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

// Respond has fn answer everything that is written.
func (t *Terminal) Respond(fn func(written []byte) []byte) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.respond = fn
}

// Output returns everything that was written since the last [Terminal.TakeOutput].
func (t *Terminal) Output() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.output.String()
}

// TakeOutput returns what [Terminal.Output] does and forgets it.
func (t *Terminal) TakeOutput() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	output := t.output.String()
	t.output.Reset()
	return output
}

// Title returns the title of the window.
func (t *Terminal) Title() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.title
}

// ReadClipboard returns the text on the clipboard.
func (t *Terminal) ReadClipboard() (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.clipboard, nil
}

// WriteClipboard puts text on the clipboard.
func (t *Terminal) WriteClipboard(text string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.clipboard = text
	return nil
}

// Close ends the input of t.
func (t *Terminal) Close() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.closed = true
	t.arrived.Broadcast()
	return nil
}

// follow takes the title and the text for the clipboard out of what is written.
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

// clipboardOf returns the text that the OSC sequence body puts on the clipboard, if it does that. The primary selection
// is not the clipboard, and a question mark asks for the text.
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
