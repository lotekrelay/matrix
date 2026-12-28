package matrix

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"
)

// drawsInsetCorners reports whether the terminal is known to draw the corners of [borderInset] itself, since
// few fonts have them.
func (c Capabilities) drawsInsetCorners() bool {
	return c.ColorKeyedGlyphs || c.KittyGraphics || c.Sixel
}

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

// setDefaultColors takes over what from knows of the terminal's default colors.
func (c *Capabilities) setDefaultColors(from Capabilities) {
	c.ForegroundColor, c.HasForeground = from.ForegroundColor, from.HasForeground
	c.BackgroundColor, c.HasBackground, c.BackgroundIsDark = from.BackgroundColor, from.HasBackground, from.BackgroundIsDark
}

// Terminal abstracts raw terminal I/O so local TTYs, SSH/WebSocket transports, and headless
// test simulators work with [WithTerminal].
//
// These methods are all a full interactive backend needs. The runtime learns what the terminal can do by
// asking it through Write and Read, and writes the sequences of the modes it wants (alternate screen,
// hidden cursor, mouse, bracketed paste, focus reports, keyboard protocol) through Write itself, after
// EnterRaw and before Restore. Further interfaces that a backend may implement:
//   - [CapabilityNegotiator] has it say what the terminal can do and learn what the runtime found out.
//   - [ModeSetter] has it enter and leave the terminal modes in place of the runtime.
//   - [TerminalReleaser] has it give up its input, and name its files, for [Root.Exec] and
//     [Root.ReleaseTerminal].
//   - [EventReader] has it deliver input that does not come as bytes.
//   - [ClipboardReader] has it read the system clipboard without asking the terminal.
//
// Suspending the process ([Root.Suspend], Ctrl+Z) and intercepting its signals ([FeatureSignals]) concern
// the terminal the process was started from, so only the backends of this package do that.
type Terminal interface {
	// Read waits for input and returns it as the terminal sent it. It runs on a goroutine of its own.
	// [io.EOF] or any other error ends the input and with it [Root.Run], as [ErrInterrupted] if the
	// error is [ErrInputSignaled]. Close must end a waiting Read.
	io.Reader
	// Write sends output to the terminal unchanged. The runtime makes one call at a time.
	io.Writer
	// EnterRaw has input arrive unechoed, byte by byte and with no key turned into a signal, and output
	// pass unprocessed, where the transport has such a mode. It must not write mode sequences unless the
	// backend is a [ModeSetter]. The runtime calls it when it starts and again after each Restore that
	// lent the terminal to another program.
	EnterRaw() error
	// Restore undoes EnterRaw. It can be called more than once, and after Close.
	Restore() error
	// Size returns the size in cells. With an error the runtime uses 80 by 24 or the last known size.
	Size() (width, height int, err error)
	// ResizeCh delivers each new size. It can be nil if [Root.Dispatch] is given a [ResizeEvent] instead.
	ResizeCh() <-chan ResizeEvent
	// ColorProfile is the color output to begin with, which the startup probe can raise. [ProfilePlain]
	// rules out every escape sequence.
	ColorProfile() ColorProfile
	// SetTitle sets the title of the terminal's window.
	SetTitle(title string) error
	// CopyClipboard puts text on the system clipboard of the user. It returns an error, such as
	// [ErrNoClipboard], if it cannot.
	CopyClipboard(text string) error
	// Close ends the use of the terminal for good.
	Close() error
}

// ErrNoClipboard is the error of copying to a terminal without clipboard access (OSC 52).
var ErrNoClipboard = errors.New("matrix: terminal has no clipboard access")

// ErrInputSignaled is returned by [Terminal.Read] when a termination signal, rather than the end of the
// input, stopped it. [Root.Run] then returns [ErrInterrupted].
var ErrInputSignaled = errors.New("matrix: input ended by a termination signal")

