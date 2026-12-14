package matrix

import (
	"encoding/base64"
	"errors"
	"io"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"
)

// errInputSignaled is returned by a terminal's Read when a termination signal, rather than the
// end of its input, stopped it, so Run can report [ErrInterrupted].
var errInputSignaled = errors.New("matrix: input ended by a termination signal")

// ColorProfile specifies a terminal's supported ANSI/TrueColor output fidelity.
type ColorProfile uint8

// ColorProfile constants specify the terminal's supported color fidelity.
const (
	ProfileTrueColor ColorProfile = iota
	ProfileANSI256
	ProfileANSI16
	ProfileNone
)

// Capabilities describes modern terminal features, cell pixel geometry, background appearance,
// and host environment flags detected from environment variables and active terminal probing.
type Capabilities struct {
	ColorProfile      ColorProfile
	SyncOutput        bool // DEC Mode 2026 synchronized rendering
	UnicodeCore       bool // DEC Mode 2027 Unicode grapheme clustering
	KittyKeyboard     bool // Kitty keyboard enhancement protocol (CSI > flags u)
	KittyGraphics     bool // Kitty graphics protocol (APC G)
	ITerm2Graphics    bool // iTerm2 Inline Image Protocol (OSC 1337;File=...)
	Sixel             bool // DEC Sixel graphics (DA1 attribute 4)
	RoundedCaps       bool // Native GPU/vector rounded pill end-caps (U+E0B6/U+E0B4)
	MouseSGR          bool // SGR 1006 extended mouse coordinates
	MouseShapes       bool // Mouse pointer shapes via OSC 22 (kitty, Ghostty, foot, xterm)
	OSC52             bool // Clipboard read/write via OSC 52
	OSC8              bool // Clickable hyperlinks via OSC 8
	ColorSchemeNotify bool // DEC Mode 2031 live dark/light color-scheme notifications
	GraphicsPinned    bool // KittyGraphics/Sixel pinned via MATRIX_GRAPHICS
	SyncHold          bool // Hold DEC 2026 open between frames (Konsole)
	NoInput           bool // Input stream absent (suppresses all terminal queries)

	ForegroundColor  Color
	HasForeground    bool
	BackgroundColor  Color
	HasBackground    bool
	BackgroundIsDark bool

	CellWidthPx  int
	CellHeightPx int
	TerminalName string
	Probed       bool

	InVSCode bool
	InTmux   bool
	InScreen bool
	InSSH    bool
}

// SupportsPixels reports whether the host terminal supports native in-terminal pixel rendering.
func (c Capabilities) SupportsPixels() bool {
	return c.KittyGraphics || c.ITerm2Graphics || c.Sixel
}

// Terminal abstracts raw terminal I/O so local TTYs, SSH/WebSocket transports, and headless
// test simulators plug seamlessly into [WithTerminal].
type Terminal interface {
	io.Reader
	io.Writer
	EnterRaw() error
	Restore() error
	Size() (width, height int, err error)
	ResizeCh() <-chan ResizeEvent
	ColorProfile() ColorProfile
	SetTitle(title string) error
	CopyClipboard(text string) error
	Close() error
}

// CapabilityProvider is an optional interface implemented by [Terminal] backends
// that supply pre-detected or negotiated terminal capabilities.
type CapabilityProvider interface {
	Capabilities() Capabilities
}

// CapabilityApplier is an optional interface implemented by [Terminal] backends
// that synchronize runtime mode flags when startup capability probing completes.
type CapabilityApplier interface {
	ApplyCapabilities(Capabilities)
}

// AltScreenController is an optional interface implemented by [Terminal] backends
// supporting inline rendering and live screen buffer switching.
type AltScreenController interface {
	SetAltScreen(enabled bool)
}

// MouseModeController is an optional interface implemented by [Terminal] backends
// supporting dynamic mouse mode updates (None, Cell, All).
type MouseModeController interface {
	SetMouseMode(mode MouseMode)
}

// BracketedPasteController is an optional interface implemented by [Terminal] backends
// supporting dynamic bracketed paste mode toggles.
type BracketedPasteController interface {
	SetBracketedPaste(enabled bool)
}

// FocusReportingController is an optional interface implemented by [Terminal] backends
// supporting DECSET 1004 window focus reporting toggles.
type FocusReportingController interface {
	SetFocusReporting(enabled bool)
}

// KittyKeyboardController is an optional interface implemented by [Terminal] backends
// supporting custom Kitty keyboard enhancement bitflags.
type KittyKeyboardController interface {
	SetKittyKeyboardFlags(flags int)
}

// SignalController is an optional interface implemented by [Terminal] backends
// that can disable process OS signal handlers ([WithoutSignals]).
type SignalController interface {
	SetWithoutSignals(without bool)
}

// SuspendController is an optional interface implemented by [Terminal] backends
// capable of suspending the foreground process via job control (Ctrl+Z / SIGTSTP).
type SuspendController interface {
	SuspendProcess() error
}

// TTYFilesProvider is an optional interface implemented by OS [Terminal] backends
// exposing their underlying TTY descriptors for interactive [Root.Exec] subprocesses.
type TTYFilesProvider interface {
	TTYFiles() (in *os.File, out *os.File)
}

// OutputGate is an optional interface implemented by [Terminal] backends whose process
// can be suspended and continued by POSIX job control (SIGTSTP / SIGCONT).
type OutputGate interface {
	GateOutputOnSuspend()
	ResumeOutput()
}

// InputPauser is an optional interface implemented by [Terminal] backends that can park
// their input reader cleanly while an interactive [Root.Exec] subprocess owns the TTY.
type InputPauser interface {
	PauseInput()
	ResumeInput()
}

// ClipboardReader is an optional interface implemented by [Terminal] backends
// that support reading host clipboard contents synchronously.
type ClipboardReader interface {
	ReadClipboard() (string, error)
}

