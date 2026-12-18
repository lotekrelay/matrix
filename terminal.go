package matrix

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// ColorProfile specifies a terminal's supported ANSI/TrueColor output fidelity.
type ColorProfile uint8

// ColorProfile constants specify the terminal's supported color fidelity.
const (
	ProfileTrueColor ColorProfile = iota // 24-bit RGB SGR color output
	ProfileANSI256                       // 256-color indexed SGR output
	ProfileANSI16                        // 16-color standard ANSI SGR output
	ProfileNone                          // Monochrome output without SGR colors
	ProfilePlain                         // Plain text output with ANSI escapes and terminal modes disabled
)

// Capabilities describes terminal features, cell pixel geometry, background appearance,
// and host environment flags detected from environment variables and active terminal probing.
type Capabilities struct {
	ColorProfile      ColorProfile // Supported color output fidelity
	SyncOutput        bool         // DEC Mode 2026 synchronized rendering
	UnicodeCore       bool         // DEC Mode 2027 Unicode grapheme clustering
	KittyKeyboard     bool         // Kitty keyboard enhancement protocol (CSI > flags u)
	KittyGraphics     bool         // Kitty graphics protocol (APC G)
	ITerm2Graphics    bool         // iTerm2 Inline Image Protocol (OSC 1337;File=...)
	Sixel             bool         // DEC Sixel graphics (DA1 attribute 4)
	RoundedCaps       bool         // Native GPU/vector rounded pill end-caps (U+E0B6/U+E0B4)
	MouseSGR          bool         // SGR 1006 extended mouse coordinates
	MouseShapes       bool         // Mouse pointer shapes via OSC 22 (kitty, Ghostty, foot, xterm)
	OSC52             bool         // Clipboard read/write via OSC 52
	OSC8              bool         // Clickable hyperlinks via OSC 8
	ColorSchemeNotify bool         // DEC Mode 2031 live dark/light color-scheme notifications
	GraphicsPinned    bool         // KittyGraphics/Sixel pinned via MATRIX_GRAPHICS
	SyncHold          bool         // Hold DEC 2026 open between frames (Konsole)
	ColorKeyedGlyphs  bool         // Glyph cache keyed by cell colors: each new (glyph, fg, bg) is rasterized (xterm.js)
	NoInput           bool         // Input stream absent (suppresses all terminal queries)

	ForegroundColor  Color // Probed terminal default foreground color (OSC 10)
	HasForeground    bool  // Whether ForegroundColor was detected
	BackgroundColor  Color // Probed terminal default background color (OSC 11)
	HasBackground    bool  // Whether background color or dark/light polarity was detected
	BackgroundIsDark bool  // Whether the terminal background is dark

	CellWidthPx  int    // Terminal cell width in pixels (0 if unknown)
	CellHeightPx int    // Terminal cell height in pixels (0 if unknown)
	TerminalName string // Terminal emulator name reported by XTVERSION
	Probed       bool   // Whether active startup capability probing received a response

	InVSCode bool // Running inside the VS Code integrated terminal
	InTmux   bool // Running inside a tmux session
	InScreen bool // Running inside a GNU Screen session
	InSSH    bool // Running inside an SSH session
}

// SupportsPixels reports whether the host terminal supports native in-terminal pixel rendering.
func (c Capabilities) SupportsPixels() bool {
	return c.KittyGraphics || c.ITerm2Graphics || c.Sixel
}

// Terminal abstracts raw terminal I/O so local TTYs, SSH/WebSocket transports, and headless
// test simulators work with [WithTerminal].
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

// ClipboardReader is an optional interface implemented by [Terminal] backends
// that support reading host clipboard contents synchronously.
type ClipboardReader interface {
	ReadClipboard() (string, error)
}

// ProgramResume describes how a supporting terminal emulator can relaunch or resume the
// application after a terminal restart via the Program Resume Protocol (OSC 7577).
type ProgramResume struct {
	Command string   // Executable path or command name to relaunch
	Args    []string // Arguments passed to Command (or full argv if Command is empty)
	Dir     string   // Working directory for the relaunched process
	Label   string   // Human-readable session label shown by the terminal emulator
}

