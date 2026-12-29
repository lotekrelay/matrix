package harness

import (
	"unicode"
	"unicode/utf8"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/keys"
	"github.com/lotekrelay/matrix/internal/uni"
	"github.com/lotekrelay/matrix/style"
)

// Dispatch delivers ev to the mounted tree and checks for unexpected errors.
func (h *Harness) Dispatch(ev event.Event) {
	h.Helper()
	h.rt.Dispatch(ev)
	h.check()
}

// Type sends a key press and release for each grapheme cluster in text, mapping newlines to Enter and tabs to Tab.
func (h *Harness) Type(text string) {
	h.Helper()
	for state := -1; text != ""; {
		var character string
		character, text, _, state = uni.NextCluster(text, state)
		k := typed(character)
		h.key(k, false)
		h.key(k, true)
	}
}

// Press dispatches a key-down event for the key described by pattern.
func (h *Harness) Press(pattern string) {
	h.Helper()
	h.key(h.parse(pattern), false)
}

// Release dispatches a key-up event for the key described by pattern.
func (h *Harness) Release(pattern string) {
	h.Helper()
	h.key(h.parse(pattern), true)
}

// key dispatches k as a press or release event, ignoring nil.
func (h *Harness) key(k *event.KeyEvent, release bool) {
	h.Helper()
	if k == nil {
		return
	}
	ev := *k
	ev.TimeStamp = h.clock.Now()
	if release {
		ev.Release, ev.Text = true, "" // text is only emitted on key press
	}
	h.Dispatch(&ev)
}

// parse decodes pattern into an [event.KeyEvent], failing the test and returning nil if invalid.
func (h *Harness) parse(pattern string) *event.KeyEvent {
	h.Helper()
	k := keyOf(pattern)
	if k == nil {
		h.Fatalf("%q is not a key. Keys are written like %q, %q, %q, %q and %q",
			pattern, "enter", "ctrl+k", "shift+tab", "G", "?")
	}
	return k
}

// typed constructs the [event.KeyEvent] corresponding to a single grapheme cluster.
func typed(character string) *event.KeyEvent {
	switch character {
	case "\n", "\r", "\r\n":
		return &event.KeyEvent{Key: event.KeyEnter}
	case "\t":
		return &event.KeyEvent{Key: event.KeyTab}
	}
	r, n := utf8.DecodeRuneInString(character)
	k := reported(event.KeyEvent{Key: event.KeyRune, Rune: r})
	if n < len(character) {
		k.Text = character
	}
	return k
}

// keyOf parses pattern into a normalized [event.KeyEvent], or returns nil if invalid.
func keyOf(pattern string) *event.KeyEvent {
	k, ok := keys.Parse(pattern)
	if !ok {
		return nil
	}
	return reported(event.KeyEvent{Key: event.Key(k.Code), Rune: k.Rune, Mod: event.ModMask(k.Mod)})
}

// reported normalizes k to match terminal key-reporting conventions (BackTab, Space, shifted runes, and Text).
func reported(k event.KeyEvent) *event.KeyEvent {
	switch {
	case k.Key == event.KeyTab && k.Mod.Has(event.ModShift):
		k.Key = event.KeyBackTab
	case k.Key == event.KeySpace || k.Key == event.KeyRune && k.Rune == ' ':
		k.Key, k.Rune, k.Text = event.KeySpace, ' ', " "
	case k.Key == event.KeyRune:
		lower, upper := unicode.ToLower(k.Rune), unicode.ToUpper(k.Rune)
		if lower != upper && unicode.ToUpper(lower) == k.Rune {
			k.Rune = lower
			k.Mod |= event.ModShift
		}
		if k.Mod.Has(event.ModShift) && lower != upper {
			k.ShiftedRune = upper
			k.Text = string(upper)
		} else if !k.Mod.Has(event.ModShift) {
			k.Text = string(k.Rune)
		}
	}
	if k.Mod&^event.ModShift != 0 {
		k.Text = "" // modified shortcuts do not produce text
	}
	return &k
}

// Click clicks the center of host's visible rectangle, failing the test if host is nil or not visible.
func (h *Harness) Click(host *element.Host) {
	h.Helper()
	if host == nil {
		h.Fatalf("there is no element to click on: it is nil")
		return
	}
	layout := host.Layout()
	r := layout.Visible
	switch {
	case !r.Empty():
	case layout.Bounds.Empty():
		h.Fatalf("%s cannot be clicked, as it takes up no space on the screen", describe(host))
		return
	default:
		h.Fatalf("%s cannot be clicked, as nothing of it shows. Host.ScrollIntoView may bring it there", describe(host))
		return
	}
	h.ClickAt(style.Point{X: r.X + (r.W-1)/2, Y: r.Y + (r.H-1)/2})
}

// ClickAt sends a left mouse button press and release at cell at.
func (h *Harness) ClickAt(at style.Point) {
	h.Helper()
	h.mouse(at, event.MouseLeft, event.MousePress)
	h.mouse(at, event.MouseLeft, event.MouseRelease)
}

// MoveMouse sends a mouse move event to cell to.
func (h *Harness) MoveMouse(to style.Point) {
	h.Helper()
	h.mouse(to, event.MouseNone, event.MouseMove)
}

// Drag presses the left mouse button at from, moves step-by-step across intermediate cells to to, and releases.
func (h *Harness) Drag(from, to style.Point) {
	h.Helper()
	h.mouse(from, event.MouseLeft, event.MousePress)
	dx, dy := to.X-from.X, to.Y-from.Y
	steps := max(dx, -dx, dy, -dy)
	for i := 1; i <= steps; i++ {
		h.mouse(from.Add(style.Point{X: dx * i / steps, Y: dy * i / steps}), event.MouseLeft, event.MouseMove)
	}
	h.mouse(to, event.MouseLeft, event.MouseRelease)
}

func (h *Harness) mouse(at style.Point, button event.MouseButton, action event.MouseAction) {
	h.Helper()
	h.Dispatch(&event.MouseEvent{Pointer: h.pointer(at, button), Action: action})
}

func (h *Harness) pointer(at style.Point, button event.MouseButton) event.Pointer {
	return event.Pointer{
		Point: at, Button: button, Propagation: event.Propagation{TimeStamp: h.clock.Now()},
	}
}

// Drop dispatches a file-drop event containing files at cell at.
func (h *Harness) Drop(at style.Point, files ...event.File) {
	h.Helper()
	h.Dispatch(&event.DragEvent{Pointer: h.pointer(at, event.MouseNone), Files: files})
}

// Wheel dispatches a scroll-wheel event with offset delta at cell at.
func (h *Harness) Wheel(at, delta style.Point) {
	h.Helper()
	h.Dispatch(&event.WheelEvent{Pointer: h.pointer(at, event.MouseNone), Delta: delta})
}

// Paste dispatches a clipboard paste event with text.
func (h *Harness) Paste(text string) {
	h.Helper()
	h.Dispatch(&event.ClipboardEvent{Text: text, Propagation: event.Propagation{TimeStamp: h.clock.Now()}})
}