// PrimaryClipboardCopier is an optional interface implemented by [Terminal] backends
// supporting X11/Wayland primary selection writes via OSC 52 `p`.
type PrimaryClipboardCopier interface {
	CopyPrimaryClipboard(text string) error
}

// envLookup returns a key lookup closure over an `os.Environ()`-formatted `KEY=VALUE` slice.
func envLookup(env []string) func(string) string {
	return func(key string) string {
		prefix := key + "="
		for i := len(env) - 1; i >= 0; i-- {
			if strings.HasPrefix(env[i], prefix) {
				return env[i][len(prefix):]
			}
		}
		return ""
	}
}

// detectColorProfileFromEnv inspects environment variables supplied by getenv to determine
// the highest color fidelity the terminal is known to support.
func detectColorProfileFromEnv(getenv func(string) string) ColorProfile {
	if getenv == nil {
		getenv = func(string) string { return "" }
	}
	if getenv("NO_COLOR") != "" {
		return ProfileNone
	}
	ct := strings.ToLower(getenv("COLORTERM"))
	if strings.Contains(ct, "truecolor") || strings.Contains(ct, "24bit") {
		return ProfileTrueColor
	}
	t := strings.ToLower(getenv("TERM"))
	for _, name := range [...]string{"direct", "kitty", "wezterm", "ghostty", "alacritty", "foot", "contour", "iterm"} {
		if strings.Contains(t, name) {
			return ProfileTrueColor
		}
	}
	if getenv("STY") == "" {
		for _, key := range [...]string{"KITTY_WINDOW_ID", "GHOSTTY_RESOURCES_DIR", "WEZTERM_EXECUTABLE", "WT_SESSION", "KONSOLE_VERSION", "VTE_VERSION"} {
			if getenv(key) != "" {
				return ProfileTrueColor
			}
		}
		switch strings.ToLower(getenv("TERM_PROGRAM")) {
		case "iterm.app", "wezterm", "ghostty", "vscode", "hyper", "mintty", "rio", "warpterminal", "tabby", "zed":
			return ProfileTrueColor
		}
	}
	switch {
	case strings.Contains(t, "256color"):
		return ProfileANSI256
	case t == "", t == "dumb", t == "linux", t == "ansi", t == "cygwin", t == "screen", t == "tmux", t == "eterm",
		strings.HasPrefix(t, "vt"), strings.HasPrefix(t, "cons"):
		if t == "dumb" {
			return ProfileNone
		}
		return ProfileANSI16
	default:
		return ProfileANSI256
	}
}

// DetectCapabilities inspects active process environment variables to initialize conservative terminal [Capabilities].
func DetectCapabilities() Capabilities {
	return detectCapabilitiesFromEnv(os.Getenv)
}

// DetectCapabilitiesEnv detects terminal capabilities from an explicit `KEY=VALUE` environment slice.
func DetectCapabilitiesEnv(env []string) Capabilities {
	return detectCapabilitiesFromEnv(envLookup(env))
}

// detectCapabilitiesFromEnv detects terminal capabilities from environment variables supplied by getenv.
func detectCapabilitiesFromEnv(getenv func(string) string) Capabilities {
	if getenv == nil {
		getenv = func(string) string { return "" }
	}
	t := strings.ToLower(getenv("TERM"))
	tp := strings.ToLower(getenv("TERM_PROGRAM"))
	inTmux := getenv("TMUX") != ""
	inScreen := getenv("STY") != ""
	inSSH := getenv("SSH_CONNECTION") != "" || getenv("SSH_TTY") != ""
	inVSCode := tp == "vscode" || getenv("VSCODE_INJECTION") != "" || getenv("VSCODE_IPC_HOOK_CLI") != "" || getenv("VSCODE_GIT_IPC_HANDLE") != ""
	isKitty := getenv("KITTY_WINDOW_ID") != "" || strings.Contains(t, "kitty")
	isGhostty := getenv("GHOSTTY_RESOURCES_DIR") != "" || strings.Contains(t, "ghostty") || tp == "ghostty"
	isWezTerm := getenv("WEZTERM_EXECUTABLE") != "" || tp == "wezterm"
	isAlacritty := strings.Contains(t, "alacritty") || tp == "alacritty"
	isFoot := strings.Contains(t, "foot")
	isITerm := tp == "iterm.app"
	isWT := getenv("WT_SESSION") != ""
	isLegacy := t == "dumb" || t == "linux" || tp == "apple_terminal"
	isKonsole := getenv("KONSOLE_VERSION") != "" && tp == "" && !inTmux && !inScreen && !inVSCode &&
		!isKitty && !isGhostty && !isWezTerm && !isAlacritty && !isFoot && !isWT

	caps := Capabilities{
		ColorProfile:   detectColorProfileFromEnv(getenv),
		SyncOutput:     !isLegacy,
		UnicodeCore:    !inTmux && !inScreen && (isKitty || isGhostty || isWezTerm || isFoot),
		SyncHold:       isKonsole && !isLegacy,
		MouseSGR:       t != "dumb",
		MouseShapes:    !inTmux && !inScreen && (isKitty || isGhostty || isFoot),
		OSC52:          !isLegacy,
		OSC8:           !isLegacy,
		KittyKeyboard:  !inTmux && !inVSCode && (isKitty || isGhostty || isWezTerm || isAlacritty || isFoot || isITerm || isWT),
		KittyGraphics:  !inTmux && !inScreen && !inVSCode && (isKitty || isGhostty || isWezTerm),
		ITerm2Graphics: !inTmux && !inScreen && (isITerm || inVSCode || isWezTerm || tp == "tabby" || tp == "warpterminal" || tp == "rio" || tp == "mintty"),
		Sixel:          !inTmux && !inScreen && isFoot,
		RoundedCaps: !isLegacy && (isKitty || isGhostty || isWezTerm || inVSCode || isWT || isITerm ||
			tp == "warpterminal" || tp == "zed" || tp == "rio" || tp == "tabby"),
		InVSCode: inVSCode,
		InTmux:   inTmux,
		InScreen: inScreen,
		InSSH:    inSSH,
	}
	if dark, ok := detectColorFGBGDark(getenv("COLORFGBG")); ok {
		caps.HasBackground = true
		caps.BackgroundIsDark = dark
	}
	pinGraphics(&caps, getenv("MATRIX_GRAPHICS"))
	return caps
}

