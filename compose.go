package matrix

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
	name, tag := "Col", "col"
	s.style.FlexDirection = FlexColumn
	if s.horizontal {
		name, tag = "Row", "row"
		s.style.FlexDirection = FlexRow
	}
	return hostBox(tag, name, Props{Style: s.style}, s.children)
}

// Heading renders a bold, single-line title.
func Heading(text string) *Element { return Text(text, NewStyle().Bold().Truncate()) }

// Command defines one action for shortcuts, buttons, help and the command palette.
func Command(id, title string, action func(), keys ...string) CommandItem {
	cmd := CommandItem{ID: id, Title: title, Action: action, Keys: keys}
	if len(keys) > 0 {
		cmd.Shortcut = keys[0]
	}
	return cmd
}

// Button renders the action with optional appearance and label overrides.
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
	p.OnClick = cmd.Action
	p.Disabled = p.Disabled || cmd.Disabled || cmd.Action == nil
	return Button(p)
}

// UseCommands registers shortcuts and returns the same bindings for HelpBar.
func UseCommands(c *Ctx, commands ...CommandItem) []KeyBinding {
	bindings := make([]KeyBinding, 0, len(commands))
	for _, cmd := range commands {
		keys := cmd.Keys
		if len(keys) == 0 && cmd.Shortcut != "" {
			keys = []string{cmd.Shortcut}
		}
		if len(keys) == 0 || cmd.Action == nil {
			continue
		}
		binding := NewBinding(keys...).WithDisabled(cmd.Disabled).WithAction(cmd.Action)
		if cmd.Shortcut != "" {
			binding.HelpKey = cmd.Shortcut
		}
		binding.HelpDesc = cmd.Title
		bindings = append(bindings, binding)
	}
	return UseKeyMap(c, bindings...)
}
