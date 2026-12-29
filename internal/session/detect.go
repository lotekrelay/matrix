package session

import (
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/lotekrelay/matrix/style"
)

// graphicsEnv overrides graphics protocol detection ("kitty", "iterm2", "sixel", or "off").
const graphicsEnv = "MATRIX_GRAPHICS"

// Lowercase terminal identifiers matched against TERM, TERM_PROGRAM, or XTVERSION names.
var (
	trueColorTerms    = []string{"kitty", "ghostty", "wezterm", "alacritty", "foot", "contour", "iterm"}
	trueColorPrograms = []string{
		"iterm.app", "vscode", "hyper", "mintty", "rio", "warpterminal", "tabby", "zed",
	}
	trueColorNames = []string{
		"mintty", "kitty", "ghostty", "wezterm", "alacritty", "foot", "iterm", "rio", "contour", "konsole", "vte",
		"vscode", "windows terminal",
	}
	// Terminals that draw rounded caps natively.
	roundedPrograms = []string{"warpterminal", "zed", "rio", "tabby"}
	roundedNames    = []string{
		"kitty", "ghostty", "wezterm", "iterm", "vscode", "xterm.js", "windows terminal", "rio", "tabby", "warp", "zed",
	}
	// Terminals supporting the iTerm2 inline image protocol, matched by TERM_PROGRAM.
	inlineImagePrograms = []string{"tabby", "warpterminal", "rio", "mintty"}
)

func containsAny(s string, parts []string) bool {
	return slices.ContainsFunc(parts, func(part string) bool { return strings.Contains(s, part) })
}

// lookup returns a getenv function backed by env, or [os.Getenv] when env is nil.
func lookup(env []string) func(key string) string {
	if env == nil {
		return os.Getenv
	}
	return func(key string) string {
		for _, entry := range slices.Backward(env) {
			if value, ok := strings.CutPrefix(entry, key+"="); ok {
				return value
			}
		}
		return ""
	}
}

// Detect infers terminal capabilities from env, or from the process environment when env is nil.
func Detect(env []string) Caps {
	getenv := lookup(env)
	has := func(key string) bool { return getenv(key) != "" }
	term := strings.ToLower(getenv("TERM"))
	program := strings.ToLower(getenv("TERM_PROGRAM"))

	inTmux, inScreen := has("TMUX"), has("STY")
	inVSCode := program == "vscode" || has("VSCODE_INJECTION") || has("VSCODE_IPC_HOOK_CLI") ||
		has("VSCODE_GIT_IPC_HANDLE")
	kitty := has("KITTY_WINDOW_ID") || strings.Contains(term, "kitty")
	ghostty := has("GHOSTTY_RESOURCES_DIR") || strings.Contains(term, "ghostty") || program == "ghostty"
	wezTerm := has("WEZTERM_EXECUTABLE") || program == "wezterm"
	alacritty := strings.Contains(term, "alacritty") || program == "alacritty"
	foot := strings.Contains(term, "foot")
	iTerm := program == "iterm.app"
	windowsTerminal := has("WT_SESSION")
	// KONSOLE_VERSION is inherited by child terminals launched from Konsole.
	konsole := has("KONSOLE_VERSION") && program == "" && !inTmux && !inScreen && !inVSCode &&
		!kitty && !ghostty && !wezTerm && !alacritty && !foot && !windowsTerminal

	legacy := term == "dumb" || term == "linux" || program == "apple_terminal"
	direct := !inTmux && !inScreen

	trueColor := !inScreen && (kitty || ghostty || wezTerm || windowsTerminal || has("KONSOLE_VERSION") ||
		has("VTE_VERSION") || slices.Contains(trueColorPrograms, program))
	caps := Caps{
		ColorProfile:  detectProfile(getenv, term, trueColor),
		SyncOutput:    !legacy,
		SyncHold:      konsole && !legacy,
		UnicodeCore:   direct && (ghostty || wezTerm || foot),
		KittyKeyboard: !inTmux && !inVSCode && (kitty || ghostty || wezTerm || alacritty || foot || iTerm),
		KittyGraphics: direct && !inVSCode && (kitty || ghostty || wezTerm),
		ITerm2Graphics: direct && (iTerm || inVSCode || wezTerm ||
			slices.Contains(inlineImagePrograms, program)),
		Sixel: direct && foot,
		RoundedCaps: !legacy && (kitty || ghostty || wezTerm || inVSCode || windowsTerminal || iTerm ||
			slices.Contains(roundedPrograms, program)),
		MouseSGR:    term != "dumb",
		MouseShapes: direct && (kitty || ghostty || foot),
		OSC52:       !legacy,
		OSC8:        !legacy,
		// VS Code (and forks), Hyper, and Tabby render with xterm.js.
		ColorKeyedGlyphs: !legacy && (inVSCode || program == "hyper" || program == "tabby"),
		Scheme:           detectScheme(getenv("COLORFGBG")),
		InVSCode:         inVSCode,
		InTmux:           inTmux,
		InScreen:         inScreen,
		InSSH:            has("SSH_CONNECTION") || has("SSH_TTY"),
	}
	pinGraphics(&caps, getenv(graphicsEnv))
	return caps.normal()
}