func pinGraphics(caps *Capabilities, value string) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "off":
		caps.KittyGraphics, caps.ITerm2Graphics, caps.Sixel = false, false, false
	case "kitty":
		caps.KittyGraphics, caps.ITerm2Graphics, caps.Sixel = true, false, false
	case "iterm2":
		caps.KittyGraphics, caps.ITerm2Graphics, caps.Sixel = false, true, false
	case "sixel":
		caps.KittyGraphics, caps.ITerm2Graphics, caps.Sixel = false, false, true
	default:
		return
	}
	caps.GraphicsPinned = true
}

func detectColorFGBGDark(val string) (dark bool, ok bool) {
	val = strings.TrimSpace(val)
	if val == "" {
		return false, false
	}
	parts := strings.Split(val, ";")
	if len(parts) < 2 {
		return false, false
	}
	bg, err := strconv.Atoi(strings.TrimSpace(parts[len(parts)-1]))
	if err != nil || bg < 0 || bg > 15 {
		return false, false
	}
	return bg <= 6 || bg == 8, true
}

const (
	seqEnterAltScreen           = "\x1b[?1049h"
	seqExitAltScreen            = "\x1b[?1049l"
	seqEnableMouseCell          = "\x1b[?1000h\x1b[?1002h\x1b[?1006h"
	seqEnableMouseAll           = "\x1b[?1000h\x1b[?1002h\x1b[?1003h\x1b[?1006h"
	seqDisableMouse             = "\x1b[?1006l\x1b[?1003l\x1b[?1002l\x1b[?1000l"
	seqEnableBracketPaste       = "\x1b[?2004h"
	seqDisableBracketPaste      = "\x1b[?2004l"
	seqEnableFocus              = "\x1b[?1004h"
	seqDisableFocus             = "\x1b[?1004l"
	seqPopKittyKeyboard         = "\x1b[<u"
	seqEnableModifyOtherKeys    = "\x1b[>4;2m"
	seqDisableModifyOtherKeys   = "\x1b[>4;0m"
	seqEnableUnicodeCore        = "\x1b[?2027h"
	seqDisableUnicodeCore       = "\x1b[?2027l"
	seqEnableColorSchemeNotify  = "\x1b[?2031h"
	seqDisableColorSchemeNotify = "\x1b[?2031l"
	seqBeginSyncOutput          = "\x1b[?2026h"
	seqEndSyncOutput            = "\x1b[?2026l"
	seqHideCursor               = "\x1b[?25l"
	seqShowCursor               = "\x1b[?25h"
	seqResetCursorStyle         = "\x1b[0 q"
	seqResetCursorColor         = "\x1b]112\x07"
	seqResetTerminalFG          = "\x1b]110\x07"
	seqResetTerminalBG          = "\x1b]111\x07"
	seqResetProgressBar         = "\x1b]9;4;0\x07"
	seqResetProgramStatus       = "\x1b]7501;state=clear\x07"
	seqResetSGR                 = "\x1b[0m"
	seqSaveCursor               = "\x1b7"
	seqRestoreCursor            = "\x1b8"
	seqResetScrollRegion        = "\x1b[r"

	defaultKittyKeyboardFlags = 3 // Disambiguate escape codes (1) + report event types (2)
)

func formatPushKittyKeyboard(flags int) string {
	if flags <= 0 {
		flags = defaultKittyKeyboardFlags
	}
	return "\x1b[>" + strconv.Itoa(flags) + "u"
}

func kittyFlagsForEnhancements(k KeyboardEnhancements) int {
	if !k.Set {
		return defaultKittyKeyboardFlags
	}
	flags := 1 // Disambiguate escape codes is always enabled when Kitty keyboard is active
	if k.ReportEventTypes {
		flags |= 2
	}
	if k.ReportAlternateKeys {
		flags |= 4
	}
	if k.ReportAllKeysAsEscapeCodes {
		flags |= 8
	}
	if k.ReportAssociatedText {
		flags |= 16
	}
	return flags
}

var x11PointerNames = map[MouseShape]string{
	MouseShapeDefault:    "left_ptr",
	MouseShapePointer:    "hand2",
	MouseShapeText:       "xterm",
	MouseShapeCrosshair:  "crosshair",
	MouseShapeMove:       "fleur",
	MouseShapeGrab:       "hand1",
	MouseShapeGrabbing:   "hand1",
	MouseShapeResizeEW:   "sb_h_double_arrow",
	MouseShapeResizeNS:   "sb_v_double_arrow",
	MouseShapeNotAllowed: "X_cursor",
	MouseShapeWait:       "watch",
	MouseShapeProgress:   "watch",
	MouseShapeHelp:       "question_arrow",
}

func formatMouseShape(shape MouseShape, x11Names bool) string {
	name := ""
	switch {
	case x11Names:
		name = x11PointerNames[shape]
		if name == "" {
			name = "xterm"
		}
	case shape != MouseShapeAuto:
		if name = shape.String(); name == MouseShapeAuto.String() {
			name = ""
		}
	}
	return "\x1b]22;" + name + "\x1b\\"
}

func (c Capabilities) mouseShapeX11Names() bool {
	return xtermVersion(strings.ToLower(c.TerminalName)) > 0
}

func sendLatestResize(ch chan ResizeEvent, ev ResizeEvent) {
	for {
		select {
		case ch <- ev:
			return
		default:
		}
		select {
		case dropped := <-ch:
			ev.Resumed = ev.Resumed || dropped.Resumed
		default:
		}
	}
}

func formatOSC52Selection(sel, text string) string {
	if sel == "" {
		sel = "c"
	}
	return "\x1b]52;" + sel + ";" + base64.StdEncoding.EncodeToString([]byte(text)) + "\x07"
}

