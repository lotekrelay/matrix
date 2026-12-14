package matrix

import "strings"

// Stack is an immutable, directly renderable flex container. Use Row or Col
// for event handlers, refs or explicit host props.
type Stack struct {
	children   []Node
	style      Style
	horizontal bool
}

func (Stack) isVNode() {}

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

func (s Stack) element() *Element {
	name := "Col"
	s.style.FlexDirection = FlexColumn
	if s.horizontal {
		name = "Row"
		s.style.FlexDirection = FlexRow
	}
	return hostBox(name, Props{Style: s.style}, s.children)
}

// Heading renders a bold, single-line title.
func Heading(text string) *Element { return Text(text, NewStyle().Bold().Truncate()) }

// CommandItem defines an executable command shared across shortcuts
// ([UseCommands]), [HelpBar], [CommandPalette], and [CommandItem.Button].
type CommandItem struct {
	ID       string
	Title    string
	Category string
	Shortcut string   // Display label, also used as the key pattern when Keys is empty.
	Keys     []string // Key patterns in precedence order (e.g. "j", "down").
	Disabled bool
	Action   func()          // Action invoked on shortcut, palette, button, or HelpBar activation.
	Handler  func(*KeyEvent) // Optional raw key handler; takes precedence over Action when set.
}

// Command defines one action for shortcuts, buttons, help and the command palette.
func Command(id, title string, action func(), keys ...string) CommandItem {
	cmd := CommandItem{ID: id, Title: title, Action: action, Keys: keys}
	if len(keys) > 0 {
		cmd.Shortcut = keys[0]
	}
	return cmd
}

// WithHelp returns a copy of cmd with display shortcut label and title for [HelpBar] and [CommandPalette].
func (cmd CommandItem) WithHelp(shortcut, title string) CommandItem {
	cmd.Shortcut = shortcut
	cmd.Title = title
	return cmd
}

// WithCategory returns a copy of cmd with Category set.
func (cmd CommandItem) WithCategory(category string) CommandItem {
	cmd.Category = category
	return cmd
}

// WithDisabled returns a copy of cmd with Disabled set.
func (cmd CommandItem) WithDisabled(disabled bool) CommandItem {
	cmd.Disabled = disabled
	return cmd
}

// WithAction returns a copy of cmd with Action set.
func (cmd CommandItem) WithAction(fn func()) CommandItem {
	cmd.Action = fn
	return cmd
}

// WithHandler returns a copy of cmd whose Handler runs when matched in [UseCommands] or [HelpBar].
func (cmd CommandItem) WithHandler(fn func(*KeyEvent)) CommandItem {
	cmd.Handler = fn
	return cmd
}

func (cmd CommandItem) keys() []string {
	if len(cmd.Keys) > 0 {
		return cmd.Keys
	}
	if cmd.Shortcut != "" {
		return []string{cmd.Shortcut}
	}
	return nil
}

func (cmd CommandItem) shortcutLabel() string {
	if cmd.Shortcut != "" {
		return cmd.Shortcut
	}
	if len(cmd.Keys) > 0 {
		return strings.Join(cmd.Keys, "/")
	}
	return ""
}

func (cmd CommandItem) hasHandler() bool {
	return cmd.Handler != nil || cmd.Action != nil
}

func (cmd CommandItem) invoke(ev *KeyEvent) bool {
	if cmd.Disabled {
		return false
	}
	if cmd.Handler != nil {
		if ev == nil {
			ev = &KeyEvent{}
		}
		cmd.Handler(ev)
		return true
	}
	if cmd.Action != nil {
		if ev != nil {
			ev.StopPropagation()
			ev.PreventDefault()
		}
		cmd.Action()
		return true
	}
	return false
}

// Enabled reports whether cmd is active and has at least one key pattern.
func (cmd CommandItem) Enabled() bool {
	return !cmd.Disabled && len(cmd.keys()) > 0
}

// Matches reports whether cmd is enabled and ev matches any of its key patterns.
func (cmd CommandItem) Matches(ev KeyEvent) bool {
	if !cmd.Enabled() || ev.Release {
		return false
	}
	for _, k := range cmd.keys() {
		if ev.Matches(k) {
			return true
		}
	}
	return false
}

// Button renders the command as a [Button] with optional appearance and label overrides.
func (cmd CommandItem) Button(opts ...ButtonProps) *Element {
	var p ButtonProps
	if len(opts) > 0 {
		p = opts[0]
	}
	if p.Label == "" {
		p.Label = cmd.Title
	}
	if p.ID == "" {
		p.ID = cmd.ID
	}
	if cmd.hasHandler() {
		p.OnClick = func() { cmd.invoke(nil) }
	}
	p.Disabled = p.Disabled || cmd.Disabled || !cmd.hasHandler()
	return Button(p)
}

// UseCommands subscribes to root key events and dispatches the first matching enabled
// [CommandItem] that defines an Action or Handler. It returns commands so the slice
// can be passed straight to [HelpBar] or [CommandPalette].
func UseCommands(c *Ctx, commands ...CommandItem) []CommandItem {
	UseKey(c, func(ev *KeyEvent) {
		if ev == nil || ev.Release || ev.PropagationStopped() {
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
