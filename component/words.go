package component

import (
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/state"
)

// Locale provides the [Words] used for built-in component strings. Provide a custom [Words] value to localize UI text;
// any zero-valued field defaults to English.
var Locale *state.Context[Words] = widget.Locale(English(), func(w Words) widget.Words { return widget.Words(w) })

// Words holds the default UI strings and formatters rendered by built-in components.
type Words struct {
	Filter          string
	FilterHint      string
	Search          string
	Searching       string
	Select          string
	NoMatches       string
	Loading         string
	Required        string
	Yes             string
	No              string
	TypeCommand     string
	NoCommands      string
	General         string
	NoFiles         string
	EmptyFolder     string
	ParentFolder    string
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

// English returns the default English [Words].
func English() Words {
	return Words(widget.English())
}