func formatOSC52Query(primary bool) string {
	if primary {
		return "\x1b]52;p;?\x07"
	}
	return "\x1b]52;c;?\x07"
}

func sanitizeOSCString(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\n' || r == '\t':
			return ' '
		case r < 0x20 || (r >= 0x7f && r <= 0x9f):
			return -1
		}
		return r
	}, s)
}

func formatWindowTitle(title string) string {
	return "\x1b]2;" + sanitizeOSCString(title) + "\x07"
}

func formatOSCColor(code int, c Color) string {
	r, g, b := c.ResolveRGB()
	const hex = "0123456789abcdef"
	var out [16]byte
	n := 0
	out[n] = 0x1b
	n++
	out[n] = ']'
	n++
	s := strconv.Itoa(code)
	copy(out[n:], s)
	n += len(s)
	out[n] = ';'
	n++
	out[n] = '#'
	n++
	out[n], out[n+1] = hex[r>>4], hex[r&0x0f]
	out[n+2], out[n+3] = hex[g>>4], hex[g&0x0f]
	out[n+4], out[n+5] = hex[b>>4], hex[b&0x0f]
	n += 6
	out[n] = 0x07
	n++
	return string(out[:n])
}

func formatProgressBar(pb *ProgressBar) string {
	if pb == nil || pb.State == ProgressNone {
		return seqResetProgressBar
	}
	val := min(100, max(0, pb.Value))
	switch pb.State {
	case ProgressDefault:
		return "\x1b]9;4;1;" + strconv.Itoa(val) + "\x07"
	case ProgressError:
		return "\x1b]9;4;2;" + strconv.Itoa(val) + "\x07"
	case ProgressIndeterminate:
		return "\x1b]9;4;3\x07"
	case ProgressWarning:
		return "\x1b]9;4;4;" + strconv.Itoa(val) + "\x07"
	default:
		return seqResetProgressBar
	}
}

// sanitizeOSC7501Val keeps the characters the Program Status Protocol allows in a value:
// [A-Za-z0-9_.,+/=-].
func sanitizeOSC7501Val(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("_.,+/=-", r) {
			return r
		}
		return -1
	}, s)
}

// formatProgramStatusID shapes id into a Program Status Protocol path: at most 8 segments of
// 1 to 32 characters from [A-Za-z0-9_.+-] joined by '/', 128 bytes in all.
func formatProgramStatusID(id string) string {
	var sb strings.Builder
	n := 0
	for seg := range strings.SplitSeq(id, "/") {
		seg = strings.Map(func(r rune) rune {
			if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("_.+-", r) {
				return r
			}
			return '_'
		}, seg)
		seg = seg[:min(len(seg), 32)]
		if seg == "" || n == 8 || sb.Len()+len(seg)+1 > 128 {
			continue
		}
		if sb.Len() > 0 {
			sb.WriteByte('/')
		}
		sb.WriteString(seg)
		n++
	}
	return sb.String()
}

func formatProgramStatus(ps *ProgramStatus) string {
	if ps == nil || ps.State == "" || ps.State == StatusClear {
		return seqResetProgramStatus
	}
	// OSC 7501 ; pairs ST, where pairs are key=value separated by ':', progress is 0..100 and
	// msg is base64 of at most 2048 bytes of UTF-8 text without control characters.
	var sb strings.Builder
	sb.Grow(64)
	sb.WriteString("\x1b]7501;state=")
	sb.WriteString(sanitizeOSC7501Val(string(ps.State)))
	if id := formatProgramStatusID(ps.ID); id != "" {
		sb.WriteString(":id=")
		sb.WriteString(id)
	}
	if ps.Kind != "" {
		sb.WriteString(":kind=")
		sb.WriteString(sanitizeOSC7501Val(string(ps.Kind)))
	}
	if ps.Percent >= 0 {
		sb.WriteString(":progress=")
		sb.WriteString(strconv.Itoa(min(100, ps.Percent)))
	}
	if msg := sanitizeOSCString(ps.Message); msg != "" {
		if len(msg) > 2048 {
			cut := 2048
			for cut > 0 && !utf8.RuneStart(msg[cut]) {
				cut--
			}
			msg = msg[:cut]
		}
		sb.WriteString(":msg=")
		sb.WriteString(base64.StdEncoding.EncodeToString([]byte(msg)))
	}
	sb.WriteByte(0x07)
	return sb.String()
}

type modeTracker struct {
	Raw              bool
	AltScreen        bool
	AltScreenEntered bool
	Mouse            MouseMode
	ActiveMouse      MouseMode
	BracketedPaste   bool
	BracketedPasteOn bool
	FocusReporting   bool
	FocusReportingOn bool
	KittyFlags       int
	KittyPushed      bool
	KittyPushedFlags int
	ModifyOtherOn    bool
	UnicodeCoreOn    bool
	SchemeNotifyOn   bool
}

func newModeTracker(altScreen bool) modeTracker {
	return modeTracker{
		AltScreen:      altScreen,
		Mouse:          MouseModeInherit,
		BracketedPaste: true,
		FocusReporting: true,
		KittyFlags:     defaultKittyKeyboardFlags,
	}
}

func (m *modeTracker) resolvedMouse(caps Capabilities) MouseMode {
	if !caps.MouseSGR || caps.NoInput {
		return MouseModeNone
	}
	if m.Mouse != MouseModeInherit {
		return m.Mouse
	}
	if m.AltScreen {
		return MouseModeAll
	}
	return MouseModeNone
}

func mouseSequence(prev, next MouseMode) string {
	if prev == next {
		return ""
	}
	var seq string
	if prev != MouseModeNone {
		seq += seqDisableMouse
	}
	switch next {
	case MouseModeCell:
		seq += seqEnableMouseCell
	case MouseModeAll:
		seq += seqEnableMouseAll
	}
	return seq
}

