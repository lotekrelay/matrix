package matrix

import (
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Event is a terminal input event accepted by [Root.Dispatch] ([KeyEvent], [MouseEvent],
// [PasteEvent], or [ResizeEvent]).
type Event interface {
	isInputEvent()
}

// EventPhase describes where in the capture/target/bubble propagation walk an event currently is.
type EventPhase uint8

// EventPhase constants enumerate DOM-style propagation phases.
const (
	PhaseNone EventPhase = iota
	PhaseCapture
	PhaseTarget
	PhaseBubble
)

// KeyPhase picks which key events that reach the root a [UseKey] subscriber receives.
type KeyPhase uint8

// KeyPhase constants enumerate the phases of [UseKey].
const (
	KeyPhaseBubble  KeyPhase = iota // Presses the focused element let through.
	KeyPhaseCapture                 // Presses before the focused element handles them, so an application-wide shortcut can take a key a text field would edit with.
	KeyPhaseRelease                 // Releases the focused element let through.
)

// ModMask is a bitmask of active keyboard or mouse modifier keys.
type ModMask uint8

// ModMask flags identify active keyboard or mouse modifier keys.
const (
	ModNone  ModMask = 0
	ModShift ModMask = 1 << iota
	ModAlt
	ModCtrl
	ModSuper
)

// Has reports whether all modifier bits in m are present in mm.
func (mm ModMask) Has(m ModMask) bool { return mm&m == m }

// Key identifies a logical keyboard key in a [KeyEvent].
type Key uint16

// Key constants enumerate logical keyboard keys parsed from terminal input.
const (
	KeyUnknown Key = iota
	KeyRune
	KeyEnter
	KeyTab
	KeyBackTab
	KeyBackspace
	KeyEscape
	KeySpace
	KeyUp
	KeyDown
	KeyLeft
	KeyRight
	KeyHome
	KeyEnd
	KeyPageUp
	KeyPageDown
	KeyInsert
	KeyDelete
	KeyF1
	KeyF2
	KeyF3
	KeyF4
	KeyF5
	KeyF6
	KeyF7
	KeyF8
	KeyF9
	KeyF10
	KeyF11
	KeyF12
	KeyF13
	KeyF14
	KeyF15
	KeyF16
	KeyF17
	KeyF18
	KeyF19
	KeyF20
	KeyF21
	KeyF22
	KeyF23
	KeyF24
)

// KeyEvent represents a keyboard press, repeat, or release event with capture/bubble propagation
// and Kitty keyboard protocol alternate/base key metadata.
type KeyEvent struct {
	Key         Key     // Logical keyboard key.
	Rune        rune    // Decoded Unicode character for [KeyRune] events.
	ShiftedRune rune    // Shifted character reported by the Kitty keyboard protocol, if any.
	BaseRune    rune    // Unshifted base-layout character reported by the Kitty keyboard protocol, if any.
	Text        string  // Associated UTF-8 text reported by the Kitty keyboard protocol, if any.
	Mod         ModMask // Active keyboard modifier keys.
	Repeat      bool    // Whether the event is an auto-repeat press.
	Release     bool    // Whether the event reports a key release.

	lineFeed bool // Read as a \n byte: Ctrl+J, or the end of a line in text that was not typed.

	Propagation
}

// typed returns the text that the key enters in a text field, or "" if it enters none.
func (k *KeyEvent) typed() string {
	if k.Key != KeyRune && k.Key != KeySpace && k.Key != KeyUnknown {
		return ""
	}
	plain := k.Mod&^ModShift == 0
	if k.Text != "" {
		// Option and AltGr reach further characters of a key. The Alt of a shortcut leaves its text as it is.
		composed := k.Mod&(ModAlt|ModSuper) == ModAlt && !strings.EqualFold(k.Text, string(k.Rune)) && k.Text != string(k.ShiftedRune)
		if plain || composed {
			return k.Text
		}
		return ""
	}
	switch {
	case !plain:
	case k.Key == KeySpace:
		return " "
	case k.Key != KeyRune || k.Rune == 0 || unicode.IsControl(k.Rune):
	case !k.Mod.Has(ModShift):
		return string(k.Rune)
	case k.ShiftedRune != 0:
		return string(k.ShiftedRune)
	default:
		return string(unicode.ToUpper(k.Rune))
	}
	return ""
}

// String formats the key event in canonical shortcut notation (e.g. "ctrl+k", "shift+tab", "f12").
func (k KeyEvent) String() string {
	var parts []string
	if k.Mod.Has(ModCtrl) {
		parts = append(parts, "ctrl")
	}
	if k.Mod.Has(ModAlt) {
		parts = append(parts, "alt")
	}
	if k.Mod.Has(ModSuper) {
		parts = append(parts, "super")
	}

	if t := []rune(k.typed()); k.Key == KeyRune && k.Mod&^ModShift == 0 && len(t) == 1 {
		k.Rune = t[0]
	}
	isUpperASCII := k.Key == KeyRune && k.Rune >= 'A' && k.Rune <= 'Z'
	if k.Key != KeyBackTab {
		if isUpperASCII {
			parts = append(parts, "shift")
		} else if k.Mod.Has(ModShift) {
			if k.Key != KeyRune || (k.Rune >= 'a' && k.Rune <= 'z') || k.Mod&(ModCtrl|ModAlt|ModSuper) != 0 {
				parts = append(parts, "shift")
			}
		}
	}

	var name string
	switch {
	case k.Key == KeyRune:
		if isUpperASCII {
			name = string(k.Rune + ('a' - 'A'))
		} else {
			name = string(k.Rune)
		}
	case k.Key == KeyEnter:
		name = "enter"
	case k.Key == KeyTab:
		name = "tab"
	case k.Key == KeyBackTab:
		parts = append(parts, "shift")
		name = "tab"
	case k.Key == KeyBackspace:
		name = "backspace"
	case k.Key == KeyEscape:
		name = "esc"
	case k.Key == KeySpace:
		name = "space"
	case k.Key == KeyUp:
		name = "up"
	case k.Key == KeyDown:
		name = "down"
	case k.Key == KeyLeft:
		name = "left"
	case k.Key == KeyRight:
		name = "right"
	case k.Key == KeyHome:
		name = "home"
	case k.Key == KeyEnd:
		name = "end"
	case k.Key == KeyPageUp:
		name = "pgup"
	case k.Key == KeyPageDown:
		name = "pgdown"
	case k.Key == KeyInsert:
		name = "insert"
	case k.Key == KeyDelete:
		name = "delete"
	case k.Key >= KeyF1 && k.Key <= KeyF24:
		name = "f" + strconv.Itoa(int(k.Key-KeyF1)+1)
	default:
		name = "unknown"
	}
	parts = append(parts, name)
	return strings.Join(parts, "+")
}

// Matches reports whether the key event matches a canonical shortcut pattern (case-insensitive,
// except single uppercase ASCII letters which match "shift+<letter>").
func (k KeyEvent) Matches(pattern string) bool {
	p := strings.TrimSpace(pattern)
	if p == "" {
		return false
	}
	if len(p) == 1 && p[0] >= 'A' && p[0] <= 'Z' {
		return k.String() == "shift+"+string(p[0]+('a'-'A'))
	}
	canon := canonicalizeKeyPattern(p)
	if strings.EqualFold(k.String(), canon) {
		return true
	}
	if k.BaseRune != 0 && k.BaseRune != k.Rune {
		alt := k
		alt.Rune, alt.ShiftedRune, alt.Text = k.BaseRune, 0, ""
		if strings.EqualFold(alt.String(), canon) {
			return true
		}
	}
	return false
}

// MouseButton identifies which physical mouse button was pressed or released.
type MouseButton uint8

// MouseButton constants identify physical mouse buttons in [MouseEvent].
const (
	MouseNone MouseButton = iota
	MouseLeft
	MouseMiddle
	MouseRight
	MouseButton4
	MouseButton5
)

// MouseAction identifies the pointer action in a [MouseEvent].
type MouseAction uint8

// MouseAction constants describe pointer event actions in [MouseEvent].
const (
	MousePress MouseAction = iota
	MouseRelease
	MouseMove
	MouseDrag
	MouseWheelUp
	MouseWheelDown
	MouseWheelLeft
	MouseWheelRight
)

// MouseEvent represents a pointer gesture in 0-based terminal cell coordinates alongside
// current-target local coordinates and capture/bubble propagation state.
type MouseEvent struct {
	X, Y           int         // 0-based terminal viewport cell coordinates.
	LocalX, LocalY int         // 0-based cell coordinates relative to CurrentTarget.
	Button         MouseButton // Physical mouse button involved in the gesture.
	Action         MouseAction // Pointer action (press, release, move, drag, or wheel).
	Mod            ModMask     // Active keyboard modifier keys.
	Clicks         int         // How many times in a row Button was pressed on the same cell: 2 for a double click. The runtime sets it on presses and on the drags, release and click that follow.

	Propagation
}

// FocusEvent reports keyboard focus moving onto ([Props.OnFocus]) or off ([Props.OnBlur]) a node.
type FocusEvent struct {
	RelatedTarget *HostNode // Node focus moved from or moved to.

	Propagation
}

// PasteEvent carries text delivered via terminal bracketed paste mode (including dropped file paths).
type PasteEvent struct {
	Text string // Pasted text payload.

	Propagation
}

// ResizeEvent is emitted whenever the terminal viewport dimensions change (or after SIGCONT resume).
type ResizeEvent struct {
	Width, Height int  // New terminal viewport dimensions in cells.
	Resumed       bool // Whether the resize follows a SIGCONT or [Root.RestoreTerminal] resume.
}

// DroppedPath describes an existing file or directory extracted from terminal drag-and-drop paste text.
type DroppedPath struct {
	Path  string // Cleaned path on disk.
	IsDir bool   // True when Path refers to a directory.
}

// ParseDroppedPaths extracts the existing files and directories named in pasted text, which is
// how a terminal delivers files dragged and dropped onto it (handling shell-quoted tokens,
// file:// URIs, and leading ~ home directory expansion).
func ParseDroppedPaths(text string) []DroppedPath {
	var out []DroppedPath
	for _, word := range splitShellWords(text) {
		if u, err := url.Parse(word); err == nil && u.Scheme == "file" {
			word = fileURIPath(u.Path)
		}
		word = expandUserHome(strings.TrimSpace(word))
		if word == "" {
			continue
		}
		cleaned := filepath.Clean(word)
		if info, err := os.Stat(cleaned); err == nil {
			out = append(out, DroppedPath{
				Path:  cleaned,
				IsDir: info.IsDir(),
			})
		}
	}
	return out
}

// releasesLeft reports whether a release ends a press of the left button. A terminal without
// SGR mouse reporting does not say which button was released, so that counts too.
func (e MouseEvent) releasesLeft() bool { return e.Button == MouseLeft || e.Button == MouseNone }

// Propagation is the part every event shares: which node it is for and where its walk through the
// tree is. The runtime fills it in.
type Propagation struct {
	Target        *HostNode  // Deepest node receiving the event: the node hit, focused, or gaining or losing focus.
	CurrentTarget *HostNode  // Node whose handler is currently executing.
	Phase         EventPhase // Current capture, target, or bubble propagation phase.
	TimeStamp     time.Time  // Time the event was dispatched.

	stopped   bool
	prevented bool
}

func (p *Propagation) propagation() *Propagation { return p }

// StopPropagation stops the event from reaching any further node or subscriber.
func (p *Propagation) StopPropagation() { p.stopped = true }

// PropagationStopped reports whether StopPropagation has been called.
func (p *Propagation) PropagationStopped() bool { return p.stopped }

// PreventDefault cancels what the runtime does with the event after its handlers: a mouse press
// focuses the element it hits, the wheel scrolls, and keys move the focus, scroll, suspend or
// interrupt.
func (p *Propagation) PreventDefault() { p.prevented = true }

// consume keeps the event from everything after the handler that acted on it.
func (p *Propagation) consume() { p.stopped, p.prevented = true, true }

// DefaultPrevented reports whether PreventDefault has been called.
func (p *Propagation) DefaultPrevented() bool { return p.prevented }

// wheel returns which way a wheel event scrolls sideways, -1 or 1, or by how many rows it scrolls. With
// Shift the wheel goes sideways.
func (e *MouseEvent) wheel() (dirX, rows int) {
	switch e.Action {
	case MouseWheelUp:
		rows = -wheelStep
	case MouseWheelDown:
		rows = wheelStep
	case MouseWheelLeft:
		dirX = -1
	case MouseWheelRight:
		dirX = 1
	}
	if rows != 0 && e.Mod.Has(ModShift) {
		return rows / wheelStep, 0
	}
	return dirX, rows
}

func (k KeyEvent) isInputEvent()  {}
func (MouseEvent) isInputEvent()  {}
func (PasteEvent) isInputEvent()  {}
func (ResizeEvent) isInputEvent() {}

func canonicalizeKeyPattern(p string) string {
	idx := strings.LastIndexByte(p, '+')
	prefix := ""
	tail := p
	if idx >= 0 && idx < len(p)-1 {
		prefix = p[:idx+1]
		tail = p[idx+1:]
	}
	switch strings.ToLower(tail) {
	case "escape":
		return prefix + "esc"
	case "return":
		return prefix + "enter"
	case "pageup":
		return prefix + "pgup"
	case "pgdn", "pagedown":
		return prefix + "pgdown"
	case "del":
		return prefix + "delete"
	case "ins":
		return prefix + "insert"
	case "backtab":
		if prefix == "" {
			return "shift+tab"
		}
		return prefix + "tab"
	}
	return p
}

type windowFocusEvent struct {
	Focused bool
}

func (windowFocusEvent) isInputEvent() {}

type clipboardEvent struct {
	Text    string
	Primary bool
}

func (clipboardEvent) isInputEvent() {}

type foregroundColorEvent struct {
	Color Color
}

func (foregroundColorEvent) isInputEvent() {}

const backslashEscapes = os.PathSeparator != '\\'

func fileURIPath(path string) string {
	if os.PathSeparator == '\\' && len(path) >= 3 && path[0] == '/' && path[2] == ':' {
		return filepath.FromSlash(path[1:])
	}
	return path
}

func expandUserHome(path string) string {
	if rest, ok := strings.CutPrefix(path, "~"); ok && (rest == "" || rest[0] == '/' || rest[0] == os.PathSeparator) {
		if home, err := os.UserHomeDir(); err == nil {
			return home + rest
		}
	}
	return path
}

func splitShellWords(text string) []string {
	var words []string
	var cur strings.Builder
	var quote rune
	started, escaped := false, false
	flush := func() {
		if started {
			words = append(words, cur.String())
		}
		cur.Reset()
		started = false
	}
	for _, r := range text {
		switch {
		case escaped:
			cur.WriteRune(r)
			escaped = false
		case backslashEscapes && r == '\\' && quote != '\'':
			escaped, started = true, true
		case quote != 0 && r == quote:
			quote = 0
		case quote != 0:
			cur.WriteRune(r)
		case r == '\'' || r == '"':
			quote, started = r, true
		case r == ' ' || r == '\t' || r == '\n' || r == '\r':
			flush()
		default:
			cur.WriteRune(r)
			started = true
		}
	}
	flush()
	return words
}
