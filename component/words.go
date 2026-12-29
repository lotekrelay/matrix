package component

import (
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/state"
)

// Locale is the [Words] that components write by themselves. Provide it with those of another language. A field at its
// zero value stays English.
var Locale *state.Context[Words] = widget.Locale(English(), func(w Words) widget.Words { return widget.Words(w) })

// Words is all that components write by themselves.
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

// English returns the words in English.
func English() Words {
	return Words(widget.English())
}
