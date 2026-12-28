package session

import (
	"strconv"
	"strings"

	"github.com/lotekrelay/matrix/event"
)

// Screen is where a program is drawn. The values are those of app.Screen.
type Screen uint8

// Screens.
const (
	ScreenAuto   Screen = iota // Not set.
	ScreenAlt                  // On a screen of its own.
	ScreenInline               // Below the shell prompt.
)

// Mouse is what the terminal reports of the mouse. The values are those of app.MouseMode.
type Mouse uint8

// Mouse modes.
const (
	MouseAuto    Mouse = iota // Not set.
	MouseOff                  // Nothing.
	MouseButtons              // Buttons, the wheel, and moves while a button is held.
	MouseAll                  // All moves as well.
)

// Keyboard is a set of things that the terminal reports of keys. The bits are those of app.Keyboard.
type Keyboard uint8

// Things to report of keys.
const (
	KeyboardPlain      Keyboard = 1 << iota // Nothing.
	KeyboardReleases                        // That they repeat and are released.
	KeyboardAlternates                      // Their characters with Shift and in the standard layout.
	KeyboardText                            // The text that they enter.
	KeyboardAll                             // All of that for the keys that enter text as well.
)

// Feature is a set of terminal features. The bits are those of app.Feature.
type Feature uint8

// Terminal features. Of FeatureSyncOutput and FeatureScrollRegions this package makes no use: they are for whoever
// draws.
const (
	FeatureSignals        Feature = 1 << iota // Handling the signals of the process.
	FeatureSyncOutput                         // Showing a frame only when all of it is there.
	FeatureScrollRegions                      // Letting the terminal move what it shows already.
	FeatureBracketedPaste                     // Telling pasted text from typed text.
	FeatureFocusReporting                     // Reporting whether the window has the focus.
)

// Modes are how the terminal works for a program.
type Modes struct {
	Screen   Screen
	Mouse    Mouse
	Keyboard Keyboard
	Without  Feature // Features not to use.
}

// ModesShape is a struct laid out as app.Modes is.
type ModesShape[S, M, K, F ~uint8] interface {
	~struct {
		Screen   S
		Mouse    M
		Keyboard K
		Without  F
	}
}

// ModesOf returns m as Modes.
func ModesOf[T ModesShape[S, M, K, F], S, M, K, F ~uint8](m T) Modes {
	f := struct {
		Screen   S
		Mouse    M
		Keyboard K
		Without  F
	}(m)
	return Modes{Screen(f.Screen), Mouse(f.Mouse), Keyboard(f.Keyboard), Feature(f.Without)}
}

// ModesAs returns m as the public type T.
func ModesAs[T ModesShape[S, M, K, F], S, M, K, F ~uint8](m Modes) T {
	return T(struct {
		Screen   S
		Mouse    M
		Keyboard K
		Without  F
	}{S(m.Screen), M(m.Mouse), K(m.Keyboard), F(m.Without)})
}

// Resolve returns m with what is not set as it is at the root: a screen of its own, all of the mouse there but none of
// it inline, and the releases of keys.
func (m Modes) Resolve() Modes {
	if m.Screen == ScreenAuto {
		m.Screen = ScreenAlt
	}
	if m.Mouse == MouseAuto {
		m.Mouse = MouseAll
		if m.Screen == ScreenInline {
			m.Mouse = MouseOff
		}
	}
	if m.Keyboard == 0 {
		m.Keyboard = KeyboardReleases
	}
	return m
}

// Flags of the Kitty keyboard protocol.
const (
	kittyDisambiguate = 1 << iota
	kittyReleases
	kittyAlternates
	kittyAllKeys
	kittyText
)

// kittyFlags returns the flags to ask for. Keys that would otherwise send the same bytes are always told apart.
func (k Keyboard) kittyFlags() int {
	flags := kittyDisambiguate
	if k&KeyboardReleases != 0 {
		flags |= kittyReleases
	}
	if k&KeyboardAlternates != 0 {
		flags |= kittyAlternates
	}
	if k&KeyboardText != 0 {
		flags |= kittyText
	}
	if k&KeyboardAll != 0 {
		// Without its alternates and its text, a key does not say what it enters.
		flags |= kittyReleases | kittyAlternates | kittyAllKeys | kittyText
	}
	return flags
}

// reportsRelease reports whether a terminal with caps says when key comes up.
func (m Modes) reportsRelease(caps Caps, key event.Key) bool {
	flags := m.Keyboard.kittyFlags()
	if !caps.KittyKeyboard || caps.NoInput || flags&kittyReleases == 0 {
		return false
	}
	switch key {
	case event.KeyEnter, event.KeyTab, event.KeyBackTab, event.KeyBackspace:
		// These remain as they are in a shell, so that a user can get out of one that a program has left like this.
		return flags&kittyAllKeys != 0
	}
	return true
}

