package event

// CommandItem binds an action or key handler to shortcut patterns and UI metadata.
type CommandItem struct {
	ID          string          // Stable command identifier.
	Title       string          // Display label shown in menus and help bars.
	Category    string          // Optional grouping heading.
	Description string          // Optional secondary description.
	Badge       string          // Optional short badge tag.
	Keywords    []string        // Additional search keywords.
	Shortcut    string          // Display shortcut and fallback pattern when Keys is empty.
	Keys        []string        // Shortcut patterns checked by Matches.
	Disabled    bool            // Disables matching and invocation when true.
	Global      bool            // Dispatch in capture phase before the focused element sees the key.
	Action      func()          // Zero-argument callback invoked when Handler is nil.
	Handler     func(*KeyEvent) // Key handler taking precedence over Action when non-nil.
}

// Command returns a CommandItem with ID, Title, Action, and Keys populated.
func Command(id, title string, action func(), keys ...string) CommandItem {
	panic("not implemented")
}

// Enabled reports whether c is active and defines at least one key pattern.
func (c CommandItem) Enabled() bool {
	panic("not implemented")
}

// Matches reports whether c is enabled and matches non-release key event ev.
func (c CommandItem) Matches(ev KeyEvent) bool {
	panic("not implemented")
}