// DetectCapabilities inspects active process environment variables to initialize conservative terminal [Capabilities].
func DetectCapabilities() Capabilities {
	return detectCapabilitiesFromEnv(os.Getenv)
}

// DetectCapabilitiesEnv detects terminal [Capabilities] from an [os.Environ]-formatted KEY=VALUE slice.
func DetectCapabilitiesEnv(env []string) Capabilities {
	return detectCapabilitiesFromEnv(envLookup(env))
}

// errInputSignaled is returned by a terminal's Read when a termination signal, rather than the
// end of its input, stopped it, so Run can report [ErrInterrupted].
var errInputSignaled = errors.New("matrix: input ended by a termination signal")

// Internal optional interfaces implemented by Matrix's built-in TTY and I/O backends.
type (
	mouseModeController      interface{ SetMouseMode(mode MouseMode) }
	bracketedPasteController interface{ SetBracketedPaste(enabled bool) }
	focusReportingController interface{ SetFocusReporting(enabled bool) }
	kittyKeyboardController  interface{ SetKittyKeyboardFlags(flags int) }
	signalController         interface{ SetWithoutSignals(without bool) }
	suspendController        interface{ SuspendProcess() error }
	ttyFilesProvider         interface {
		TTYFiles() (in *os.File, out *os.File)
	}
	outputGate interface {
		GateOutputOnSuspend()
		ResumeOutput()
	}
	inputPauser interface {
		PauseInput()
		ResumeInput()
	}
	primaryClipboardCopier interface{ CopyPrimaryClipboard(text string) error }
)

func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

var (
	trueColorTermNames = []string{
		"kitty", "ghostty", "wezterm", "alacritty", "foot", "contour", "iterm",
	}
	trueColorVersionNames = []string{
		"mintty", "kitty", "ghostty", "wezterm", "alacritty", "foot", "iterm",
		"rio", "contour", "konsole", "vte", "vscode", "windows terminal",
	}
	roundedCapVersionNames = []string{
		"kitty", "ghostty", "wezterm", "iterm", "vscode", "xterm.js",
		"windows terminal", "rio", "tabby", "warp", "zed",
	}
)

