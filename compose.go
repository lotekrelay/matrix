package matrix

// CommandItem defines an executable command shared across shortcuts
// ([UseCommands]), [HelpBar], [CommandPalette], and [CommandItem.Button].
type CommandItem struct {
	ID          string          // Stable command identifier.
	Title       string          // Display label shown in menus and buttons.
	Category    string          // Optional grouping label for the command palette.
	Description string          // Optional secondary detail rendered and matched in [CommandPalette].
	Badge       string          // Optional short tag rendered beside the shortcut in [CommandPalette].
	Keywords    []string        // Additional searchable terms matched by [CommandPalette].
	Shortcut    string          // Display label (the first of Keys when empty), also used as the key pattern when Keys is empty.
	Keys        []string        // Key patterns in precedence order (e.g. "j", "down").
	Disabled    bool            // Disables matching and invocation when true.
	Global      bool            // Dispatches the shortcut before the focused element sees the key, so it works while a text field has focus.
	Action      func()          // Action invoked on shortcut, palette, button, or HelpBar activation.
	Handler     func(*KeyEvent) // Optional handler that receives the key event, which the command has consumed; takes precedence over Action when set.
}

// Command defines one action for shortcuts, buttons, help, and the command palette.
func Command(id, title string, action func(), keys ...string) CommandItem {
	return CommandItem{ID: id, Title: title, Action: action, Keys: keys}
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

// Button renders the command as a [Button] with optional appearance and label overrides. A press runs
// the command, then the OnClick of the overrides. The button is disabled with the command, and while
// neither the command nor the overrides give it anything to do. It gets the ID of the overrides, or one
// of its own, so a command can have several buttons.
func (c CommandItem) Button(opts ...ButtonProps) *Element {
	var p ButtonProps
	if len(opts) > 0 {
		p = opts[0]
	}
	if p.Label == "" {
		p.Label = c.Title
	}
	click := p.OnClick
	p.Disabled = p.Disabled || c.Disabled || !c.hasHandler() && click == nil && p.OnChange == nil
	p.OnClick = func() {
		c.invoke(nil)
		if click != nil {
			click()
		}
	}
	return Button(p)
}

// UseCommands subscribes to root key events and dispatches the first matching enabled
// [CommandItem] that defines an Action or Handler. A command with Global set is dispatched
// before the focused element sees the key (see [KeyPhaseCapture]), so its shortcut works while
// a text field has focus; every other command runs only for keys the focused element let
// through. A command that runs consumes its key. UseCommands returns commands so the slice can be
// passed straight to [HelpBar] or [CommandPalette].
func UseCommands(c *Ctx, commands ...CommandItem) []CommandItem {
	UseKey(c, func(ev *KeyEvent) {
		if ev == nil || ev.Release || ev.PropagationStopped() || ev.DefaultPrevented() {
			return
		}
		for i := range commands {
			if commands[i].Global && commands[i].hasHandler() && commands[i].Matches(*ev) {
				commands[i].invoke(ev)
				return
			}
		}
	}, KeyPhaseCapture)
	UseKey(c, func(ev *KeyEvent) {
		if ev == nil || ev.Release || ev.PropagationStopped() || ev.DefaultPrevented() {
			return
		}
		for i := range commands {
			if !commands[i].Global && commands[i].hasHandler() && commands[i].Matches(*ev) {
				commands[i].invoke(ev)
				return
			}
		}
	})
	return commands
}

func (c CommandItem) keys() []string {
	if len(c.Keys) > 0 {
		return c.Keys
	}
	if c.Shortcut != "" {
		return []string{c.Shortcut}
	}
	return nil
}

// shortcutLabel returns the key that everything showing the command shows for it, or "".
func (c CommandItem) shortcutLabel() string {
	if c.Shortcut == "" && len(c.Keys) > 0 {
		return c.Keys[0]
	}
	return c.Shortcut
}

func (c CommandItem) hasHandler() bool {
	return c.Handler != nil || c.Action != nil
}

// invoke runs the command, for the key press ev if it is not nil.
func (c CommandItem) invoke(ev *KeyEvent) {
	if ev == nil {
		ev = &KeyEvent{}
	}
	switch {
	case c.Disabled:
	case c.Handler != nil:
		ev.consume()
		c.Handler(ev)
	case c.Action != nil:
		ev.consume()
		c.Action()
	}
}