// Sequences for modes.
const (
	enterAlt        = "\x1b[?1049h"
	leaveAlt        = "\x1b[r\x1b[?1049l" // Scroll margins outlive the screen, and would stay for the shell.
	hideCursor      = "\x1b[?25l"
	showCursor      = "\x1b[0m\x1b[?25h"
	mouseButtonsOn  = "\x1b[?1000h\x1b[?1002h\x1b[?1006h"
	mouseAllOn      = "\x1b[?1000h\x1b[?1002h\x1b[?1003h\x1b[?1006h"
	mouseOff        = "\x1b[?1006l\x1b[?1003l\x1b[?1002l\x1b[?1000l"
	pasteOn         = "\x1b[?2004h"
	pasteOff        = "\x1b[?2004l"
	focusOn         = "\x1b[?1004h"
	focusOff        = "\x1b[?1004l"
	clustersOn      = "\x1b[?2027h"
	clustersOff     = "\x1b[?2027l"
	schemeNotifyOn  = "\x1b[?2031h"
	schemeNotifyOff = "\x1b[?2031l"
	otherKeysOn     = "\x1b[>4;2m"
	otherKeysOff    = "\x1b[>4;0m"
	kittyPop        = "\x1b[<u"
	endSyncOutput   = "\x1b[?2026l"
)

// tracker knows the modes that a terminal is to be in while it is raw, and those that it is in.
type tracker struct {
	want Modes // Resolved.
	raw  bool

	alt          bool
	cursorHidden bool
	clusters     bool
	paste        bool
	focus        bool
	mouse        Mouse // MouseAuto stands for off.
	otherKeys    bool
	schemeNotify bool
	kitty        int // Flags that were pushed, or 0.
}

// wantsMouse returns what a terminal with caps is to report of the mouse.
func (m Modes) wantsMouse(caps Caps) Mouse {
	if !caps.MouseSGR || caps.NoInput || m.Mouse == MouseOff {
		return MouseAuto
	}
	return m.Mouse
}

// sync returns what takes the terminal from the modes that it is in to those that it is to be in. While it is raw
// these are the ones that are wanted, as far as caps has them, and otherwise none.
func (t *tracker) sync(caps Caps) string {
	raw := t.raw && !caps.plain()
	input := raw && !caps.NoInput
	var sb strings.Builder
	set := func(is *bool, want bool, on, off string) (changed bool) {
		if *is == want {
			return false
		}
		*is = want
		if want {
			sb.WriteString(on)
		} else {
			sb.WriteString(off)
		}
		return true
	}

	if t.cursorHidden && !raw && caps.SyncHold {
		sb.WriteString(endSyncOutput)
	}
	keys := 0
	if input && caps.KittyKeyboard {
		keys = t.want.Keyboard.kittyFlags()
	}
	alt := raw && t.want.Screen != ScreenInline
	if t.kitty != 0 && (keys != t.kitty || alt != t.alt) {
		// Each screen has flags of its own.
		sb.WriteString(kittyPop)
		t.kitty = 0
	}
	if set(&t.alt, alt, enterAlt, leaveAlt) && raw {
		// Some terminals have a cursor for each screen as well.
		t.cursorHidden = false
	}
	set(&t.cursorHidden, raw, hideCursor, showCursor)
	set(&t.clusters, raw && caps.UnicodeCore && caps.ColorProfile != ProfileNone, clustersOn, clustersOff)
	set(&t.paste, input && t.want.Without&FeatureBracketedPaste == 0, pasteOn, pasteOff)
	set(&t.focus, input && t.want.Without&FeatureFocusReporting == 0, focusOn, focusOff)
	mouse := MouseAuto
	if raw {
		mouse = t.want.wantsMouse(caps)
	}
	if mouse != t.mouse {
		if t.mouse != MouseAuto {
			sb.WriteString(mouseOff)
		}
		switch mouse {
		case MouseButtons:
			sb.WriteString(mouseButtonsOn)
		case MouseAll:
			sb.WriteString(mouseAllOn)
		}
		t.mouse = mouse
	}
	// Only a terminal that has answered is sure not to show this.
	set(&t.otherKeys, input && keys == 0 && caps.MouseSGR && !caps.InScreen && caps.Probed, otherKeysOn, otherKeysOff)
	set(&t.schemeNotify, input && caps.ColorSchemeNotify, schemeNotifyOn, schemeNotifyOff)
	if keys != t.kitty {
		sb.WriteString("\x1b[>" + strconv.Itoa(keys) + "u")
		t.kitty = keys
	}
	return sb.String()
}