// envLookup returns a key lookup closure over an [os.Environ]-formatted KEY=VALUE slice.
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
	hasKonsole := getenv("KONSOLE_VERSION") != ""
	isLegacy := t == "dumb" || t == "linux" || tp == "apple_terminal"
	isKonsole := hasKonsole && tp == "" && !inTmux && !inScreen && !inVSCode &&
		!isKitty && !isGhostty && !isWezTerm && !isAlacritty && !isFoot && !isWT

	noColor := getenv("NO_COLOR") != ""
	cliColor := strings.TrimSpace(getenv("CLICOLOR"))
	cliForce := false
	if v := strings.TrimSpace(getenv("CLICOLOR_FORCE")); v != "" && v != "0" {
		cliForce = true
	}
	fc := strings.ToLower(strings.TrimSpace(getenv("FORCE_COLOR")))
	forceOff := fc == "0" || fc == "false"
	forceOn := fc != "" && !forceOff
	forced := !noColor && (cliForce || forceOn)

	profile := ProfileANSI256
	ct := strings.ToLower(getenv("COLORTERM"))
	switch {
	case t == "dumb" && !forced:
		profile = ProfilePlain
	case noColor:
		profile = ProfileNone
	case (cliColor == "0" || forceOff) && !forced:
		profile = ProfileNone
	case strings.Contains(ct, "truecolor") || strings.Contains(ct, "24bit"),
		strings.Contains(t, "direct") || containsAny(t, trueColorTermNames...):
		profile = ProfileTrueColor
	case !inScreen && (isKitty || isGhostty || isWezTerm || isWT || hasKonsole || getenv("VTE_VERSION") != "" ||
		tp == "iterm.app" || tp == "vscode" || tp == "hyper" || tp == "mintty" || tp == "rio" || tp == "warpterminal" || tp == "tabby" || tp == "zed"):
		profile = ProfileTrueColor
	case strings.Contains(t, "256color"):
		profile = ProfileANSI256
	case t == "dumb":
		profile = ProfileANSI16
	case t == "", t == "linux", t == "ansi", t == "cygwin", t == "screen", t == "tmux", t == "eterm",
		strings.HasPrefix(t, "vt"), strings.HasPrefix(t, "cons"):
		profile = ProfileANSI16
	}
	if !noColor && forceOn {
		switch fc {
		case "3", "truecolor", "24bit":
			profile = ProfileTrueColor
		case "2", "256":
			if profile > ProfileANSI256 {
				profile = ProfileANSI256
			}
		}
	}

	caps := Capabilities{
		ColorProfile:   profile,
		SyncOutput:     !isLegacy,
		UnicodeCore:    !inTmux && !inScreen && (isKitty || isGhostty || isWezTerm || isFoot),
		SyncHold:       isKonsole && !isLegacy,
		MouseSGR:       t != "dumb",
		MouseShapes:    !inTmux && !inScreen && (isKitty || isGhostty || isFoot),
		OSC52:          !isLegacy,
		OSC8:           !isLegacy,
		KittyKeyboard:  !inTmux && !inVSCode && (isKitty || isGhostty || isWezTerm || isAlacritty || isFoot || isITerm),
		KittyGraphics:  !inTmux && !inScreen && !inVSCode && (isKitty || isGhostty || isWezTerm),
		ITerm2Graphics: !inTmux && !inScreen && (isITerm || inVSCode || isWezTerm || tp == "tabby" || tp == "warpterminal" || tp == "rio" || tp == "mintty"),
		Sixel:          !inTmux && !inScreen && isFoot,
		RoundedCaps: !isLegacy && (isKitty || isGhostty || isWezTerm || inVSCode || isWT || isITerm ||
			tp == "warpterminal" || tp == "zed" || tp == "rio" || tp == "tabby"),
		// VS Code and its forks, Hyper and Tabby all draw with xterm.js.
		ColorKeyedGlyphs: !isLegacy && (inVSCode || tp == "hyper" || tp == "tabby"),
		InVSCode:         inVSCode,
		InTmux:           inTmux,
		InScreen:         inScreen,
		InSSH:            inSSH,
	}
	if dark, ok := detectColorFGBGDark(getenv("COLORFGBG")); ok {
		caps.HasBackground = true
		caps.BackgroundIsDark = dark
	}
	pinGraphics(&caps, getenv("MATRIX_GRAPHICS"))
	sanitizePlainCapabilities(&caps)
	return caps
}

func sanitizePlainCapabilities(caps *Capabilities) {
	if caps.ColorProfile != ProfilePlain {
		return
	}
	caps.SyncOutput = false
	caps.SyncHold = false
	caps.UnicodeCore = false
	caps.KittyKeyboard = false
	caps.KittyGraphics = false
	caps.ITerm2Graphics = false
	caps.Sixel = false
	caps.MouseSGR = false
	caps.MouseShapes = false
	caps.OSC52 = false
	caps.OSC8 = false
	caps.ColorSchemeNotify = false
}