func (m *modeTracker) beginEnter(caps Capabilities) string {
	m.Raw = true
	m.AltScreenEntered = m.AltScreen
	wantMouse := m.resolvedMouse(caps)
	m.ActiveMouse = wantMouse
	m.BracketedPasteOn = m.BracketedPaste && !caps.NoInput
	m.FocusReportingOn = m.FocusReporting && !caps.NoInput
	wantFlags := m.KittyFlags
	if wantFlags <= 0 {
		wantFlags = defaultKittyKeyboardFlags
	}
	m.KittyPushed = caps.KittyKeyboard && !caps.NoInput
	if m.KittyPushed {
		m.KittyPushedFlags = wantFlags
	} else {
		m.KittyPushedFlags = 0
	}
	m.ModifyOtherOn = !m.KittyPushed && caps.MouseSGR && !caps.InScreen && !caps.NoInput && caps.Probed
	m.UnicodeCoreOn = caps.UnicodeCore && caps.ColorProfile != ProfileNone
	m.SchemeNotifyOn = caps.ColorSchemeNotify && !caps.NoInput

	var sb strings.Builder
	sb.Grow(96)
	if m.AltScreenEntered {
		sb.WriteString(seqEnterAltScreen)
	}
	sb.WriteString(seqHideCursor)
	if m.UnicodeCoreOn {
		sb.WriteString(seqEnableUnicodeCore)
	}
	if m.BracketedPasteOn {
		sb.WriteString(seqEnableBracketPaste)
	}
	if m.FocusReportingOn {
		sb.WriteString(seqEnableFocus)
	}
	sb.WriteString(mouseSequence(MouseModeNone, m.ActiveMouse))
	if m.KittyPushed {
		sb.WriteString(formatPushKittyKeyboard(m.KittyPushedFlags))
	} else if m.ModifyOtherOn {
		sb.WriteString(seqEnableModifyOtherKeys)
	}
	if m.SchemeNotifyOn {
		sb.WriteString(seqEnableColorSchemeNotify)
	}
	return sb.String()
}

func (m *modeTracker) rollbackEnter() {
	m.Raw = false
	m.AltScreenEntered = false
	m.ActiveMouse = MouseModeNone
	m.BracketedPasteOn = false
	m.FocusReportingOn = false
	m.KittyPushed = false
	m.KittyPushedFlags = 0
	m.ModifyOtherOn = false
	m.UnicodeCoreOn = false
	m.SchemeNotifyOn = false
}

func (m *modeTracker) endRestore(syncHold bool) string {
	if !m.Raw {
		return ""
	}
	m.Raw = false
	var sb strings.Builder
	sb.Grow(96)
	if syncHold {
		sb.WriteString(seqEndSyncOutput)
	}
	if m.SchemeNotifyOn {
		sb.WriteString(seqDisableColorSchemeNotify)
		m.SchemeNotifyOn = false
	}
	if m.KittyPushed {
		sb.WriteString(seqPopKittyKeyboard)
		m.KittyPushed = false
		m.KittyPushedFlags = 0
	}
	if m.ModifyOtherOn {
		sb.WriteString(seqDisableModifyOtherKeys)
		m.ModifyOtherOn = false
	}
	if m.FocusReportingOn {
		sb.WriteString(seqDisableFocus)
		m.FocusReportingOn = false
	}
	if m.BracketedPasteOn {
		sb.WriteString(seqDisableBracketPaste)
		m.BracketedPasteOn = false
	}
	if m.ActiveMouse != MouseModeNone {
		sb.WriteString(seqDisableMouse)
		m.ActiveMouse = MouseModeNone
	}
	if m.UnicodeCoreOn {
		sb.WriteString(seqDisableUnicodeCore)
		m.UnicodeCoreOn = false
	}
	sb.WriteString(seqResetSGR)
	sb.WriteString(seqShowCursor)
	if m.AltScreenEntered {
		// Scroll margins outlive the alternate screen, so a frame cut off between setting
		// and resetting them would leave the shell scrolling inside a band.
		sb.WriteString(seqResetScrollRegion)
		sb.WriteString(seqExitAltScreen)
		m.AltScreenEntered = false
	}
	return sb.String()
}