// DetectOutput detects capabilities for non-interactive output written to out.
// If out is not a terminal, it selects [ProfilePlain] unless env forces color.
func DetectOutput(out any, env []string) Caps {
	caps := Detect(env)
	if !IsTerminal(out) && !forcesColor(lookup(env)) {
		caps.ColorProfile = ProfilePlain
	}
	return caps.normal()
}

// colorLevel parses FORCE_COLOR and reports whether it explicitly disables color.
func colorLevel(getenv func(string) string) (level string, off bool) {
	level = strings.ToLower(strings.TrimSpace(getenv("FORCE_COLOR")))
	return level, level == "0" || level == "false"
}

// forcesColor reports whether environment variables force color output even on non-terminals.
func forcesColor(getenv func(string) string) bool {
	force := strings.TrimSpace(getenv("CLICOLOR_FORCE"))
	level, off := colorLevel(getenv)
	return getenv("NO_COLOR") == "" && (force != "" && force != "0" || level != "" && !off)
}

// detectProfile determines the color profile from env, TERM, and whether the terminal is known to support true color.
func detectProfile(getenv func(string) string, term string, trueColor bool) Profile {
	forced := forcesColor(getenv)
	level, off := colorLevel(getenv)
	off = off || strings.TrimSpace(getenv("CLICOLOR")) == "0"

	profile := ProfileANSI256
	colorTerm := strings.ToLower(getenv("COLORTERM"))
	switch {
	case term == "dumb" && !forced:
		return ProfilePlain
	case getenv("NO_COLOR") != "", off && !forced:
		return ProfileNone
	case strings.Contains(colorTerm, "truecolor"), strings.Contains(colorTerm, "24bit"),
		strings.Contains(term, "direct"), containsAny(term, trueColorTerms), trueColor:
		profile = ProfileTrueColor
	case strings.Contains(term, "256color"):
	case term == "", term == "dumb", term == "linux", term == "ansi", term == "cygwin", term == "screen",
		term == "tmux", term == "eterm", strings.HasPrefix(term, "vt"), strings.HasPrefix(term, "cons"):
		profile = ProfileANSI16
	}
	switch level {
	case "3", "truecolor", "24bit":
		profile = ProfileTrueColor
	case "2", "256":
		profile = min(profile, ProfileANSI256)
	}
	return profile
}

// pinGraphics applies a MATRIX_GRAPHICS override to caps when value is recognized.
func pinGraphics(caps *Caps, value string) {
	protocol := strings.ToLower(strings.TrimSpace(value))
	switch protocol {
	case "off", "kitty", "iterm2", "sixel":
		caps.KittyGraphics = protocol == "kitty"
		caps.ITerm2Graphics = protocol == "iterm2"
		caps.Sixel = protocol == "sixel"
		caps.GraphicsPinned = true
	}
}

// detectScheme parses the trailing ANSI background index from COLORFGBG.
func detectScheme(value string) style.Scheme {
	i := strings.LastIndexByte(value, ';')
	if i < 0 {
		return style.SchemeAuto
	}
	bg, err := strconv.Atoi(strings.TrimSpace(value[i+1:]))
	switch {
	case err != nil || bg < 0 || bg > 15:
		return style.SchemeAuto
	case bg <= 6 || bg == 8:
		return style.Dark
	}
	return style.Light
}
