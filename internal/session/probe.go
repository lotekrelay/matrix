package session

import (
	"strconv"
	"strings"
	"time"

	"github.com/lotekrelay/matrix/internal/gfx"
	"github.com/lotekrelay/matrix/internal/input"
	"github.com/lotekrelay/matrix/style"
)

// DefaultProbeTimeout is the default timeout for [Session.Probe] when [Config.ProbeTimeout] is zero.
const DefaultProbeTimeout = 120 * time.Millisecond

// ProbeImage is the Kitty graphics image ID reserved for capability probing.
// Replies with any other ID are forwarded to the caller.
const ProbeImage = 31

// DEC private modes queried during capability probing.
const (
	modeSyncOutput   = 2026
	modeUnicodeCore  = 2027
	modeSchemeNotify = 2031
)

const (
	queryAttributes  = "\x1b[c" // Primary Device Attributes (DA1); used as a reply sentinel.
	queryCursor      = "\x1b[6n"
	queryCursorColor = "\x1b]12;?\x07"

	// queryBasics queries DEC private modes (2026, 2027, 2031), color scheme,
	// default foreground/background colors, Kitty keyboard flags, and cell pixel size.
	queryBasics = "\x1b[?2026$p" + "\x1b[?2027$p" + "\x1b[?2031$p" + "\x1b[?996n" +
		"\x1b]10;?\x07" + "\x1b]11;?\x07" + "\x1b[?u" + "\x1b[16t"
	queryName = "\x1b[>0q"
)

// probeSequence builds the capability query sequence for caps, or "" if the
// terminal cannot be probed. Callers append DA1 (queryAttributes) as a sentinel.
func probeSequence(caps Caps) string {
	if caps.plain() || !caps.MouseSGR || caps.NoInput {
		return ""
	}
	seq := queryBasics
	if caps.OSC8 && !caps.InScreen {
		seq += queryName
	}
	if probesKitty(caps) {
		seq += string(gfx.AppendKittyQuery(nil, ProbeImage))
	}
	return seq
}

// probesKitty reports whether it is safe to send a Kitty graphics probe.
// Multiplexers and legacy terminals may display the escape sequence verbatim.
func probesKitty(caps Caps) bool {
	return caps.OSC8 && !caps.InScreen && !caps.InTmux && !caps.GraphicsPinned
}

// prober accumulates terminal probe replies into [Caps]. It continues accepting
// messages after probing ends to handle late replies and color-scheme updates.
type prober struct {
	caps        Caps
	asksKitty   bool // True if a Kitty graphics query was sent.
	over        bool // True once DA1 arrives, marking the end of probe replies.
	hasKeyboard bool
	hasKitty    bool
	hasPage     bool // True once the background color reply arrives.
	hasCell     bool // True when a new cell pixel size arrived since last adoption.
}

func newProber(caps Caps) *prober {
	return &prober{caps: caps, asksKitty: probesKitty(caps)}
}

// take incorporates a terminal capability reply into p and reports whether msg was handled.
func (p *prober) take(msg any) bool {
	caps := &p.caps
	switch msg := msg.(type) {
	case input.DeviceAttributes:
		p.over = true
		if !caps.GraphicsPinned {
			caps.Sixel = msg.Has(input.AttributeSixel)
		}
		if msg.Has(input.AttributeClipboard) {
			caps.OSC52 = true
		}
	case input.ModeReport:
		switch msg.Mode {
		case modeSyncOutput:
			caps.SyncOutput = msg.Supported()
		case modeUnicodeCore:
			caps.UnicodeCore = msg.Supported()
		case modeSchemeNotify:
			caps.ColorSchemeNotify = msg.Supported()
		}
	case input.KeyboardFlags:
		p.hasKeyboard = true
		caps.KittyKeyboard = true
	case input.GraphicsReply:
		if msg.Image != ProbeImage {
			return false
		}
		p.hasKitty = true
		if !caps.GraphicsPinned {
			caps.KittyGraphics = msg.OK
		}
	case input.TerminalName:
		caps.Name = msg.Text
		applyName(caps)
	case input.ForegroundColor:
		caps.Foreground = msg.Color
	case input.BackgroundColor:
		p.hasPage = true
		caps.Background = msg.Color
		caps.Scheme = schemeOf(msg.Color)
	case input.CellSize:
		p.hasCell = true
		caps.Cell = msg.Pixels
	case input.ColorScheme:
		// During the initial probe, prefer the explicit background color; afterward accept live scheme updates.
		if p.hasPage && !p.over {
			break
		}
		if caps.Scheme != msg.Scheme && caps.Scheme != style.SchemeAuto {
			// Clear cached colors from the previous color scheme.
			caps.Foreground, caps.Background = style.NoColor, style.NoColor
		}
		caps.Scheme = msg.Scheme
	default:
		return false
	}
	caps.Probed = true
	return true
}

// result returns the resolved capabilities, clearing unconfirmed features once DA1 has arrived.
func (p *prober) result() Caps {
	caps := p.caps
	if !p.over {
		return caps
	}
	if !p.hasKeyboard {
		caps.KittyKeyboard = false
	}
	if caps.GraphicsPinned {
		return caps
	}
	if p.asksKitty && !p.hasKitty {
		caps.KittyGraphics = false
	}
	if caps.InTmux || caps.InScreen {
		// XTVERSION may identify a multiplexer that was hidden from the environment.
		caps.KittyGraphics, caps.ITerm2Graphics = false, false
	}
	if caps.InVSCode && !caps.Sixel {
		// VS Code toggles iTerm2 images and Sixel together, but only advertises Sixel in DA1.
		caps.ITerm2Graphics = false
	}
	return caps
}

// applyName updates caps based on the XTVERSION terminal name in caps.Name.
func applyName(caps *Caps) {
	name := strings.ToLower(caps.Name)
	if strings.Contains(name, "tmux") {
		caps.InTmux = true
	}
	if strings.Contains(name, "screen") {
		caps.InScreen = true
	}
	multiplexed := caps.InTmux || caps.InScreen
	caps.SyncHold = strings.Contains(name, "konsole") && !multiplexed
	if strings.Contains(name, "xterm.js") {
		caps.ColorKeyedGlyphs = true
	}
	xterm := xtermVersion(name)
	switch {
	case multiplexed || !caps.MouseSGR:
		caps.MouseShapes = false
	case xterm > 0 || containsAny(name, []string{"kitty", "ghostty", "foot"}):
		caps.MouseShapes = true
	}
	if caps.ColorProfile == ProfileNone || caps.plain() {
		return
	}
	if containsAny(name, roundedNames) {
		caps.RoundedCaps = true
	}
	if xterm >= 331 || strings.HasPrefix(name, "tmux") || containsAny(name, trueColorNames) {
		caps.ColorProfile = ProfileTrueColor
	}
}

// xtermVersion parses the version number from a lowercase "xterm(<n>)" name, or returns 0.
func xtermVersion(name string) int {
	version, ok := strings.CutPrefix(name, "xterm(")
	if !ok {
		return 0
	}
	n, _ := strconv.Atoi(strings.TrimSuffix(version, ")"))
	return n
}