func (m *modeTracker) syncCapabilities(caps Capabilities) string {
	if !m.Raw {
		return ""
	}
	var sb strings.Builder

	if m.AltScreen != m.AltScreenEntered {
		if m.KittyPushed {
			sb.WriteString(seqPopKittyKeyboard)
			m.KittyPushed = false
			m.KittyPushedFlags = 0
		}
		if m.AltScreen {
			sb.WriteString(seqEnterAltScreen)
		} else {
			sb.WriteString(seqResetScrollRegion)
			sb.WriteString(seqExitAltScreen)
		}
		sb.WriteString(seqHideCursor)
		m.AltScreenEntered = m.AltScreen
	}

	wantUnicode := caps.UnicodeCore && caps.ColorProfile != ProfileNone
	if wantUnicode && !m.UnicodeCoreOn {
		sb.WriteString(seqEnableUnicodeCore)
		m.UnicodeCoreOn = true
	} else if !wantUnicode && m.UnicodeCoreOn {
		sb.WriteString(seqDisableUnicodeCore)
		m.UnicodeCoreOn = false
	}

	wantPaste := m.BracketedPaste && !caps.NoInput
	if wantPaste && !m.BracketedPasteOn {
		sb.WriteString(seqEnableBracketPaste)
		m.BracketedPasteOn = true
	} else if !wantPaste && m.BracketedPasteOn {
		sb.WriteString(seqDisableBracketPaste)
		m.BracketedPasteOn = false
	}

	wantFocus := m.FocusReporting && !caps.NoInput
	if wantFocus && !m.FocusReportingOn {
		sb.WriteString(seqEnableFocus)
		m.FocusReportingOn = true
	} else if !wantFocus && m.FocusReportingOn {
		sb.WriteString(seqDisableFocus)
		m.FocusReportingOn = false
	}

	wantMouse := m.resolvedMouse(caps)
	if seq := mouseSequence(m.ActiveMouse, wantMouse); seq != "" {
		sb.WriteString(seq)
		m.ActiveMouse = wantMouse
	}

	wantFlags := m.KittyFlags
	if wantFlags <= 0 {
		wantFlags = defaultKittyKeyboardFlags
	}
	wantKitty := caps.KittyKeyboard && !caps.NoInput
	switch {
	case wantKitty && !m.KittyPushed:
		if m.ModifyOtherOn {
			sb.WriteString(seqDisableModifyOtherKeys)
			m.ModifyOtherOn = false
		}
		sb.WriteString(formatPushKittyKeyboard(wantFlags))
		m.KittyPushed = true
		m.KittyPushedFlags = wantFlags
	case wantKitty && m.KittyPushed && m.KittyPushedFlags != wantFlags:
		sb.WriteString(seqPopKittyKeyboard)
		sb.WriteString(formatPushKittyKeyboard(wantFlags))
		m.KittyPushedFlags = wantFlags
	case !wantKitty && m.KittyPushed:
		sb.WriteString(seqPopKittyKeyboard)
		m.KittyPushed = false
		m.KittyPushedFlags = 0
	}

	wantModifyOther := !wantKitty && caps.MouseSGR && !caps.InScreen && !caps.NoInput && caps.Probed
	if wantModifyOther && !m.ModifyOtherOn {
		sb.WriteString(seqEnableModifyOtherKeys)
		m.ModifyOtherOn = true
	} else if !wantModifyOther && m.ModifyOtherOn {
		sb.WriteString(seqDisableModifyOtherKeys)
		m.ModifyOtherOn = false
	}

	wantScheme := caps.ColorSchemeNotify && !caps.NoInput
	if wantScheme && !m.SchemeNotifyOn {
		sb.WriteString(seqEnableColorSchemeNotify)
		m.SchemeNotifyOn = true
	} else if !wantScheme && m.SchemeNotifyOn {
		sb.WriteString(seqDisableColorSchemeNotify)
		m.SchemeNotifyOn = false
	}
	return sb.String()
}

func clampTerminalSize(w, h int) (int, int) {
	if w <= 0 {
		w = 80
	} else if w > 1024 {
		w = 1024
	}
	if h <= 0 {
		h = 24
	} else if h > 512 {
		h = 512
	}
	return w, h
}

// StreamTerminal implements [Terminal], [CapabilityProvider], [CapabilityApplier],
// [AltScreenController], [MouseModeController], [BracketedPasteController],
// [FocusReportingController], [KittyKeyboardController], and [PrimaryClipboardCopier]
// over a byte output callback and feedable input stream, enabling Matrix applications
// over SSH channels, WebSockets, or custom RPC transports.
type StreamTerminal struct {
	mu      sync.Mutex
	writeMu sync.Mutex
	readMu  sync.Mutex

	writeFn func([]byte) error
	closeFn func() error
	modes   modeTracker
	caps    Capabilities
	w, h    int
	closed  bool

	inCh     chan []byte
	doneCh   chan struct{}
	readRem  []byte
	resizeCh chan ResizeEvent
}

// NewStreamTerminal constructs a [StreamTerminal] initialized with size (w, h), caps, and
// write/close hooks.
func NewStreamTerminal(w, h int, caps Capabilities, writeFn func([]byte) error, closeFn func() error) *StreamTerminal {
	cw, ch := clampTerminalSize(w, h)
	return &StreamTerminal{
		writeFn:  writeFn,
		closeFn:  closeFn,
		caps:     caps,
		w:        cw,
		h:        ch,
		modes:    newModeTracker(true),
		inCh:     make(chan []byte, 256),
		doneCh:   make(chan struct{}),
		resizeCh: make(chan ResizeEvent, 8),
	}
}

func (t *StreamTerminal) syncLocked() {
	if t.closed || !t.modes.Raw {
		return
	}
	seq := t.modes.syncCapabilities(t.caps)
	fn := t.writeFn
	t.mu.Unlock()
	if seq != "" && fn != nil {
		_ = fn([]byte(seq))
	}
	t.mu.Lock()
}

// SetAltScreen toggles whether the stream uses the alternate screen buffer.
func (t *StreamTerminal) SetAltScreen(enabled bool) {
	t.writeMu.Lock()
	defer t.writeMu.Unlock()
	t.mu.Lock()
	t.modes.AltScreen = enabled
	t.syncLocked()
	t.mu.Unlock()
}

// SetMouseMode updates active mouse reporting mode on the stream.
func (t *StreamTerminal) SetMouseMode(mode MouseMode) {
	t.writeMu.Lock()
	defer t.writeMu.Unlock()
	t.mu.Lock()
	t.modes.Mouse = mode
	t.syncLocked()
	t.mu.Unlock()
}

// SetBracketedPaste toggles bracketed paste mode on the stream.
func (t *StreamTerminal) SetBracketedPaste(enabled bool) {
	t.writeMu.Lock()
	defer t.writeMu.Unlock()
	t.mu.Lock()
	t.modes.BracketedPaste = enabled
	t.syncLocked()
	t.mu.Unlock()
}

// SetFocusReporting toggles DECSET 1004 window focus reporting on the stream.
func (t *StreamTerminal) SetFocusReporting(enabled bool) {
	t.writeMu.Lock()
	defer t.writeMu.Unlock()
	t.mu.Lock()
	t.modes.FocusReporting = enabled
	t.syncLocked()
	t.mu.Unlock()
}

// SetKittyKeyboardFlags updates Kitty keyboard enhancement flags on the stream.
func (t *StreamTerminal) SetKittyKeyboardFlags(flags int) {
	t.writeMu.Lock()
	defer t.writeMu.Unlock()
	t.mu.Lock()
	t.modes.KittyFlags = flags
	t.syncLocked()
	t.mu.Unlock()
}

// Capabilities returns a snapshot of the terminal's active [Capabilities].
func (t *StreamTerminal) Capabilities() Capabilities {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.caps
}