func envColorForced(getenv func(string) string) bool {
	if getenv == nil || getenv("NO_COLOR") != "" {
		return false
	}
	if v := strings.TrimSpace(getenv("CLICOLOR_FORCE")); v != "" && v != "0" {
		return true
	}
	if v := strings.ToLower(strings.TrimSpace(getenv("FORCE_COLOR"))); v != "" && v != "0" && v != "false" {
		return true
	}
	return false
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

// restoreWriteGrace bounds how long restoring the terminal waits to send its
// closing control sequences before it puts the tty/console back in cooked mode anyway.
const restoreWriteGrace = 250 * time.Millisecond

func mergeResizeEvent(prev, next ResizeEvent) ResizeEvent {
	next.Resumed = next.Resumed || prev.Resumed
	if (next.Width <= 0 || next.Height <= 0) && prev.Width > 0 && prev.Height > 0 {
		next.Width = prev.Width
		next.Height = prev.Height
	}
	return next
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
			ev = mergeResizeEvent(dropped, ev)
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

func (r ProgramResume) equal(o ProgramResume) bool {
	if r.Command != o.Command || r.Dir != o.Dir || r.Label != o.Label || len(r.Args) != len(o.Args) {
		return false
	}
	for i := range r.Args {
		if r.Args[i] != o.Args[i] {
			return false
		}
	}
	return true
}

func (r ProgramResume) active() bool {
	return r.Command != "" || len(r.Args) > 0
}

const (
	osc7577TokenEnv = "OSC7577_TOKEN"
	maxOSC7577Bytes = 2048
	maxOSC7577Args  = 64
)

func signOSC7577(body, token string) string {
	h := sha256.New()
	_, _ = io.WriteString(h, body)
	_, _ = io.WriteString(h, ":")
	_, _ = io.WriteString(h, token)
	return hex.EncodeToString(h.Sum(nil))
}

func formatProgramResume(token string, r ProgramResume) string {
	if token == "" {
		return ""
	}
	var argv []string
	if r.Command != "" {
		argv = make([]string, 0, 1+len(r.Args))
		argv = append(argv, r.Command)
		argv = append(argv, r.Args...)
	} else if len(r.Args) > 0 {
		argv = r.Args
	}
	if len(argv) == 0 {
		return seqClearProgramResume(token)
	}
	if len(argv) > maxOSC7577Args {
		return ""
	}
	var sb strings.Builder
	sb.Grow(128)
	sb.WriteString("pid=")
	sb.WriteString(strconv.Itoa(os.Getpid()))
	sb.WriteString(":time=")
	sb.WriteString(strconv.FormatInt(time.Now().Unix(), 10))
	sb.WriteString(":argv=")
	for i, arg := range argv {
		if i > 0 {
			sb.WriteByte(',')
		}
		sb.WriteString(base64.StdEncoding.EncodeToString([]byte(arg)))
	}
	if r.Dir != "" {
		sb.WriteString(":cwd=")
		sb.WriteString(base64.StdEncoding.EncodeToString([]byte(r.Dir)))
	}
	if label := sanitizeOSCString(r.Label); label != "" {
		sb.WriteString(":label=")
		sb.WriteString(base64.StdEncoding.EncodeToString([]byte(label)))
	}
	body := sb.String()
	if len(body)+len(":mac=")+64 > maxOSC7577Bytes {
		return ""
	}
	return "\x1b]7577;" + body + ":mac=" + signOSC7577(body, token) + "\x1b\\"
}

func seqClearProgramResume(token string) string {
	if token == "" {
		return ""
	}
	body := "pid=" + strconv.Itoa(os.Getpid()) + ":time=" + strconv.FormatInt(time.Now().Unix(), 10) + ":clear=1"
	return "\x1b]7577;" + body + ":mac=" + signOSC7577(body, token) + "\x1b\\"
}

type modeTracker struct {
	Raw              bool
	AltScreen        bool
	AltScreenEntered bool
	CursorHidden     bool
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
		ActiveMouse:    MouseModeNone,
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
	if prev == MouseModeInherit {
		prev = MouseModeNone
	}
	if next == MouseModeInherit {
		next = MouseModeNone
	}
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

func syncBoolMode(sb *strings.Builder, on *bool, want bool, enableSeq, disableSeq string) {
	if want && !*on {
		sb.WriteString(enableSeq)
		*on = true
	} else if !want && *on {
		sb.WriteString(disableSeq)
		*on = false
	}
}

func (m *modeTracker) syncModes(sb *strings.Builder, caps Capabilities) {
	if caps.ColorProfile == ProfilePlain {
		return
	}
	syncBoolMode(sb, &m.UnicodeCoreOn, caps.UnicodeCore && caps.ColorProfile != ProfileNone && caps.ColorProfile != ProfilePlain, seqEnableUnicodeCore, seqDisableUnicodeCore)
	syncBoolMode(sb, &m.BracketedPasteOn, m.BracketedPaste && !caps.NoInput, seqEnableBracketPaste, seqDisableBracketPaste)
	syncBoolMode(sb, &m.FocusReportingOn, m.FocusReporting && !caps.NoInput, seqEnableFocus, seqDisableFocus)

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

	syncBoolMode(sb, &m.ModifyOtherOn, !wantKitty && caps.MouseSGR && !caps.InScreen && !caps.NoInput && caps.Probed, seqEnableModifyOtherKeys, seqDisableModifyOtherKeys)
	syncBoolMode(sb, &m.SchemeNotifyOn, caps.ColorSchemeNotify && !caps.NoInput, seqEnableColorSchemeNotify, seqDisableColorSchemeNotify)
}

func (m *modeTracker) beginEnter(caps Capabilities) string {
	m.Raw = true
	if caps.ColorProfile == ProfilePlain {
		m.AltScreenEntered = false
		m.CursorHidden = false
		return ""
	}
	m.AltScreenEntered = m.AltScreen
	m.CursorHidden = true
	var sb strings.Builder
	sb.Grow(96)
	if m.AltScreenEntered {
		sb.WriteString(seqEnterAltScreen)
	}
	sb.WriteString(seqHideCursor)
	m.syncModes(&sb, caps)
	return sb.String()
}

func (m *modeTracker) endRestore(syncHold bool) string {
	if !m.Raw {
		return ""
	}
	m.Raw = false
	mouseActive := m.ActiveMouse == MouseModeCell || m.ActiveMouse == MouseModeAll
	if !m.CursorHidden && !m.AltScreenEntered && !m.SchemeNotifyOn && !m.KittyPushed &&
		!m.ModifyOtherOn && !m.FocusReportingOn && !m.BracketedPasteOn &&
		!mouseActive && !m.UnicodeCoreOn {
		m.ActiveMouse = MouseModeNone
		return ""
	}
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
	if mouseActive {
		sb.WriteString(seqDisableMouse)
	}
	m.ActiveMouse = MouseModeNone
	if m.UnicodeCoreOn {
		sb.WriteString(seqDisableUnicodeCore)
		m.UnicodeCoreOn = false
	}
	if m.CursorHidden {
		sb.WriteString(seqResetSGR)
		sb.WriteString(seqShowCursor)
		m.CursorHidden = false
	}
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
	if !m.Raw || caps.ColorProfile == ProfilePlain {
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

	m.syncModes(&sb, caps)
	return sb.String()
}

// terminalBase holds capability/mode tracking and OSC helpers shared by built-in [Terminal] backends.
type terminalBase struct {
	mu       sync.Mutex
	modes    modeTracker
	caps     Capabilities
	resizeCh chan ResizeEvent
	writeSeq func(string) error
	writeOut func(string) error // used by SetTitle/CopyClipboard; defaults to writeSeq when nil
	onAlt    func(bool)
	onCaps   func(*Capabilities)
}

func (b *terminalBase) initBase(caps Capabilities, resizeBuf int, writeSeq, writeOut func(string) error) {
	b.modes = newModeTracker(true)
	b.caps = caps
	b.resizeCh = make(chan ResizeEvent, resizeBuf)
	b.writeSeq = writeSeq
	b.writeOut = writeOut
}

func (b *terminalBase) syncModesSeqLocked() (string, func(string) error) {
	if !b.modes.Raw {
		return "", nil
	}
	return b.modes.syncCapabilities(b.caps), b.writeSeq
}

func emitSyncSeq(seq string, writeSeq func(string) error) {
	if seq != "" && writeSeq != nil {
		_ = writeSeq(seq)
	}
}

func (b *terminalBase) liveWriterLocked() func(string) error {
	if b.writeOut != nil {
		return b.writeOut
	}
	return b.writeSeq
}

func (b *terminalBase) Capabilities() Capabilities {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.caps
}

func (b *terminalBase) ApplyCapabilities(caps Capabilities) {
	b.mu.Lock()
	if caps.CellWidthPx == 0 && b.caps.CellWidthPx > 0 {
		caps.CellWidthPx = b.caps.CellWidthPx
	}
	if caps.CellHeightPx == 0 && b.caps.CellHeightPx > 0 {
		caps.CellHeightPx = b.caps.CellHeightPx
	}
	if caps.TerminalName == "" && b.caps.TerminalName != "" {
		caps.TerminalName = b.caps.TerminalName
	}
	if b.onCaps != nil {
		b.onCaps(&caps)
	}
	sanitizePlainCapabilities(&caps)
	b.caps = caps
	seq, writeSeq := b.syncModesSeqLocked()
	b.mu.Unlock()
	emitSyncSeq(seq, writeSeq)
}

func (b *terminalBase) SetAltScreen(enabled bool) {
	b.mu.Lock()
	b.modes.AltScreen = enabled
	if b.onAlt != nil {
		b.onAlt(enabled)
	}
	seq, writeSeq := b.syncModesSeqLocked()
	b.mu.Unlock()
	emitSyncSeq(seq, writeSeq)
}

func (b *terminalBase) SetMouseMode(mode MouseMode) {
	b.mu.Lock()
	b.modes.Mouse = mode
	seq, writeSeq := b.syncModesSeqLocked()
	b.mu.Unlock()
	emitSyncSeq(seq, writeSeq)
}

func (b *terminalBase) SetBracketedPaste(enabled bool) {
	b.mu.Lock()
	b.modes.BracketedPaste = enabled
	seq, writeSeq := b.syncModesSeqLocked()
	b.mu.Unlock()
	emitSyncSeq(seq, writeSeq)
}

func (b *terminalBase) SetFocusReporting(enabled bool) {
	b.mu.Lock()
	b.modes.FocusReporting = enabled
	seq, writeSeq := b.syncModesSeqLocked()
	b.mu.Unlock()
	emitSyncSeq(seq, writeSeq)
}

func (b *terminalBase) SetKittyKeyboardFlags(flags int) {
	b.mu.Lock()
	b.modes.KittyFlags = flags
	seq, writeSeq := b.syncModesSeqLocked()
	b.mu.Unlock()
	emitSyncSeq(seq, writeSeq)
}

func (b *terminalBase) ResizeCh() <-chan ResizeEvent { return b.resizeCh }

func (b *terminalBase) ColorProfile() ColorProfile {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.caps.ColorProfile
}

func (b *terminalBase) SetTitle(title string) error {
	b.mu.Lock()
	plain := b.caps.ColorProfile == ProfilePlain
	fn := b.liveWriterLocked()
	b.mu.Unlock()
	if plain || fn == nil {
		return nil
	}
	return fn(formatWindowTitle(title))
}

func (b *terminalBase) copySelection(sel, text string) error {
	b.mu.Lock()
	osc52 := b.caps.OSC52
	fn := b.liveWriterLocked()
	b.mu.Unlock()
	if !osc52 || fn == nil {
		return nil
	}
	return fn(formatOSC52Selection(sel, text))
}

func (b *terminalBase) CopyClipboard(text string) error {
	return b.copySelection("c", text)
}

func (b *terminalBase) CopyPrimaryClipboard(text string) error {
	return b.copySelection("p", text)
}

func openTTYStreamFallback(cur *os.File, path string, flag int) (f *os.File, owned bool) {
	if isFileTTY(cur) {
		return cur, false
	}
	if tty, err := os.OpenFile(path, flag, 0); err == nil {
		return tty, true
	}
	return cur, false
}

// ioTerminal wraps arbitrary io.Reader / io.Writer streams (for [WithIO] and [WithOutput] when not
// backed by a platform TTY). When in is nil, input reading blocks quietly until Close and all
// terminal queries are suppressed.
type ioTerminal struct {
	terminalBase
	outMu  sync.Mutex
	in     io.Reader
	out    io.Writer
	w, h   int
	doneCh chan struct{}
	closed bool
}

func newIOTerminal(in io.Reader, out io.Writer, caps Capabilities) *ioTerminal {
	if out == nil {
		out = io.Discard
	}
	if in == nil {
		caps.NoInput = true
	}
	t := &ioTerminal{
		in:     in,
		out:    out,
		w:      80,
		h:      24,
		doneCh: make(chan struct{}),
	}
	t.initBase(caps, 4, func(seq string) error {
		_, err := t.Write([]byte(seq))
		return err
	}, nil)
	if in == nil {
		t.onCaps = func(c *Capabilities) { c.NoInput = true }
	}
	return t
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
