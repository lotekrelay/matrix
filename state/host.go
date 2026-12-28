package state

import (
	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/style"
)

// Contexts propagating the active theme and localized UI copy down the element tree.
var (
	ThemeContext Context[style.Theme] // Propagates the resolved theme.
	WordsContext Context[Words]       // Propagates localized widget strings and formatters.
)

// FocusOpts configures focus ring registration in [UseFocus].
type FocusOpts struct {
	ID        string // Explicit focus ID; auto-generated when empty.
	AutoFocus bool   // Claim focus on registration if not blocked by a focus trap.
	Disabled  bool   // Exclude from focus registration and disable handle actions.
}

// FocusHandle exposes live focus state and movement actions returned by [UseFocus].
type FocusHandle struct {
	ID      string                          // Resolved focus target identifier.
	Focused bool                            // True while this target holds focus.
	Visible bool                            // True while Focused and keyboard focus visibility is active.
	Focus   func()                          // Focuses this target.
	Blur    func()                          // Clears focus if this target currently holds it.
	Move    func(event.FocusDirection) bool // Moves focus spatially in the given direction.
}

// ClipboardHandle exposes clipboard state and read/write actions returned by [UseClipboard].
type ClipboardHandle struct {
	Text        string                               // Latest known system clipboard string.
	Primary     string                               // Latest known primary selection string.
	Copy        func(text string) error              // Writes text to the system clipboard.
	CopyPrimary func(text string) error              // Writes text to the primary selection.
	RequestRead func(primary ...bool)                // Requests an asynchronous clipboard read.
	Read        func(primary ...bool) (string, bool) // Returns the latest cached clipboard string.
}

// Words holds localized UI copy and count formatters consumed by built-in components.
type Words struct {
	Filter          string
	FilterHint      string
	Search          string
	Searching       string
	Select          string
	NoMatches       string
	Loading         string
	Yes             string
	No              string
	TypeCommand     string
	NoCommands      string
	General         string
	NoFiles         string
	EmptyFolder     string
	NoChanges       string
	Image           string
	Gap             string
	Root            string
	Notice          string
	Success         string
	Warning         string
	Error           string
	Details         string
	ShowLess        string
	Copy            string
	Copied          string
	Notifications   string
	NoNotifications string
	All             string
	Issues          string
	CloseHint       string
	ClearAll        string
	ClickToView     string

	Matches           func(n int) string
	Selected          func(n int) string
	AtLeast           func(chosen, least int) string
	UseTyped          func(typed string) string
	MoreLines         func(n int) string
	MoreNotifications func(n int) string
	Hunk              func(added, deleted, lines int) string
	FileSize          func(bytes int64) string
}

// DefaultWords returns a [Words] dictionary populated with English defaults.
func DefaultWords() Words {
	panic("not implemented")
}

// UseMeasure returns a ref callback for [element.Props.Ref] and the node's committed [style.Rect].
func UseMeasure(c *Ctx) (func(*element.HostNode) Cleanup, style.Rect) {
	panic("not implemented")
}

// UseWindowSize subscribes to terminal viewport size changes.
func UseWindowSize(c *Ctx) style.Rect {
	panic("not implemented")
}

// UseWindowFocus subscribes to whether the terminal window holds OS focus.
func UseWindowFocus(c *Ctx) bool {
	panic("not implemented")
}

// UseTyping subscribes to whether the focused element displays an active text caret.
func UseTyping(c *Ctx) bool {
	panic("not implemented")
}

// UseFocus registers a focus target and returns its reactive [FocusHandle].
func UseFocus(c *Ctx, opts ...FocusOpts) FocusHandle {
	panic("not implemented")
}

// UseKey subscribes fn to root-level keyboard events in the optional phase.
func UseKey(c *Ctx, fn func(*event.KeyEvent), phase ...event.KeyPhase) {
	panic("not implemented")
}

// UsePaste subscribes fn to root-level bracketed paste events.
func UsePaste(c *Ctx, fn func(*event.PasteEvent)) {
	panic("not implemented")
}

// UseClipboard subscribes to clipboard updates and returns a [ClipboardHandle].
func UseClipboard(c *Ctx) ClipboardHandle {
	panic("not implemented")
}

// UseBeforeQuit registers a quit-veto guard; returning false cancels exit.
func UseBeforeQuit(c *Ctx, guard func() bool) {
	panic("not implemented")
}

// UseResume registers fn to run when the terminal resumes after suspend or exec.
func UseResume(c *Ctx, fn func()) {
	panic("not implemented")
}

// UseApp returns the enclosing runtime handle for c.
func UseApp(c *Ctx) app.Handle {
	panic("not implemented")
}

// UseTheme subscribes to [ThemeContext] and returns the active [style.Theme].
func UseTheme(c *Ctx) style.Theme {
	panic("not implemented")
}

// UseThemeControls returns the active [style.Theme] and an updater mutating the nearest theme override.
func UseThemeControls(c *Ctx) (theme style.Theme, update func(edit func(*style.Override))) {
	panic("not implemented")
}

// UseCommands registers capture and bubble keyboard listeners for commands and returns commands for UI reuse.
func UseCommands(c *Ctx, commands ...event.CommandItem) []event.CommandItem {
	panic("not implemented")
}

// UseWords reads [WordsContext] with English defaults filled for empty fields.
func UseWords(c *Ctx) Words {
	panic("not implemented")
}