// ApplyCapabilities updates active capabilities and syncs mode toggles if currently raw.
func (t *StreamTerminal) ApplyCapabilities(caps Capabilities) {
	t.writeMu.Lock()
	defer t.writeMu.Unlock()

	t.mu.Lock()
	if caps.CellWidthPx == 0 && t.caps.CellWidthPx > 0 {
		caps.CellWidthPx = t.caps.CellWidthPx
	}
	if caps.CellHeightPx == 0 && t.caps.CellHeightPx > 0 {
		caps.CellHeightPx = t.caps.CellHeightPx
	}
	if caps.TerminalName == "" && t.caps.TerminalName != "" {
		caps.TerminalName = t.caps.TerminalName
	}
	t.caps = caps
	t.syncLocked()
	t.mu.Unlock()
}

// SetSize clamps (w, h) to safe cell bounds (1..1024 x 1..512), updates stored dimensions, and emits a [ResizeEvent].
func (t *StreamTerminal) SetSize(w, h int) {
	cw, ch := clampTerminalSize(w, h)
	t.mu.Lock()
	t.w = cw
	t.h = ch
	closed := t.closed
	t.mu.Unlock()
	if !closed {
		sendLatestResize(t.resizeCh, ResizeEvent{Width: cw, Height: ch})
	}
}

// FeedInput queues raw client input bytes for [StreamTerminal.Read].
func (t *StreamTerminal) FeedInput(data []byte) bool {
	if len(data) == 0 {
		return true
	}
	cp := make([]byte, len(data))
	copy(cp, data)
	select {
	case <-t.doneCh:
		return false
	default:
	}
	select {
	case t.inCh <- cp:
		return true
	case <-t.doneCh:
		return false
	}
}

// EnterRaw configures the remote stream terminal for raw full-screen or inline TUI rendering.
func (t *StreamTerminal) EnterRaw() error {
	t.writeMu.Lock()
	defer t.writeMu.Unlock()

	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		return net.ErrClosed
	}
	if t.modes.Raw {
		t.mu.Unlock()
		return nil
	}
	seq := t.modes.beginEnter(t.caps)
	fn := t.writeFn
	t.mu.Unlock()

	if fn != nil {
		if err := fn([]byte(seq)); err != nil {
			t.mu.Lock()
			t.modes.rollbackEnter()
			t.mu.Unlock()
			return err
		}
	}
	return nil
}

// Restore exits raw application modes and restores cursor visibility and normal screen state.
func (t *StreamTerminal) Restore() error {
	t.writeMu.Lock()
	defer t.writeMu.Unlock()

	t.mu.Lock()
	if t.closed || !t.modes.Raw {
		t.mu.Unlock()
		return nil
	}
	seq := t.modes.endRestore(t.caps.SyncHold)
	fn := t.writeFn
	t.mu.Unlock()

	if seq == "" || fn == nil {
		return nil
	}
	return fn([]byte(seq))
}

// Write forwards encoded ANSI bytes to the underlying stream transport.
func (t *StreamTerminal) Write(p []byte) (int, error) {
	t.writeMu.Lock()
	defer t.writeMu.Unlock()

	t.mu.Lock()
	closed := t.closed
	fn := t.writeFn
	t.mu.Unlock()

	if closed {
		return 0, net.ErrClosed
	}
	if fn != nil {
		if err := fn(p); err != nil {
			return 0, err
		}
	}
	return len(p), nil
}

// Read delivers queued input bytes or [io.EOF] once closed and drained.
func (t *StreamTerminal) Read(p []byte) (int, error) {
	if len(p) == 0 {
		t.readMu.Lock()
		hasBuffered := len(t.readRem) > 0 || len(t.inCh) > 0
		t.readMu.Unlock()
		if hasBuffered {
			return 0, nil
		}
		select {
		case <-t.doneCh:
			return 0, io.EOF
		default:
			return 0, nil
		}
	}

	t.readMu.Lock()
	defer t.readMu.Unlock()

	if len(t.readRem) > 0 {
		n := copy(p, t.readRem)
		t.readRem = t.readRem[n:]
		return n, nil
	}

	select {
	case chunk := <-t.inCh:
		return t.consumeChunk(p, chunk), nil
	default:
	}

	select {
	case chunk := <-t.inCh:
		return t.consumeChunk(p, chunk), nil
	case <-t.doneCh:
		select {
		case chunk := <-t.inCh:
			return t.consumeChunk(p, chunk), nil
		default:
			return 0, io.EOF
		}
	}
}

func (t *StreamTerminal) consumeChunk(p, chunk []byte) int {
	n := copy(p, chunk)
	if n < len(chunk) {
		t.readRem = chunk[n:]
	}
	return n
}

// Size returns the terminal width and height in cells.
func (t *StreamTerminal) Size() (int, int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.w, t.h, nil
}

// ResizeCh returns the channel notified of terminal size changes.
func (t *StreamTerminal) ResizeCh() <-chan ResizeEvent { return t.resizeCh }

// ColorProfile returns the active [ColorProfile].
func (t *StreamTerminal) ColorProfile() ColorProfile {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.caps.ColorProfile
}

// SetTitle sends an OSC 2 window title update over the stream transport.
func (t *StreamTerminal) SetTitle(title string) error {
	_, err := t.Write([]byte(formatWindowTitle(title)))
	return err
}

// CopyClipboard sends text to the client system clipboard via OSC 52 when supported.
func (t *StreamTerminal) CopyClipboard(text string) error {
	t.mu.Lock()
	osc52 := t.caps.OSC52
	t.mu.Unlock()
	if !osc52 {
		return nil
	}
	_, err := t.Write([]byte(formatOSC52Selection("c", text)))
	return err
}

// CopyPrimaryClipboard sends text to the client primary selection via OSC 52 when supported.
func (t *StreamTerminal) CopyPrimaryClipboard(text string) error {
	t.mu.Lock()
	osc52 := t.caps.OSC52
	t.mu.Unlock()
	if !osc52 {
		return nil
	}
	_, err := t.Write([]byte(formatOSC52Selection("p", text)))
	return err
}

