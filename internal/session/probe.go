package session

import (
	"strconv"
	"strings"
	"time"

	"github.com/lotekrelay/matrix/internal/gfx"
	"github.com/lotekrelay/matrix/internal/input"
	"github.com/lotekrelay/matrix/style"
)

// DefaultProbeTimeout is how long [Session.Probe] waits if [Config] does not say.
const DefaultProbeTimeout = 120 * time.Millisecond

// ProbeImage is the ID of the image in the query for the Kitty graphics protocol. Replies about any other are for
// whoever has sent the image.
const ProbeImage = 31

// DEC private modes that the probe asks about.
const (
	modeSyncOutput   = 2026
	modeUnicodeCore  = 2027
	modeSchemeNotify = 2031
)

const (
	queryAttributes  = "\x1b[c" // DA1, which every terminal answers.
	queryCursor      = "\x1b[6n"
	queryCursorColor = "\x1b]12;?\x07"

	// queryBasics asks for the three modes, the color scheme, the default colors, the keyboard protocol and the size
	// of a cell.
	queryBasics = "\x1b[?2026$p" + "\x1b[?2027$p" + "\x1b[?2031$p" + "\x1b[?996n" +
		"\x1b]10;?\x07" + "\x1b]11;?\x07" + "\x1b[?u" + "\x1b[16t"
	queryName = "\x1b[>0q"
)

// probeSequence returns the queries for what caps leaves open, or "" if the terminal cannot be asked. The query for the
// device attributes is to follow, as the end of the answers.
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

// probesKitty reports whether to ask for the Kitty graphics protocol. A multiplexer or an old terminal might show the
// query.
func probesKitty(caps Caps) bool {
	return caps.OSC8 && !caps.InScreen && !caps.InTmux && !caps.GraphicsPinned
}

// prober turns what the terminal answers into its capabilities. It goes on doing so after the time for that is over,
// for answers that are late and for a color scheme that changes.
type prober struct {
	caps        Caps
	asksKitty   bool // The query for the Kitty graphics protocol was sent.
	over        bool // The device attributes have come, so all that was not answered never will be.
	hasKeyboard bool
	hasKitty    bool
	hasPage     bool // The background color was answered.
	hasCell     bool // The size of a cell was answered since that was last looked at.
}

func newProber(caps Caps) *prober {
	return &prober{caps: caps, asksKitty: probesKitty(caps)}
}

// take reports whether msg says something about the terminal, and learns from it.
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
		// While it answers, the color it gives is what counts. After that this is news.
		if p.hasPage && !p.over {
			break
		}
		if caps.Scheme != msg.Scheme && caps.Scheme != style.SchemeAuto {
			// The colors belong to the scheme that the terminal has left.
			caps.Foreground, caps.Background = style.NoColor, style.NoColor
		}
		caps.Scheme = msg.Scheme
	default:
		return false
	}
	caps.Probed = true
	return true
}

// result returns the capabilities as far as they are known.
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
		// The name can tell of a multiplexer that the environment does not.
		caps.KittyGraphics, caps.ITerm2Graphics = false, false
	}
	if caps.InVSCode && !caps.Sixel {
		// VS Code has inline images and Sixel in one setting, and answers for Sixel only.
		caps.ITerm2Graphics = false
	}
	return caps
}

// applyName sets what is known of terminals by the name in caps.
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

// xtermVersion returns the version of xterm by its name in lower case, or 0 for another terminal.
func xtermVersion(name string) int {
	version, ok := strings.CutPrefix(name, "xterm(")
	if !ok {
		return 0
	}
	n, _ := strconv.Atoi(strings.TrimSuffix(version, ")"))
	return n
}
