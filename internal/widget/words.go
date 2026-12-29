package widget

import (
	"fmt"
	"reflect"
	"strconv"

	"github.com/lotekrelay/matrix/state"
)

// Words mirrors component.Words and is directly convertible to it.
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

var english = Words{
	Filter:          "Filter…",
	FilterHint:      "Type or / to filter…",
	Search:          "Search…",
	Searching:       "Searching…",
	Select:          "Select…",
	NoMatches:       "No matches",
	Loading:         "Loading…",
	Required:        "Required",
	Yes:             "Yes",
	No:              "No",
	TypeCommand:     "Type a command…",
	NoCommands:      "No matching commands",
	General:         "General",
	NoFiles:         "No matching files",
	EmptyFolder:     "Empty directory",
	ParentFolder:    "Parent directory",
	NoChanges:       "No changes",
	Image:           "image",
	Gap:             "Gap",
	Root:            "root",
	Notice:          "Notice",
	Success:         "Success",
	Warning:         "Warning",
	Error:           "Error",
	Details:         "Details",
	ShowLess:        "Show less",
	Copy:            "Copy",
	Copied:          "Copied",
	Notifications:   "Notifications",
	NoNotifications: "No notifications",
	All:             "All",
	Issues:          "Issues",
	CloseHint:       "Esc to close",
	ClearAll:        "Clear all",
	ClickToView:     "Click to view",

	Matches:           func(n int) string { return counted(n, "match", "matches") },
	Selected:          func(n int) string { return strconv.Itoa(n) + " selected" },
	AtLeast:           func(chosen, least int) string { return fmt.Sprintf("%d/%d min", chosen, least) },
	UseTyped:          func(typed string) string { return `Use "` + typed + `"` },
	MoreLines:         func(n int) string { return "+" + counted(n, "more line", "more lines") },
	MoreNotifications: func(n int) string { return "+" + counted(n, "more notification", "more notifications") },
	Hunk: func(added, deleted, lines int) string {
		return fmt.Sprintf("+%d -%d, %s", added, deleted, counted(lines, "line", "lines"))
	},
	FileSize: fileSize,
}

// English implements component.English.
func English() Words { return english }

func counted(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}

func fileSize(bytes int64) string {
	const step = 1024
	if bytes < step {
		return strconv.FormatInt(max(bytes, 0), 10) + " B"
	}
	size, unit := float64(bytes)/step, 0
	for units := "KMGTPE"; size >= step && unit < len(units)-1; unit++ {
		size /= step
	}
	return fmt.Sprintf("%.1f %cB", size, "KMGTPE"[unit])
}

// readWords reads the active [Words] from context; [Locale] replaces it once the locale context is created.
var readWords = func(*state.Ctx) Words { return english }

// Locale creates the context for component.Locale (where W is component.Words)
// and wires it into [UseWords]. It must be called once.
func Locale[W any](words W, from func(words W) Words) *state.Context[W] {
	locale := state.NewContext(words)
	readWords = func(c *state.Ctx) Words { return from(state.Use(c, locale)) }
	return locale
}

// UseWords returns the active [Words] for built-in UI copy, filling any zero
// fields from the English defaults. Like [state.Use], UseWords is not a hook and
// may be called conditionally.
func UseWords(c *state.Ctx) Words {
	words := readWords(c)
	fields, own := reflect.ValueOf(&words).Elem(), reflect.ValueOf(&english).Elem()
	for i := range fields.NumField() {
		if f := fields.Field(i); f.IsZero() {
			f.Set(own.Field(i))
		}
	}
	return words
}
