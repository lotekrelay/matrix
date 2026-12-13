package matrix

import (
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Event is a terminal input event accepted by [Root.Dispatch] ([KeyEvent], [MouseEvent],
// [PasteEvent], or [ResizeEvent]).
type Event interface {
	isInputEvent()
}

type inputEvent = Event

// EventPhase describes where in the capture/target/bubble propagation walk an event currently is.
type EventPhase uint8

// EventPhase constants enumerate DOM-style propagation phases.
const (
	PhaseNone EventPhase = iota
	PhaseCapture
	PhaseTarget
	PhaseBubble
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
// and full Kitty keyboard protocol alternate/base key metadata.
type KeyEvent struct {
	Key           Key
	Rune          rune
	ShiftedRune   rune
	BaseRune      rune
	Text          string
	Mod           ModMask
	Repeat        bool
	Release       bool
	Target        *HostNode
	CurrentTarget *HostNode
	Phase         EventPhase
	TimeStamp     time.Time

	stopped   bool
	prevented bool
}

func (KeyEvent) isInputEvent() {}

// StopPropagation stops the key event from reaching any further node or root key subscriber.
func (k *KeyEvent) StopPropagation() { k.stopped = true }

// PropagationStopped reports whether [KeyEvent.StopPropagation] has been called.
func (k *KeyEvent) PropagationStopped() bool { return k.stopped }

// PreventDefault cancels the runtime's default action (focus cycling, scrolling, Ctrl+Z, or Ctrl+C quit).
func (k *KeyEvent) PreventDefault() { k.prevented = true }

// DefaultPrevented reports whether [KeyEvent.PreventDefault] has been called.
func (k *KeyEvent) DefaultPrevented() bool { return k.prevented }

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
		alt.Rune = k.BaseRune
		if strings.EqualFold(alt.String(), canon) {
			return true
		}
	}
	return false
}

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
	X, Y           int
	LocalX, LocalY int
	Button         MouseButton
	Action         MouseAction
	Mod            ModMask
	Target         *HostNode
	CurrentTarget  *HostNode
	Phase          EventPhase
	TimeStamp      time.Time

	stopped   bool
	prevented bool
}

func (MouseEvent) isInputEvent() {}

// StopPropagation stops the mouse event from reaching any further node.
func (e *MouseEvent) StopPropagation() { e.stopped = true }

// PropagationStopped reports whether [MouseEvent.StopPropagation] has been called.
func (e *MouseEvent) PropagationStopped() bool { return e.stopped }

// PreventDefault cancels the runtime's default action for the mouse event.
func (e *MouseEvent) PreventDefault() { e.prevented = true }

// DefaultPrevented reports whether [MouseEvent.PreventDefault] has been called.
func (e *MouseEvent) DefaultPrevented() bool { return e.prevented }

// FocusEvent reports keyboard focus moving onto ([Props.OnFocus]) or off ([Props.OnBlur]) a node.
// RelatedTarget is the node focus came from or moved to.
type FocusEvent struct {
	Target        *HostNode
	CurrentTarget *HostNode
	RelatedTarget *HostNode
	Phase         EventPhase
	TimeStamp     time.Time

	stopped   bool
	prevented bool
}

// StopPropagation stops the focus event from reaching any further node.
func (e *FocusEvent) StopPropagation() { e.stopped = true }

// PropagationStopped reports whether [FocusEvent.StopPropagation] has been called.
func (e *FocusEvent) PropagationStopped() bool { return e.stopped }

// PreventDefault marks the focus event's default action as canceled.
func (e *FocusEvent) PreventDefault() { e.prevented = true }

// DefaultPrevented reports whether [FocusEvent.PreventDefault] has been called.
func (e *FocusEvent) DefaultPrevented() bool { return e.prevented }

// PasteEvent carries text delivered via terminal bracketed paste mode (including dropped file paths).
type PasteEvent struct {
	Text          string
	Target        *HostNode
	CurrentTarget *HostNode
	Phase         EventPhase
	TimeStamp     time.Time

	stopped   bool
	prevented bool
}

func (PasteEvent) isInputEvent() {}

// StopPropagation stops the paste event from reaching any further node.
func (e *PasteEvent) StopPropagation() { e.stopped = true }

// PropagationStopped reports whether [PasteEvent.StopPropagation] has been called.
func (e *PasteEvent) PropagationStopped() bool { return e.stopped }

// PreventDefault marks the paste event's default action as canceled.
func (e *PasteEvent) PreventDefault() { e.prevented = true }

// DefaultPrevented reports whether [PasteEvent.PreventDefault] has been called.
func (e *PasteEvent) DefaultPrevented() bool { return e.prevented }

// ResizeEvent is emitted whenever the terminal viewport dimensions change (or after SIGCONT resume).
type ResizeEvent struct {
	Width, Height int
	Resumed       bool
}

func (ResizeEvent) isInputEvent() {}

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

// ParseDroppedPaths extracts existing regular file paths from pasted text delivered when files
// are dragged and dropped onto a terminal (handling shell-quoted tokens, file:// URIs, and
// leading ~ home directory expansion).
func ParseDroppedPaths(text string) []string {
	var out []string
	for _, word := range splitShellWords(text) {
		if u, err := url.Parse(word); err == nil && u.Scheme == "file" {
			word = fileURIPath(u.Path)
		}
		word = expandUserHome(strings.TrimSpace(word))
		if word == "" {
			continue
		}
		if info, err := os.Stat(word); err == nil && !info.IsDir() {
			out = append(out, word)
		}
	}
	return out
}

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
