package matrix

import "strings"

// Stack is an immutable, directly renderable flex container. Use [Row] or [Col]
// for event handlers, refs, or explicit host props.
type Stack struct {
	children   []Node
	style      Style
	horizontal bool
}

// VStack arranges its children from top to bottom.
func VStack(children ...Node) Stack { return Stack{children: normalizeChildren(children)} }

// HStack arranges its children from left to right.
func HStack(children ...Node) Stack {
	return Stack{children: normalizeChildren(children), horizontal: true}
}

// Gap sets spacing between children in terminal cells.
func (s Stack) Gap(n int) Stack { s.style.Gap = n; return s }

// Padding adds an inset on all four sides.
func (s Stack) Padding(n int) Stack { s.style.Padding = Pad(n); return s }

// Style merges layout and paint overrides.
func (s Stack) Style(style Style) Stack { s.style = s.style.Merge(style); return s }

// Key assigns a stable identity among siblings.
func (s Stack) Key(key string) *Element { e := s.element(); e.key = key; return e }

// CommandItem defines an executable command shared across shortcuts
// ([UseCommands]), [HelpBar], [CommandPalette], and [CommandItem.Button].
type CommandItem struct {
	ID          string          // Stable command identifier.
	Title       string          // Display label shown in menus and buttons.
	Category    string          // Optional grouping label for the command palette.
	Description string          // Optional secondary detail rendered and matched in [CommandPalette].
	Badge       string          // Optional short tag rendered beside the shortcut in [CommandPalette].
	Keywords    []string        // Additional searchable terms matched by [CommandPalette].
	Shortcut    string          // Display label, also used as the key pattern when Keys is empty.
	Keys        []string        // Key patterns in precedence order (e.g. "j", "down").
	Disabled    bool            // Disables matching and invocation when true.
	Action      func()          // Action invoked on shortcut, palette, button, or HelpBar activation.
	Handler     func(*KeyEvent) // Optional raw key handler; takes precedence over Action when set.
}

// Command defines one action for shortcuts, buttons, help, and the command palette.
func Command(id, title string, action func(), keys ...string) CommandItem {
	c := CommandItem{ID: id, Title: title, Action: action, Keys: keys}
	if len(keys) > 0 {
		c.Shortcut = keys[0]
	}
	return c
}

// WithHelp returns a copy of c with display shortcut label and title for [HelpBar] and [CommandPalette].
func (c CommandItem) WithHelp(shortcut, title string) CommandItem {
	c.Shortcut = shortcut
	c.Title = title
	return c
}

// WithCategory returns a copy of c with Category set.
func (c CommandItem) WithCategory(category string) CommandItem {
	c.Category = category
	return c
}

// WithDisabled returns a copy of c with Disabled set.
func (c CommandItem) WithDisabled(disabled bool) CommandItem {
	c.Disabled = disabled
	return c
}

// WithAction returns a copy of c with Action set.
func (c CommandItem) WithAction(fn func()) CommandItem {
	c.Action = fn
	return c
}

// WithHandler returns a copy of c whose Handler runs when matched in [UseCommands] or [HelpBar].
func (c CommandItem) WithHandler(fn func(*KeyEvent)) CommandItem {
	c.Handler = fn
	return c
}

// Enabled reports whether c is active and has at least one key pattern.
func (c CommandItem) Enabled() bool {
	return !c.Disabled && len(c.keys()) > 0
}

// Matches reports whether c is enabled and ev matches any of its key patterns.
func (c CommandItem) Matches(ev KeyEvent) bool {
	if !c.Enabled() || ev.Release {
		return false
	}
	for _, k := range c.keys() {
		if ev.Matches(k) {
			return true
		}
	}
	return false
}

// Button renders the command as a [Button] with optional appearance and label overrides.
func (c CommandItem) Button(opts ...ButtonProps) *Element {
	var p ButtonProps
	if len(opts) > 0 {
		p = opts[0]
	}
	if p.Label == "" {
		p.Label = c.Title
	}
	if p.ID == "" {
		p.ID = c.ID
	}
	if c.hasHandler() {
		p.OnClick = func() { c.invoke(nil) }
	}
	p.Disabled = p.Disabled || c.Disabled || !c.hasHandler()
	return Button(p)
}

// Heading renders a bold, single-line title.
func Heading(text string) *Element { return Text(text, NewStyle().Bold().Truncate()) }

// UseCommands subscribes to root key events and dispatches the first matching enabled
// [CommandItem] that defines an Action or Handler. It returns commands so the slice
// can be passed straight to [HelpBar] or [CommandPalette].
func UseCommands(c *Ctx, commands ...CommandItem) []CommandItem {
	UseKey(c, func(ev *KeyEvent) {
		if ev == nil || ev.Release || ev.PropagationStopped() || ev.DefaultPrevented() {
			return
		}
		for i := range commands {
			if commands[i].hasHandler() && commands[i].Matches(*ev) {
				commands[i].invoke(ev)
				return
			}
		}
	})
	return commands
}

func (s Stack) element() *Element {
	name := "Col"
	s.style.FlexDirection = FlexColumn
	if s.horizontal {
		name = "Row"
		s.style.FlexDirection = FlexRow
	}
	return hostBox(name, Props{Style: s.style}, s.children)
}

func (s Stack) isVNode() {}

func (c CommandItem) keys() []string {
	if len(c.Keys) > 0 {
		return c.Keys
	}
	if c.Shortcut != "" {
		return []string{c.Shortcut}
	}
	return nil
}

func (c CommandItem) shortcutLabel() string {
	if c.Shortcut != "" {
		return c.Shortcut
	}
	if len(c.Keys) > 0 {
		return strings.Join(c.Keys, "/")
	}
	return ""
}

func (c CommandItem) hasHandler() bool {
	return c.Handler != nil || c.Action != nil
}

func (c CommandItem) invoke(ev *KeyEvent) bool {
	if c.Disabled {
		return false
	}
	if c.Handler != nil {
		if ev == nil {
			ev = &KeyEvent{}
		}
		c.Handler(ev)
		return true
	}
	if c.Action != nil {
		if ev != nil {
			ev.StopPropagation()
			ev.PreventDefault()
		}
		c.Action()
		return true
	}
	return false
}
