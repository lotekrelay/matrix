package session

import (
	"strconv"
	"strings"

	"github.com/lotekrelay/matrix/event"
)

// Screen selects where output is rendered. Its values match app.Screen.
type Screen uint8

// Screen modes.
const (
	ScreenAuto   Screen = iota // Unset; resolves to ScreenAlt.
	ScreenAlt                  // Alternate screen buffer.
	ScreenInline               // Inline below the shell prompt.
)

// Mouse selects the level of mouse reporting. Its values match app.MouseMode.
type Mouse uint8

// Mouse reporting modes.
const (
	MouseAuto    Mouse = iota // Unset; resolves to MouseAll on ScreenAlt and MouseOff on ScreenInline.
	MouseOff                  // Disabled.
	MouseButtons              // Button presses, wheel events, and motion while a button is held.
	MouseAll                  // All button, wheel, and motion events.
)

// Keyboard is a bitmask of Kitty keyboard protocol reporting options. Its bits match app.Keyboard.
type Keyboard uint8

// Keyboard reporting flags.
const (
	KeyboardPlain      Keyboard = 1 << iota // Basic disambiguated key presses only.
	KeyboardReleases                        // Report key repeats and releases.
	KeyboardAlternates                      // Report shifted and base-layout alternate keys.
	KeyboardText                            // Report associated text for key events.
	KeyboardAll                             // Report all keys as escape codes, including plain text keys.
)

// Feature is a bitmask of optional terminal features. Its bits match app.Feature.
type Feature uint8

// Optional terminal features. FeatureSyncOutput and FeatureScrollRegions are
// consumed by the renderer rather than this package.
const (
	FeatureSignals        Feature = 1 << iota // Process signal handling.
	FeatureSyncOutput                         // Synchronized output framing (mode 2026).
	FeatureScrollRegions                      // Hardware scroll regions.
	FeatureBracketedPaste                     // Bracketed paste mode (mode 2004).
	FeatureFocusReporting                     // Window focus reporting (mode 1004).
)

// Modes configures how a session uses the terminal.
type Modes struct {
	Screen   Screen
	Mouse    Mouse
	Keyboard Keyboard
	Without  Feature // Features to disable.
}

// ModesShape constrains types whose struct layout matches app.Modes.
type ModesShape[S, M, K, F ~uint8] interface {
	~struct {
		Screen   S
		Mouse    M
		Keyboard K
		Without  F
	}
}

// ModesOf converts a structurally compatible modes struct m to [Modes].
func ModesOf[T ModesShape[S, M, K, F], S, M, K, F ~uint8](m T) Modes {
	f := struct {
		Screen   S
		Mouse    M
		Keyboard K
		Without  F
	}(m)
	return Modes{Screen(f.Screen), Mouse(f.Mouse), Keyboard(f.Keyboard), Feature(f.Without)}
}

// ModesAs converts m to a structurally compatible modes type T.
func ModesAs[T ModesShape[S, M, K, F], S, M, K, F ~uint8](m Modes) T {
	return T(struct {
		Screen   S
		Mouse    M
		Keyboard K
		Without  F
	}{S(m.Screen), M(m.Mouse), K(m.Keyboard), F(m.Without)})
}

// Resolve returns a copy of m with unset fields filled in: [ScreenAlt],
// [MouseAll] on the alternate screen ([MouseOff] inline), and [KeyboardReleases].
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

// Kitty keyboard protocol flags.
const (
	kittyDisambiguate = 1 << iota
	kittyReleases
	kittyAlternates
	kittyAllKeys
	kittyText
)

// kittyFlags translates k into Kitty keyboard protocol flags, always enabling key disambiguation.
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
		// Reporting all keys as escape codes requires alternates and text to preserve typed characters.
		flags |= kittyReleases | kittyAlternates | kittyAllKeys | kittyText
	}
	return flags
}

// reportsRelease reports whether the terminal emits key-release events for key.
func (m Modes) reportsRelease(caps Caps, key event.Key) bool {
	flags := m.Keyboard.kittyFlags()
	if !caps.KittyKeyboard || caps.NoInput || flags&kittyReleases == 0 {
		return false
	}
	switch key {
	case event.KeyEnter, event.KeyTab, event.KeyBackTab, event.KeyBackspace:
		// Kitty leaves Enter, Tab, BackTab, and Backspace as legacy bytes unless kittyAllKeys is enabled.
		return flags&kittyAllKeys != 0
	}
	return true
}

// Terminal mode escape sequences.
const (
	enterAlt        = "\x1b[?1049h"
	leaveAlt        = "\x1b[r\x1b[?1049l" // Reset scroll margins before leaving alt screen so they do not leak to the shell.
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

// tracker diffs desired terminal modes against the modes currently active on the terminal.
type tracker struct {
	want Modes // Always resolved via Modes.Resolve.
	raw  bool

	alt          bool
	cursorHidden bool
	clusters     bool
	paste        bool
	focus        bool
	mouse        Mouse // MouseAuto represents disabled.
	otherKeys    bool
	schemeNotify bool
	kitty        int // Currently pushed Kitty keyboard flags, or 0.
}

// wantsMouse returns the effective mouse mode for caps, or [MouseAuto] if disabled or unsupported.
func (m Modes) wantsMouse(caps Caps) Mouse {
	if !caps.MouseSGR || caps.NoInput || m.Mouse == MouseOff {
		return MouseAuto
	}
	return m.Mouse
}

// sync updates tracked state and returns the escape sequences needed to match
// the desired modes (filtered by caps) while in raw mode, or to reset all modes otherwise.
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
		// Kitty maintains separate keyboard flag stacks for main and alternate screens.
		sb.WriteString(kittyPop)
		t.kitty = 0
	}
	if set(&t.alt, alt, enterAlt, leaveAlt) && raw {
		// Some terminals track cursor visibility separately per screen buffer.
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
	// Enable modifyOtherKeys only after probing confirms the terminal handles it cleanly.
	set(&t.otherKeys, input && keys == 0 && caps.MouseSGR && !caps.InScreen && caps.Probed, otherKeysOn, otherKeysOff)
	set(&t.schemeNotify, input && caps.ColorSchemeNotify, schemeNotifyOn, schemeNotifyOff)
	if keys != t.kitty {
		sb.WriteString("\x1b[>" + strconv.Itoa(keys) + "u")
		t.kitty = keys
	}
	return sb.String()
}
