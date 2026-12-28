package session

import (
	"image"

	"github.com/lotekrelay/matrix/style"
)

// Profile is which colors a terminal can show. The values are those of app.ColorProfile.
type Profile uint8

// Color profiles.
const (
	ProfileAuto      Profile = iota // Not set.
	ProfileTrueColor                // All colors.
	ProfileANSI256                  // 256 colors.
	ProfileANSI16                   // The 16 colors of its palette.
	ProfileNone                     // No colors, but bold and the like.
	ProfilePlain                    // Text without any escape sequences.
)

// capsFields are the fields of app.Capabilities, with P in place of app.ColorProfile.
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

// CapsShape is a struct laid out as app.Capabilities is.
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

// Caps is what a terminal can do. The fields are those of app.Capabilities, which says what they mean.
type Caps capsFields[Profile]

// CapsOf returns c as Caps.
func CapsOf[C CapsShape[P], P ~uint8](c C) Caps {
	return Caps(withProfile[Profile](capsFields[P](c)))
}

// CapsAs returns c as the public type C.
func CapsAs[C CapsShape[P], P ~uint8](c Caps) C {
	return C(withProfile[P](capsFields[Profile](c)))
}

// withProfile returns c with another type for the color profile.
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

// Pixels reports whether the terminal can show images.
func (c Caps) Pixels() bool {
	return c.KittyGraphics || c.ITerm2Graphics || c.Sixel
}

// plain reports whether the terminal gets text without any escape sequences.
func (c Caps) plain() bool {
	return c.ColorProfile == ProfilePlain
}

// normal returns c without what takes escape sequences if there are to be none.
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

// schemeOf returns the scheme of a page with the color bg.
func schemeOf(bg style.Color) style.Scheme {
	if bg.Luminance() < 0.5 {
		return style.Dark
	}
	return style.Light
}