// CapabilityNegotiator is an optional interface of [Terminal] backends that keep the [Capabilities] of the
// terminal. Without it the runtime keeps them, starting from a color terminal with SGR mouse reports
// or from [WithEnv].
type CapabilityNegotiator interface {
	// Capabilities returns those in effect. The runtime asks for them on every frame.
	Capabilities() Capabilities
	// ApplyCapabilities replaces them with what options and the startup probe have established.
	ApplyCapabilities(Capabilities)
}

// TerminalModes is the set of modes the runtime wants a terminal to be in while it is raw.
type TerminalModes struct {
	AltScreen      bool      // Draw on the alternate screen rather than inline below the prompt.
	Mouse          MouseMode // Pointer tracking, never [MouseModeInherit].
	BracketedPaste bool      // DEC mode 2004 bracketed paste.
	FocusReporting bool      // DEC mode 1004 window focus reports.
	KittyKeyboard  int       // Kitty keyboard protocol flags to request, 0 for none.
}

// ModeSetter is an optional interface of [Terminal] backends that hold the terminal modes themselves.
// The runtime then writes no mode sequences: EnterRaw has to enter the modes set last, as far as the
// terminal has them, and hide the cursor, and Restore has to undo that. SetModes is called before
// [Terminal.EnterRaw] and again, with immediate effect on a raw terminal, whenever a mounted [Window]
// changes the modes.
type ModeSetter interface {
	SetModes(TerminalModes)
}

// TerminalReleaser is an optional interface of [Terminal] backends that can lend the terminal to another
// program for [Root.Exec] and [Root.ReleaseTerminal]. Without it a waiting Read goes on, and competes
// with that program for the input if both read the same stream, and Exec gives the program the
// standard streams of the process.
type TerminalReleaser interface {
	// PauseInput makes the waiting Read leave the input alone until ResumeInput. Read does not return
	// for that, and PauseInput does not return before it is so.
	PauseInput()
	ResumeInput()
	// TTYFiles returns the files a program run by [Root.Exec] talks to the terminal with. In place of a
	// nil one it gets that of the process.
	TTYFiles() (in, out *os.File)
}

// EventReader is an optional interface of [Terminal] backends that get some of their input as events, such
// as the Windows console, which can report the mouse and the window focus beside the keys. A backend that
// wraps the one of [OpenTTY] has to pass these on.
type EventReader interface {
	// ReadEvents returns, without waiting, the events that came after the bytes Read returned last and
	// before those it returns next, in order: a [KeyEvent], [MouseEvent] or [PasteEvent], or one that
	// another EventReader returned. The runtime calls it after every Read, on the same goroutine, and
	// handles the events after the bytes of that Read. Read has to return for an event to be seen, if
	// need be with no bytes and no error.
	ReadEvents() []Event
}

// ClipboardReader is an optional interface of [Terminal] backends that can read the system clipboard
// themselves. [ClipboardHandle] asks it first, and falls back to OSC 52, or else to the text copied
// last, when it returns an error. It can be called while another goroutine is in Write.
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

// DetectCapabilities detects conservative terminal [Capabilities] from env, an
// [os.Environ]-formatted KEY=VALUE slice such as the environment of one SSH session.
// A nil env reads the environment of the process.
func DetectCapabilities(env []string) Capabilities {
	if env == nil {
		return detectCapabilitiesFromEnv(os.Getenv)
	}
	return detectCapabilitiesFromEnv(envLookup(env))
}

