package matrix

import "strings"

// KeyBinding associates one or more shortcut patterns with human-readable help metadata and
// an optional callback invoked by [UseKeyMap].
type KeyBinding struct {
	Keys     []string
	HelpKey  string
	HelpDesc string
	Disabled bool
	Handler  func(*KeyEvent)
}

// NewBinding constructs a [KeyBinding] matching any of keys (e.g. "j", "down").
func NewBinding(keys ...string) KeyBinding {
	var help string
	if len(keys) > 0 {
		help = strings.Join(keys, "/")
	}
	return KeyBinding{
		Keys:    keys,
		HelpKey: help,
	}
}

// WithHelp returns a copy of b with display key label and description for [HelpBar].
func (b KeyBinding) WithHelp(key, desc string) KeyBinding {
	b.HelpKey = key
	b.HelpDesc = desc
	return b
}

// WithDisabled returns a copy of b with Disabled set.
func (b KeyBinding) WithDisabled(disabled bool) KeyBinding {
	b.Disabled = disabled
	return b
}

// WithHandler returns a copy of b whose Handler runs when matched in [UseKeyMap].
func (b KeyBinding) WithHandler(fn func(*KeyEvent)) KeyBinding {
	b.Handler = fn
	return b
}

// WithAction returns a copy of b that runs fn and stops propagation/default handling when matched.
func (b KeyBinding) WithAction(fn func()) KeyBinding {
	if fn == nil {
		b.Handler = nil
		return b
	}
	b.Handler = func(ev *KeyEvent) {
		ev.StopPropagation()
		ev.PreventDefault()
		fn()
	}
	return b
}

// Enabled reports whether b is active and has at least one key pattern.
func (b KeyBinding) Enabled() bool {
	return !b.Disabled && len(b.Keys) > 0
}

// Matches reports whether b is enabled and ev matches any of b.Keys.
func (b KeyBinding) Matches(ev KeyEvent) bool {
	if !b.Enabled() || ev.Release {
		return false
	}
	for _, k := range b.Keys {
		if ev.Matches(k) {
			return true
		}
	}
	return false
}

// UseKeyMap subscribes to root key events and dispatches the first matching enabled [KeyBinding]
// that defines a Handler. It returns the slice of bindings so it can be passed straight to [HelpBar].
func UseKeyMap(c *Ctx, bindings ...KeyBinding) []KeyBinding {
	UseKey(c, func(ev *KeyEvent) {
		if ev == nil || ev.Release || ev.PropagationStopped() {
			return
		}
		for i := range bindings {
			if bindings[i].Handler != nil && bindings[i].Matches(*ev) {
				bindings[i].Handler(ev)
				if ev.PropagationStopped() {
					return
				}
			}
		}
	})
	return bindings
}