// Close restores raw modes, closes the input stream, and invokes closeFn if provided.
func (t *StreamTerminal) Close() error {
	_ = t.Restore()

	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		return nil
	}
	t.closed = true
	close(t.doneCh)
	fn := t.closeFn
	t.mu.Unlock()

	if fn != nil {
		return fn()
	}
	return nil
}

// ioTerminal wraps arbitrary io.Reader / io.Writer streams (for [WithIO] and [WithOutput] when not
// backed by a platform TTY). When in is nil, input reading blocks quietly until Close and all
// terminal queries are suppressed.
type ioTerminal struct {
	mu       sync.Mutex
	outMu    sync.Mutex
	in       io.Reader
	out      io.Writer
	modes    modeTracker
	caps     Capabilities
	w, h     int
	resizeCh chan ResizeEvent
	doneCh   chan struct{}
	closed   bool
}

func newIOTerminal(in io.Reader, out io.Writer, caps Capabilities) *ioTerminal {
	if out == nil {
		out = io.Discard
	}
	if in == nil {
		caps.NoInput = true
	}
	return &ioTerminal{
		in:       in,
		out:      out,
		modes:    newModeTracker(true),
		caps:     caps,
		w:        80,
		h:        24,
		resizeCh: make(chan ResizeEvent, 4),
		doneCh:   make(chan struct{}),
	}
}

func (t *ioTerminal) Capabilities() Capabilities {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.caps
}

func (t *ioTerminal) ApplyCapabilities(caps Capabilities) {
	t.mu.Lock()
	if t.in == nil {
		caps.NoInput = true
	}
	t.caps = caps
	seq := ""
	if t.modes.Raw {
		seq = t.modes.syncCapabilities(caps)
	}
	t.mu.Unlock()
	if seq != "" {
		_, _ = t.Write([]byte(seq))
	}
}

func (t *ioTerminal) SetAltScreen(enabled bool) {
	t.mu.Lock()
	t.modes.AltScreen = enabled
	seq := ""
	if t.modes.Raw {
		seq = t.modes.syncCapabilities(t.caps)
	}
	t.mu.Unlock()
	if seq != "" {
		_, _ = t.Write([]byte(seq))
	}
}

func (t *ioTerminal) SetMouseMode(mode MouseMode) {
	t.mu.Lock()
	t.modes.Mouse = mode
	seq := ""
	if t.modes.Raw {
		seq = t.modes.syncCapabilities(t.caps)
	}
	t.mu.Unlock()
	if seq != "" {
		_, _ = t.Write([]byte(seq))
	}
}

func (t *ioTerminal) SetBracketedPaste(enabled bool) {
	t.mu.Lock()
	t.modes.BracketedPaste = enabled
	seq := ""
	if t.modes.Raw {
		seq = t.modes.syncCapabilities(t.caps)
	}
	t.mu.Unlock()
	if seq != "" {
		_, _ = t.Write([]byte(seq))
	}
}

func (t *ioTerminal) SetFocusReporting(enabled bool) {
	t.mu.Lock()
	t.modes.FocusReporting = enabled
	seq := ""
	if t.modes.Raw {
		seq = t.modes.syncCapabilities(t.caps)
	}
	t.mu.Unlock()
	if seq != "" {
		_, _ = t.Write([]byte(seq))
	}
}

func (t *ioTerminal) SetKittyKeyboardFlags(flags int) {
	t.mu.Lock()
	t.modes.KittyFlags = flags
	seq := ""
	if t.modes.Raw {
		seq = t.modes.syncCapabilities(t.caps)
	}
	t.mu.Unlock()
	if seq != "" {
		_, _ = t.Write([]byte(seq))
	}
}

func (t *ioTerminal) EnterRaw() error {
	t.mu.Lock()
	if t.modes.Raw {
		t.mu.Unlock()
		return nil
	}
	seq := t.modes.beginEnter(t.caps)
	t.mu.Unlock()
	if seq != "" {
		_, err := t.Write([]byte(seq))
		return err
	}
	return nil
}

func (t *ioTerminal) Restore() error {
	t.mu.Lock()
	seq := t.modes.endRestore(t.caps.SyncHold)
	t.mu.Unlock()
	if seq != "" {
		_, err := t.Write([]byte(seq))
		return err
	}
	return nil
}

func (t *ioTerminal) Size() (int, int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.w, t.h, nil
}

func (t *ioTerminal) ResizeCh() <-chan ResizeEvent { return t.resizeCh }

func (t *ioTerminal) ColorProfile() ColorProfile {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.caps.ColorProfile
}

func (t *ioTerminal) SetTitle(title string) error {
	_, err := t.Write([]byte(formatWindowTitle(title)))
	return err
}

func (t *ioTerminal) CopyClipboard(text string) error {
	t.mu.Lock()
	osc52 := t.caps.OSC52
	t.mu.Unlock()
	if !osc52 {
		return nil
	}
	_, err := t.Write([]byte(formatOSC52Selection("c", text)))
	return err
}

func (t *ioTerminal) CopyPrimaryClipboard(text string) error {
	t.mu.Lock()
	osc52 := t.caps.OSC52
	t.mu.Unlock()
	if !osc52 {
		return nil
	}
	_, err := t.Write([]byte(formatOSC52Selection("p", text)))
	return err
}

func (t *ioTerminal) Read(p []byte) (int, error) {
	if t.in == nil {
		<-t.doneCh
		return 0, io.EOF
	}
	return t.in.Read(p)
}

func (t *ioTerminal) Write(p []byte) (int, error) {
	t.outMu.Lock()
	defer t.outMu.Unlock()
	return t.out.Write(p)
}

func (t *ioTerminal) Close() error {
	_ = t.Restore()
	t.mu.Lock()
	if !t.closed {
		t.closed = true
		close(t.doneCh)
	}
	t.mu.Unlock()
	return nil
}
