package session

import (
	"image"

	"github.com/lotekrelay/matrix/style"
)

// Profile identifies the color depth supported by a terminal. Its values match app.ColorProfile.
type Profile uint8

// Supported color profiles.
const (
	ProfileAuto      Profile = iota // Unset; detect from the environment.
	ProfileTrueColor                // 24-bit RGB color.
	ProfileANSI256                  // 256-color palette.
	ProfileANSI16                   // 16-color ANSI palette.
	ProfileNone                     // Monochrome; SGR attributes like bold are still allowed.
	ProfilePlain                    // Plain text with no escape sequences.
)

// capsFields mirrors app.Capabilities with a generic color profile type P.
type capsFields[P ~uint8] struct {
	ColorProfile      P
	SyncOutput        bool
	UnicodeCore       bool
	KittyKeyboard     bool
	KittyGraphics     bool
	ITerm2Graphics    bool
	Sixel             bool
	RoundedCaps       bool
	MouseSGR          bool
	MouseShapes       bool
	OSC52             bool
	OSC8              bool
	ColorSchemeNotify bool
	GraphicsPinned    bool
	SyncHold          bool
	ColorKeyedGlyphs  bool
	NoInput           bool

	Foreground style.Color
	Background style.Color
	Scheme     style.Scheme
	Cell       image.Point

	Name     string
	Probed   bool
	InVSCode bool
	InTmux   bool
	InScreen bool
	InSSH    bool
}

// CapsShape constrains types whose struct layout matches app.Capabilities.
type CapsShape[P ~uint8] interface {
	~struct {
		ColorProfile      P
		SyncOutput        bool
		UnicodeCore       bool
		KittyKeyboard     bool
		KittyGraphics     bool
		ITerm2Graphics    bool
		Sixel             bool
		RoundedCaps       bool
		MouseSGR          bool
		MouseShapes       bool
		OSC52             bool
		OSC8              bool
		ColorSchemeNotify bool
		GraphicsPinned    bool
		SyncHold          bool
		ColorKeyedGlyphs  bool
		NoInput           bool

		Foreground style.Color
		Background style.Color
		Scheme     style.Scheme
		Cell       image.Point

		Name     string
		Probed   bool
		InVSCode bool
		InTmux   bool
		InScreen bool
		InSSH    bool
	}
}

// Caps describes a terminal's capabilities. Its fields mirror app.Capabilities.
type Caps capsFields[Profile]

// CapsOf converts a structurally compatible capabilities struct c to [Caps].
func CapsOf[C CapsShape[P], P ~uint8](c C) Caps {
	return Caps(withProfile[Profile](capsFields[P](c)))
}

// CapsAs converts c to a structurally compatible capabilities type C.
func CapsAs[C CapsShape[P], P ~uint8](c Caps) C {
	return C(withProfile[P](capsFields[Profile](c)))
}

func withProfile[To, From ~uint8](c capsFields[From]) capsFields[To] {
	return capsFields[To]{
		ColorProfile:      To(c.ColorProfile),
		SyncOutput:        c.SyncOutput,
		UnicodeCore:       c.UnicodeCore,
		KittyKeyboard:     c.KittyKeyboard,
		KittyGraphics:     c.KittyGraphics,
		ITerm2Graphics:    c.ITerm2Graphics,
		Sixel:             c.Sixel,
		RoundedCaps:       c.RoundedCaps,
		MouseSGR:          c.MouseSGR,
		MouseShapes:       c.MouseShapes,
		OSC52:             c.OSC52,
		OSC8:              c.OSC8,
		ColorSchemeNotify: c.ColorSchemeNotify,
		GraphicsPinned:    c.GraphicsPinned,
		SyncHold:          c.SyncHold,
		ColorKeyedGlyphs:  c.ColorKeyedGlyphs,
		NoInput:           c.NoInput,
		Foreground:        c.Foreground,
		Background:        c.Background,
		Scheme:            c.Scheme,
		Cell:              c.Cell,
		Name:              c.Name,
		Probed:            c.Probed,
		InVSCode:          c.InVSCode,
		InTmux:            c.InTmux,
		InScreen:          c.InScreen,
		InSSH:             c.InSSH,
	}
}

// Pixels reports whether the terminal supports any graphics protocol (Kitty, iTerm2, or Sixel).
func (c Caps) Pixels() bool {
	return c.KittyGraphics || c.ITerm2Graphics || c.Sixel
}

func (c Caps) plain() bool {
	return c.ColorProfile == ProfilePlain
}

// normal disables all escape-sequence capabilities when c uses [ProfilePlain].
func (c Caps) normal() Caps {
	if !c.plain() {
		return c
	}
	c.SyncOutput, c.SyncHold, c.UnicodeCore, c.ColorSchemeNotify = false, false, false, false
	c.KittyKeyboard, c.MouseSGR, c.MouseShapes = false, false, false
	c.KittyGraphics, c.ITerm2Graphics, c.Sixel = false, false, false
	c.OSC52, c.OSC8 = false, false
	return c
}

// schemeOf classifies a background color as dark or light by luminance.
func schemeOf(bg style.Color) style.Scheme {
	if bg.Luminance() < 0.5 {
		return style.Dark
	}
	return style.Light
}
