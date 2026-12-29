package widget

// Icon is component.Icon, which converts to it.
type Icon string

// Icons that components of the kit use by themselves. They are those of package component.
const (
	iconClose        Icon = ":close:"
	IconCheck        Icon = ":check:"
	IconSearch       Icon = ":search:"
	IconChevronUp    Icon = ":chevron-up:"
	IconChevronDown  Icon = ":chevron-down:"
	IconChevronRight Icon = ":chevron-right:"
	IconUp           Icon = ":up:"
)

var glyphs = map[Icon]string{
	":plus:":         "+",
	":minus:":        "−",
	":reset:":        "↺",
	":theme:":        "◑",
	iconClose:        "✕",
	IconCheck:        "✓",
	IconSearch:       "⌕",
	":play:":         "▶",
	":pause:":        "⏸",
	":chevron-left:": "‹",
	IconChevronRight: "›",
	IconChevronUp:    "⌃",
	IconChevronDown:  "⌄",
	IconUp:           "↑",
}

// Glyph returns the characters that i is drawn with in Text Mode: those of a built-in icon, or else i itself.
func (i Icon) Glyph() string {
	if glyph, ok := glyphs[i]; ok {
		return glyph
	}
	return string(i)
}