// The optional interfaces of the backends that belong to the terminal the process was started from.
type (
	signalController interface{ setWithoutSignals(without bool) }
	// jobController is a terminal with a shell that can stop and continue the process. From a suspension
	// until the root says it has handled the resume it drops output, so a frame meant for the screen
	// before cannot land in the shell or on the screen after.
	jobController interface {
		runUnder(e *Root) // Names the root to turn to when a signal stops or ends the process.
		// suspendProcess restores the terminal and stops the process, unless it was asked for by
		// Root.requestSuspend and something else has done it since.
		suspendProcess(asked bool)
		suspendAsked() bool // Whether such a request is still to be met.
		outputHeld() bool
		resumeOutput()
	}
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

// parseColorEnv reads the variables by which users force color off or on, and returns the normalized
// FORCE_COLOR, which can name a level.
func parseColorEnv(getenv func(string) string) (noColor, forced bool, level string) {
	noColor = getenv("NO_COLOR") != ""
	cli := strings.TrimSpace(getenv("CLICOLOR_FORCE"))
	level = strings.ToLower(strings.TrimSpace(getenv("FORCE_COLOR")))
	forced = !noColor && (cli != "" && cli != "0" || level != "" && level != "0" && level != "false")
	return noColor, forced, level
}

// detectCapabilitiesFromEnv detects terminal capabilities from environment variables supplied by getenv.
func detectCapabilitiesFromEnv(getenv func(string) string) Capabilities {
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

	noColor, forced, level := parseColorEnv(getenv)
	colorOff := strings.TrimSpace(getenv("CLICOLOR")) == "0" || level == "0" || level == "false"

	profile := ProfileANSI256
	ct := strings.ToLower(getenv("COLORTERM"))
	switch {
	case t == "dumb" && !forced:
		profile = ProfilePlain
	case noColor:
		profile = ProfileNone
	case colorOff && !forced:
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
	if !noColor {
		switch level {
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
		UnicodeCore:    !inTmux && !inScreen && (isGhostty || isWezTerm || isFoot),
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
		flags |= 4 | 8 | 16 // Without its alternates and text a key does not say what it types.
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

func formatWindowTitle(title string) string {
	return "\x1b]2;" + scrubText(title, "", "") + "\x07"
}

func formatOSCColor(code int, c Color) string {
	return fmt.Sprintf("\x1b]%d;%s\x07", code, c.HexString())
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

// isAlnumOr reports whether r is an ASCII letter or digit, or one of extra.
func isAlnumOr(r rune, extra string) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune(extra, r)
}

// sanitizeOSC7501Val keeps the characters the Program Status Protocol allows in a value:
// [A-Za-z0-9_.,+/=-].
func sanitizeOSC7501Val(s string) string {
	return strings.Map(func(r rune) rune {
		if isAlnumOr(r, "_.,+/=-") {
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
			if isAlnumOr(r, "_.+-") {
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
	if ps.Percent.Set {
		sb.WriteString(":progress=")
		sb.WriteString(strconv.Itoa(min(100, max(0, ps.Percent.Val))))
	}
	if msg := scrubText(ps.Message, "", ""); msg != "" {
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

// formatOSC7577 encodes fields as a signed message about this process.
func formatOSC7577(token, fields string) string {
	if token == "" {
		return ""
	}
	body := "pid=" + strconv.Itoa(os.Getpid()) + ":time=" + strconv.FormatInt(time.Now().Unix(), 10) + ":" + fields
	return "\x1b]7577;" + body + ":mac=" + signOSC7577(body, token) + "\x1b\\"
}

// formatProgramResume encodes r, or clears the resume command when r is empty or too long to send.
func formatProgramResume(token string, r ProgramResume) string {
	argv := r.Args
	if r.Command != "" {
		argv = append([]string{r.Command}, r.Args...)
	}
	if len(argv) == 0 || len(argv) > maxOSC7577Args {
		return seqClearProgramResume(token)
	}
	b64 := func(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }
	args := make([]string, len(argv))
	for i, arg := range argv {
		args[i] = b64(arg)
	}
	fields := "argv=" + strings.Join(args, ",")
	if r.Dir != "" {
		fields += ":cwd=" + b64(r.Dir)
	}
	if label := scrubText(r.Label, "", ""); label != "" {
		fields += ":label=" + b64(label)
	}
	seq := formatOSC7577(token, fields)
	if len(seq)-len("\x1b]7577;\x1b\\") > maxOSC7577Bytes {
		return seqClearProgramResume(token)
	}
	return seq
}

func seqClearProgramResume(token string) string { return formatOSC7577(token, "clear=1") }

// modeTracker knows the modes a terminal is to be in while it is raw and those it is in.
type modeTracker struct {
	Raw bool
	TerminalModes

	AltScreenOn      bool
	CursorHidden     bool
	UnicodeCoreOn    bool
	BracketedPasteOn bool
	FocusReportingOn bool
	ActiveMouse      MouseMode
	ModifyOtherOn    bool
	SchemeNotifyOn   bool
	KittyPushed      int // The flags pushed, 0 for none.
}

func newModeTracker(modes TerminalModes) modeTracker {
	return modeTracker{TerminalModes: modes, ActiveMouse: MouseModeNone}
}

func (m *modeTracker) wantMouse(caps Capabilities) MouseMode {
	if !caps.MouseSGR || caps.NoInput {
		return MouseModeNone
	}
	return m.Mouse
}

// sync returns what takes the terminal from the modes it is in to those it is to be in: the ones asked
// for, as far as caps has them, while it is raw, and none otherwise.
func (m *modeTracker) sync(caps Capabilities) string {
	raw := m.Raw && caps.ColorProfile != ProfilePlain
	input := raw && !caps.NoInput
	var sb strings.Builder
	set := func(on *bool, want bool, enable, disable string) (changed bool) {
		if *on == want {
			return false
		}
		*on = want
		if want {
			sb.WriteString(enable)
		} else {
			sb.WriteString(disable)
		}
		return true
	}

	if m.CursorHidden && !raw && caps.SyncHold {
		sb.WriteString(seqEndSyncOutput)
	}
	keys := 0
	if input && caps.KittyKeyboard {
		keys = m.KittyKeyboard
	}
	alt := raw && m.AltScreen
	if m.KittyPushed != 0 && (keys != m.KittyPushed || alt != m.AltScreenOn) {
		// Each screen has a stack of keyboard flags of its own.
		sb.WriteString(seqPopKittyKeyboard)
		m.KittyPushed = 0
	}
	// Scroll margins outlive the alternate screen, so a frame cut off between setting and
	// resetting them would leave the shell scrolling inside a band.
	if set(&m.AltScreenOn, alt, seqEnterAltScreen, seqResetScrollRegion+seqExitAltScreen) && raw {
		m.CursorHidden = false
	}
	set(&m.CursorHidden, raw, seqHideCursor, seqResetSGR+seqShowCursor)
	set(&m.UnicodeCoreOn, raw && caps.UnicodeCore && caps.ColorProfile != ProfileNone, seqEnableUnicodeCore, seqDisableUnicodeCore)
	set(&m.BracketedPasteOn, input && m.BracketedPaste, seqEnableBracketPaste, seqDisableBracketPaste)
	set(&m.FocusReportingOn, input && m.FocusReporting, seqEnableFocus, seqDisableFocus)
	mouse := MouseModeNone
	if input {
		mouse = m.wantMouse(caps)
	}
	if mouse != m.ActiveMouse {
		if m.ActiveMouse != MouseModeNone {
			sb.WriteString(seqDisableMouse)
		}
		switch mouse {
		case MouseModeCell:
			sb.WriteString(seqEnableMouseCell)
		case MouseModeAll:
			sb.WriteString(seqEnableMouseAll)
		}
		m.ActiveMouse = mouse
	}
	set(&m.ModifyOtherOn, input && keys == 0 && caps.MouseSGR && !caps.InScreen && caps.Probed, seqEnableModifyOtherKeys, seqDisableModifyOtherKeys)
	set(&m.SchemeNotifyOn, input && caps.ColorSchemeNotify, seqEnableColorSchemeNotify, seqDisableColorSchemeNotify)
	if keys != m.KittyPushed {
		sb.WriteString("\x1b[>")
		sb.WriteString(strconv.Itoa(keys))
		sb.WriteString("u")
		m.KittyPushed = keys
	}
	return sb.String()
}

// terminalBase is the skeleton of the built-in [Terminal] backends. A backend adds its [backend]
// methods, the source its input comes from and its size.
//
// Locks are taken in the order readMu, transMu, outMu, mu.
type terminalBase struct {
	self    backend
	mu      sync.Mutex
	modes   modeTracker
	caps    Capabilities
	noInput bool // There is no input to read, so nothing would answer a query.

	resizeCh       chan ResizeEvent // Nil in a backend that cannot tell when its size changes.
	withoutSignals atomic.Bool

	inFile, outFile *os.File   // The streams, where they are files.
	ttyIn, ttyOut   *os.File   // The terminals that raw mode applies to, nil on a side that has none.
	owned           []*os.File // Files that Close closes.
	fdMu            sync.RWMutex

	out     io.Writer
	outMu   sync.Mutex
	transMu sync.Mutex // Held while entering or leaving raw mode.
	closed  atomic.Bool
	stopCh  chan struct{} // Closed by Close.

	input      inputSource
	readMu     sync.Mutex    // Held by Read.
	pauseAckCh chan struct{} // Closed once no read is running, nil after that.
	resumeCh   chan struct{} // Closed by ResumeInput, nil unless input is paused.
	signaled   bool          // Read is to end with ErrInputSignaled.
}

// backend is what one kind of terminal does differently. terminalBase has the methods of a plain stream.
type backend interface {
	live() bool                     // Whether the screen is the application's to write to.
	onWrite(p []byte)               // Sees each frame before it is written, under outMu.
	setRaw(plain, mouse bool) error // Puts the terminals in raw mode, under transMu.
	setCooked() error               // Gives them the mode they had before the first setRaw, under transMu.
	onRestore()                     // Runs when the application leaves raw mode, under transMu.
}

func (b *terminalBase) live() bool              { return true }
func (b *terminalBase) onWrite([]byte)          {}
func (b *terminalBase) setRaw(bool, bool) error { return nil }
func (b *terminalBase) setCooked() error        { return nil }
func (b *terminalBase) onRestore()              {}

// inputSource is where the Read of a backend gets its bytes.
type inputSource interface {
	// read is called by one goroutine at a time. It returns errInputWoken, having taken no input,
	// when wake stops it or has been called since the last read.
	read(p []byte) (int, error)
	// wake stops the running read. A read that is just starting can miss it on some systems.
	wake()
	// close frees what the source holds beside the stream itself. No read runs or follows.
	close()
}

var errInputWoken = errors.New("matrix: input read was interrupted")

const (
	pauseInputGrace = 50 * time.Millisecond
	wakeInterval    = 10 * time.Millisecond
)

// streamInput reads an [io.Reader]. A read runs on a goroutine of its own, so wake always stops the
// wait for it, and stops the read itself where the reader has a working SetReadDeadline. What a read
// that cannot be stopped returns goes to the next call of read.
type streamInput struct {
	in      io.Reader // Nil blocks until wake.
	woken   chan struct{}
	pending chan struct{} // Closed when the running read has set data and err, nil when none runs.
	data    []byte
	err     error
}

func (s *streamInput) read(p []byte) (int, error) {
	if s.pending != nil || (len(s.data) == 0 && s.err == nil) {
		if s.pending == nil && s.in != nil {
			done, buf := make(chan struct{}), make([]byte, len(p))
			s.pending = done
			go func() {
				defer close(done)
				n, err := s.in.Read(buf)
				s.data, s.err = buf[:n], err
			}()
		}
		select {
		case <-s.pending:
			s.pending = nil
		case <-s.woken:
			d, ok := s.in.(interface{ SetReadDeadline(time.Time) error })
			if ok && s.pending != nil && d.SetReadDeadline(time.Now()) == nil {
				<-s.pending
				s.pending = nil
				_ = d.SetReadDeadline(time.Time{})
				if errors.Is(s.err, os.ErrDeadlineExceeded) {
					s.err = nil
				}
			}
			return 0, errInputWoken
		}
	}
	n := copy(p, s.data)
	s.data = s.data[n:]
	if len(s.data) > 0 {
		return n, nil
	}
	err := s.err
	s.err = nil
	return n, err
}

func (s *streamInput) wake() { notify(s.woken) }

func (s *streamInput) close() {}

func (b *terminalBase) initBase(self backend, in io.Reader, out io.Writer) (err error) {
	b.self = self
	b.inFile, _ = in.(*os.File)
	b.outFile, _ = out.(*os.File)
	if isFileTTY(b.inFile) {
		b.ttyIn = b.inFile
	}
	if isFileTTY(b.outFile) {
		b.ttyOut = b.outFile
	}
	b.out = out
	if out == nil {
		b.out = io.Discard
	}
	b.noInput = in == nil
	b.caps = DetectCapabilities(nil)
	b.caps.NoInput = b.noInput
	b.modes = newModeTracker((&options{Mouse: MouseModeAll}).modes())
	b.stopCh = make(chan struct{})
	if b.inFile != nil {
		b.input, err = newFileInput(b.inFile)
	} else {
		b.input = &streamInput{in: in, woken: make(chan struct{}, 1)}
	}
	return err
}

// pipedInput reports whether the input is a file or a pipe, where \n ends a line and nobody presses Ctrl+J.
func (b *terminalBase) pipedInput() bool { return b.inFile != nil && b.ttyIn == nil }

func (b *terminalBase) TTYFiles() (in, out *os.File) { return b.inFile, b.outFile }

func (b *terminalBase) setWithoutSignals(without bool) { b.withoutSignals.Store(without) }

// EnterRaw puts the terminal in raw mode and writes the sequences of the modes to hold.
func (b *terminalBase) EnterRaw() error {
	b.transMu.Lock()
	defer b.transMu.Unlock()
	return b.enterRaw()
}

// enterRaw is EnterRaw for a caller that holds transMu. Whoever ends the terminal meanwhile waits for
// transMu and then takes it out of raw mode.
func (b *terminalBase) enterRaw() error {
	b.mu.Lock()
	raw := b.modes.Raw
	plain := b.caps.ColorProfile == ProfilePlain
	mouse := b.modes.wantMouse(b.caps) != MouseModeNone
	b.mu.Unlock()
	if b.closed.Load() {
		return os.ErrClosed
	}
	if raw {
		return nil
	}
	if err := b.self.setRaw(plain, mouse); err != nil {
		return err
	}
	b.mu.Lock()
	b.modes.Raw = true
	b.mu.Unlock()
	writeBounded(&b.outMu, b.out, b.syncModes)
	return nil
}

func (b *terminalBase) Restore() error {
	b.transMu.Lock()
	defer b.transMu.Unlock()
	b.self.onRestore()
	return b.restore(func(seq string) string { return seq })
}

// restore takes the terminal out of raw mode, writing what wrap makes of the sequence that resets the
// modes. The caller holds transMu.
func (b *terminalBase) restore(wrap func(seq string) string) error {
	b.mu.Lock()
	raw := b.modes.Raw
	b.modes.Raw = false
	b.mu.Unlock()
	if !raw {
		return nil
	}
	writeBounded(&b.outMu, b.out, func() string { return wrap(b.syncModes()) })
	return b.self.setCooked()
}

func (b *terminalBase) raw() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.modes.Raw
}

// syncModes returns the sequence that brings the terminal to its modes. The caller holds outMu and writes
// it, so that sequences go out in the order they are made up in.
func (b *terminalBase) syncModes() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.modes.sync(b.caps)
}

// writeModes brings a raw terminal to its modes after they, or the capabilities, have changed.
func (b *terminalBase) writeModes() {
	if !b.raw() {
		return
	}
	b.outMu.Lock()
	defer b.outMu.Unlock()
	var seq string
	b.mu.Lock()
	if b.modes.Raw {
		seq = b.modes.sync(b.caps)
	}
	b.mu.Unlock()
	if seq != "" {
		_, _ = io.WriteString(b.out, seq)
	}
}

// writeBounded writes to out what seq returns, calling it with mu held. An output that has stopped
// draining (a stalled PTY, SSH session or pipe) blocks the write, possibly behind a frame write that
// never returns. The shell must still get its line editing back, so after a grace period this gives up.
func writeBounded(mu *sync.Mutex, out io.Writer, seq func() string) {
	var abandoned atomic.Bool
	if !waitBounded(restoreWriteGrace, func() {
		mu.Lock()
		defer mu.Unlock()
		if abandoned.Load() {
			return
		}
		if s := seq(); s != "" {
			_, _ = io.WriteString(out, s)
		}
	}) {
		abandoned.Store(true)
	}
}

// writable reports whether output may be written now, and the error for a write that finds it may not.
func (b *terminalBase) writable() (bool, error) {
	if b.closed.Load() {
		return false, os.ErrClosed
	}
	return b.self.live(), nil
}

// Write writes a frame. While the screen is not the application's the frame is dropped.
func (b *terminalBase) Write(p []byte) (int, error) {
	if ok, err := b.writable(); err != nil {
		return 0, err
	} else if !ok {
		return len(p), nil
	}
	b.outMu.Lock()
	defer b.outMu.Unlock()
	if ok, err := b.writable(); err != nil {
		return 0, err
	} else if !ok {
		return len(p), nil
	}
	b.self.onWrite(p)
	return b.out.Write(p)
}

// Read waits for input. It ends with [io.EOF] once the terminal is closed.
func (b *terminalBase) Read(p []byte) (int, error) {
	b.readMu.Lock()
	defer b.readMu.Unlock()
	for {
		if err := b.awaitInput(); err != nil {
			return 0, err
		}
		if n, err := b.input.read(p); !errors.Is(err, errInputWoken) {
			return n, err
		}
	}
}

// awaitInput returns once input is not paused, with the error that ends Read if there is one.
func (b *terminalBase) awaitInput() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	for b.resumeCh != nil && !b.closed.Load() {
		b.ackPauseLocked()
		resumed := b.resumeCh
		b.mu.Unlock()
		select {
		case <-resumed:
		case <-b.stopCh:
		}
		b.mu.Lock()
	}
	switch {
	case b.closed.Load():
		return io.EOF
	case b.signaled:
		return ErrInputSignaled
	}
	return nil
}

func (b *terminalBase) ackPauseLocked() {
	if b.pauseAckCh != nil {
		close(b.pauseAckCh)
		b.pauseAckCh = nil
	}
}

// wakeReader stops the running read until done is closed, and reports whether that was within grace.
func (b *terminalBase) wakeReader(done <-chan struct{}, grace time.Duration) bool {
	timer := time.NewTimer(grace)
	defer timer.Stop()
	retry := time.NewTicker(wakeInterval)
	defer retry.Stop()
	for {
		b.mu.Lock()
		b.input.wake()
		b.mu.Unlock()
		select {
		case <-done:
			return true
		case <-timer.C:
			return false
		case <-retry.C:
		}
	}
}

// PauseInput stops the running Read, so that another program can have the input, until ResumeInput.
func (b *terminalBase) PauseInput() {
	b.mu.Lock()
	if b.closed.Load() || b.resumeCh != nil {
		b.mu.Unlock()
		return
	}
	ack := make(chan struct{})
	b.pauseAckCh, b.resumeCh = ack, make(chan struct{})
	b.mu.Unlock()
	if b.readMu.TryLock() {
		// No Read is running, and one that starts finds the input paused.
		b.readMu.Unlock()
		return
	}
	b.wakeReader(ack, pauseInputGrace)
}

func (b *terminalBase) ResumeInput() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.resumeCh != nil {
		b.ackPauseLocked()
		close(b.resumeCh)
		b.resumeCh = nil
	}
}

// endInput has Read return ErrInputSignaled, and reports whether the terminal is still open for that.
func (b *terminalBase) endInput() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed.Load() {
		return false
	}
	b.signaled = true
	b.input.wake()
	return true
}

func (b *terminalBase) Close() error {
	b.mu.Lock()
	if b.closed.Swap(true) {
		b.mu.Unlock()
		return nil
	}
	close(b.stopCh)
	b.ackPauseLocked()
	b.mu.Unlock()

	idle := make(chan struct{})
	go func() {
		b.readMu.Lock()
		defer b.readMu.Unlock()
		close(idle)
	}()
	stopped := b.wakeReader(idle, defaultFlushGrace)
	err := b.Restore()
	if stopped {
		b.release()
	} else {
		go func() {
			<-idle
			b.release()
		}()
	}
	return err
}

func (b *terminalBase) release() {
	b.mu.Lock()
	b.input.close()
	b.mu.Unlock()
	b.fdMu.Lock()
	defer b.fdMu.Unlock()
	closeFiles(b.owned)
}

func closeFiles(files []*os.File) {
	for _, f := range files {
		_ = f.Close()
	}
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
	caps.NoInput = caps.NoInput || b.noInput
	sanitizePlainCapabilities(&caps)
	b.caps = caps
	b.mu.Unlock()
	b.writeModes()
}

func (b *terminalBase) SetModes(m TerminalModes) {
	b.mu.Lock()
	b.modes.TerminalModes = m
	b.mu.Unlock()
	b.writeModes()
}

func (b *terminalBase) ResizeCh() <-chan ResizeEvent { return b.resizeCh }

func (b *terminalBase) ColorProfile() ColorProfile { return b.Capabilities().ColorProfile }

func (b *terminalBase) SetTitle(title string) error {
	if b.ColorProfile() == ProfilePlain {
		return nil
	}
	_, err := io.WriteString(b, formatWindowTitle(title))
	return err
}

func (b *terminalBase) CopyClipboard(text string) error {
	if !b.Capabilities().OSC52 {
		return ErrNoClipboard
	}
	_, err := io.WriteString(b, formatOSC52Selection("c", text))
	return err
}

// isTTY reports whether stream is a file open on a terminal.
func isTTY(stream any) bool {
	f, ok := stream.(*os.File)
	return ok && isFileTTY(f)
}

// OpenTTY wraps the given OS input and output file descriptors in a platform-native raw [Terminal].
// Entering raw mode fails unless in is a terminal; out can be any file.
func OpenTTY(in, out *os.File) (Terminal, error) {
	return openTTY(in, out, nil)
}

// openTTY is OpenTTY with files that the terminal closes when it is closed, or right away on failure.
func openTTY(in, out *os.File, owned []*os.File) (Terminal, error) {
	if in == nil || out == nil {
		closeFiles(owned)
		return nil, os.ErrInvalid
	}
	t, err := newTTYTerminal(in, out)
	if err != nil {
		closeFiles(owned)
		return nil, err
	}
	t.ttyIn = in
	t.owned = append(t.owned, owned...)
	return t, nil
}

func openDefaultTTY() (Terminal, error) {
	var owned []*os.File
	pick := func(std *os.File, path string) *os.File {
		if !isFileTTY(std) {
			if tty, err := os.OpenFile(path, os.O_RDWR, 0); err == nil {
				owned = append(owned, tty)
				return tty
			}
		}
		return std
	}
	in, out := pick(os.Stdin, ttyInPath), pick(os.Stdout, ttyOutPath)
	return openTTY(in, out, owned)
}

// openIO opens the backend of [WithIO]: that of the terminal where either stream is one.
func openIO(in io.Reader, out io.Writer) (Terminal, error) {
	if isTTY(in) || isTTY(out) {
		t, err := newTTYTerminal(in, out)
		if err != nil {
			return nil, err
		}
		return t, nil
	}
	t := &ioTerminal{}
	if err := t.initBase(t, in, out); err != nil {
		return nil, err
	}
	return t, nil
}

// ioTerminal is the backend of streams that are not terminals. Its size is whatever the application
// says, with [WithWindowSize] and a dispatched [ResizeEvent].
type ioTerminal struct{ terminalBase }

func (t *ioTerminal) Size() (int, int, error) { return 80, 24, nil }
