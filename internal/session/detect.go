package session

import (
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/lotekrelay/matrix/style"
)

// graphicsEnv is the variable by which the user decides on the graphics protocol: "kitty", "iterm2", "sixel" or "off".
const graphicsEnv = "MATRIX_GRAPHICS"

// Names of terminals, in lower case.
var (
	// trueColorTerms have all colors, by what is in TERM.
	trueColorTerms = []string{"kitty", "ghostty", "wezterm", "alacritty", "foot", "contour", "iterm"}
	// trueColorPrograms have all colors, by their TERM_PROGRAM.
	trueColorPrograms = []string{
		"iterm.app", "vscode", "hyper", "mintty", "rio", "warpterminal", "tabby", "zed",
	}
	// trueColorNames have all colors, by what is in the name that they give themselves.
	trueColorNames = []string{
		"mintty", "kitty", "ghostty", "wezterm", "alacritty", "foot", "iterm", "rio", "contour", "konsole", "vte",
		"vscode", "windows terminal",
	}
	// roundedPrograms draw round ends themselves, by their TERM_PROGRAM.
	roundedPrograms = []string{"warpterminal", "zed", "rio", "tabby"}
	// roundedNames do so by the name that they give themselves.
	roundedNames = []string{
		"kitty", "ghostty", "wezterm", "iterm", "vscode", "xterm.js", "windows terminal", "rio", "tabby", "warp", "zed",
	}
	// inlineImagePrograms know the inline images of iTerm2, by their TERM_PROGRAM.
	inlineImagePrograms = []string{"tabby", "warpterminal", "rio", "mintty"}
)

func containsAny(s string, parts []string) bool {
	return slices.ContainsFunc(parts, func(part string) bool { return strings.Contains(s, part) })
}

// lookup returns a function that reads env, or the environment of the process if env is nil.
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

// Detect returns what can be told about a terminal from env, or from the environment of the process if env is nil.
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
	// The variable of Konsole also reaches the terminals that are started from it.
	konsole := has("KONSOLE_VERSION") && program == "" && !inTmux && !inScreen && !inVSCode &&
		!kitty && !ghostty && !wezTerm && !alacritty && !foot && !windowsTerminal

	legacy := term == "dumb" || term == "linux" || program == "apple_terminal"
	direct := !inTmux && !inScreen // Nothing between the program and the terminal.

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
		// VS Code and what is made from it, Hyper and Tabby all draw with xterm.js.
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

// DetectOutput is [Detect] for text that is written to out and no program runs. If out is not a terminal it gets plain
// text, unless env forces color.
func DetectOutput(out any, env []string) Caps {
	caps := Detect(env)
	if !IsTerminal(out) && !forcesColor(lookup(env)) {
		caps.ColorProfile = ProfilePlain
	}
	return caps.normal()
}

// colorLevel returns FORCE_COLOR, which can be a number of colors as well as a yes or no, and whether it is a no.
func colorLevel(getenv func(string) string) (level string, off bool) {
	level = strings.ToLower(strings.TrimSpace(getenv("FORCE_COLOR")))
	return level, level == "0" || level == "false"
}

// forcesColor reports whether the user wants colors wherever output goes.
func forcesColor(getenv func(string) string) bool {
	force := strings.TrimSpace(getenv("CLICOLOR_FORCE"))
	level, off := colorLevel(getenv)
	return getenv("NO_COLOR") == "" && (force != "" && force != "0" || level != "" && !off)
}

// detectProfile returns the colors of a terminal. trueColor says that it is one known to have all.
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

// pinGraphics has caps use the graphics protocol that the user has decided on, if any.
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

// detectScheme reads COLORFGBG, which ends with the background as a number in the palette.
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
