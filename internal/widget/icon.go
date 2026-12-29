package widget

// Icon mirrors component.Icon and is directly convertible to it.
type Icon string

// Built-in icon identifiers matching the constants in package component.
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

// Glyph returns the Text Mode glyph for a built-in icon, or string(i) if i is not built in.
func (i Icon) Glyph() string {
	if glyph, ok := glyphs[i]; ok {
		return glyph
	}
	return string(i)
}
